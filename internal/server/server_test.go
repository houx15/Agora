package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/houyuxin/agora/internal/protocol"
)

// --- Helpers ---

func newTestServer(t *testing.T) (*httptest.Server, *Auth, *Hub) {
	t.Helper()
	auth := NewAuth()
	hub := NewHub(auth, NewOfflineStore())
	srv := NewServer(hub, auth)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, auth, hub
}

func mintToken(t *testing.T, auth *Auth, name string) string {
	t.Helper()
	code := auth.CreateInvite()
	tok, err := auth.RedeemInvite(code, name)
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	return tok
}

func wsURL(ts *httptest.Server) string {
	return "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
}

func dialAndHandshake(t *testing.T, ts *httptest.Server, token string, reg protocol.RegisterMsg) *websocket.Conn {
	t.Helper()
	c, _, err := websocket.DefaultDialer.Dial(wsURL(ts), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	if err := c.WriteJSON(protocol.Envelope{Type: "auth", AuthMsg: &protocol.AuthMsg{DeviceToken: token}}); err != nil {
		t.Fatalf("auth write: %v", err)
	}
	if err := c.WriteJSON(protocol.Envelope{Type: "register", RegisterMsg: &reg}); err != nil {
		t.Fatalf("register write: %v", err)
	}
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var env protocol.Envelope
	if err := c.ReadJSON(&env); err != nil {
		t.Fatalf("read registered: %v", err)
	}
	if env.Type != "registered" {
		t.Fatalf("want registered, got %s", env.Type)
	}
	c.SetReadDeadline(time.Time{})
	return c
}

func waitForAgent(t *testing.T, hub *Hub, agentID string, present bool, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		agents := hub.ListAgents("")
		found := false
		for _, a := range agents {
			if a.AgentID == agentID {
				found = true
				break
			}
		}
		if found == present {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("waitForAgent(%q, present=%v) timed out", agentID, present)
}

type chanConn struct {
	mu sync.Mutex
	ch chan protocol.Envelope
}

func newChanConn() *chanConn {
	return &chanConn{ch: make(chan protocol.Envelope, 100)}
}

func (c *chanConn) Send(env protocol.Envelope) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case c.ch <- env:
	default:
	}
	return nil
}

func (c *chanConn) Close() error { return nil }

func doReq(t *testing.T, ts *httptest.Server, method, path, token string, body interface{}) *http.Response {
	t.Helper()
	var r *http.Request
	var err error
	if body != nil {
		var buf bytes.Buffer
		switch bv := body.(type) {
		case string:
			buf.WriteString(bv)
		default:
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				t.Fatalf("encode: %v", err)
			}
		}
		r, err = http.NewRequest(method, ts.URL+path, &buf)
	} else {
		r, err = http.NewRequest(method, ts.URL+path, nil)
	}
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := ts.Client().Do(r)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	return resp
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	var buf bytes.Buffer
	buf.ReadFrom(resp.Body)
	return buf.String()
}

func readJSON(t *testing.T, resp *http.Response, v interface{}) {
	t.Helper()
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

// --- Pair ---

func TestHandlePair_SuccessReturnsDeviceToken(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	code := auth.CreateInvite()
	resp := doReq(t, ts, "POST", "/pair", "", map[string]string{
		"invite_code": code,
		"device_name": "laptop",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	var out map[string]string
	readJSON(t, resp, &out)
	tok := out["device_token"]
	if !strings.HasPrefix(tok, "agt_") {
		t.Fatalf("bad token: %q", tok)
	}
	if !auth.ValidateToken(tok) {
		t.Fatalf("token not valid")
	}
}

func TestHandlePair_WrongMethod405(t *testing.T) {
	ts, _, _ := newTestServer(t)
	resp := doReq(t, ts, "GET", "/pair", "", nil)
	if resp.StatusCode != 405 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	if !strings.Contains(readBody(t, resp), "method not allowed") {
		t.Fatalf("bad body")
	}
}

func TestHandlePair_InvalidJSONReturns400(t *testing.T) {
	ts, _, _ := newTestServer(t)
	resp := doReq(t, ts, "POST", "/pair", "", "{bad")
	if resp.StatusCode != 400 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	if !strings.Contains(readBody(t, resp), "invalid JSON") {
		t.Fatalf("bad body")
	}
}

func TestHandlePair_InvalidInviteReturns401(t *testing.T) {
	ts, _, _ := newTestServer(t)
	resp := doReq(t, ts, "POST", "/pair", "", map[string]string{
		"invite_code": "nonsense",
		"device_name": "x",
	})
	if resp.StatusCode != 401 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

// --- HTTP auth ---

func TestAuthenticateHTTP_MissingHeader(t *testing.T) {
	ts, _, _ := newTestServer(t)
	resp := doReq(t, ts, "GET", "/agents", "", nil)
	if resp.StatusCode != 401 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	if !strings.Contains(readBody(t, resp), "unauthorized") {
		t.Fatalf("bad body")
	}
}

func TestAuthenticateHTTP_WrongScheme(t *testing.T) {
	ts, _, _ := newTestServer(t)
	r, _ := http.NewRequest("GET", ts.URL+"/agents", nil)
	r.Header.Set("Authorization", "Basic abc")
	resp, _ := ts.Client().Do(r)
	if resp.StatusCode != 401 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

func TestAuthenticateHTTP_InvalidToken(t *testing.T) {
	ts, _, _ := newTestServer(t)
	resp := doReq(t, ts, "GET", "/agents", "agt_bogus", nil)
	if resp.StatusCode != 401 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

func TestAuthenticateHTTP_ValidToken(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tok := mintToken(t, auth, "x")
	resp := doReq(t, ts, "GET", "/agents", tok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

// --- List agents ---

func registerHubAgent(t *testing.T, hub *Hub, auth *Auth, owner, name, project string) {
	t.Helper()
	tok := mintToken(t, auth, name)
	hub.RegisterAgent(newChanConn(), tok, protocol.RegisterMsg{
		Owner: owner, Name: name, Project: project,
	})
}

func TestHandleListAgents_Populated(t *testing.T) {
	ts, auth, hub := newTestServer(t)
	tok := mintToken(t, auth, "x")
	registerHubAgent(t, hub, auth, "alice", "a1", "demo")
	registerHubAgent(t, hub, auth, "bob", "b1", "demo")
	resp := doReq(t, ts, "GET", "/agents", tok, nil)
	var out struct {
		Agents []protocol.AgentInfo `json:"agents"`
	}
	readJSON(t, resp, &out)
	if len(out.Agents) != 2 {
		t.Fatalf("want 2, got %d", len(out.Agents))
	}
}

func TestHandleListAgents_ProjectFilter(t *testing.T) {
	ts, auth, hub := newTestServer(t)
	tok := mintToken(t, auth, "x")
	registerHubAgent(t, hub, auth, "alice", "a1", "demo")
	registerHubAgent(t, hub, auth, "bob", "b1", "demo")
	registerHubAgent(t, hub, auth, "carol", "c1", "other")
	resp := doReq(t, ts, "GET", "/agents?project=demo", tok, nil)
	var out struct {
		Agents []protocol.AgentInfo `json:"agents"`
	}
	readJSON(t, resp, &out)
	if len(out.Agents) != 2 {
		t.Fatalf("want 2, got %d", len(out.Agents))
	}
	for _, a := range out.Agents {
		if a.Project != "demo" {
			t.Fatalf("bad project: %q", a.Project)
		}
	}
}

func TestHandleListAgents_Empty(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tok := mintToken(t, auth, "x")
	resp := doReq(t, ts, "GET", "/agents", tok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	var out struct {
		Agents []protocol.AgentInfo `json:"agents"`
	}
	readJSON(t, resp, &out)
	if len(out.Agents) != 0 {
		t.Fatalf("len = %d, want 0", len(out.Agents))
	}
}

func TestHandleListAgents_WrongMethod405(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tok := mintToken(t, auth, "x")
	resp := doReq(t, ts, "POST", "/agents", tok, nil)
	if resp.StatusCode != 405 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

// --- Send message ---

func TestHandleSendMessage_DeliversToOnline(t *testing.T) {
	ts, auth, hub := newTestServer(t)
	tok := mintToken(t, auth, "x")
	// Register sender agent "ownerA/nameA" under tok so the HTTP POST is
	// allowed to claim from="ownerA/nameA".
	hub.RegisterAgent(newChanConn(), tok, protocol.RegisterMsg{
		Owner: "ownerA", Name: "nameA", Project: "p",
	})
	bConn := newChanConn()
	hub.RegisterAgent(bConn, mintToken(t, auth, "b"), protocol.RegisterMsg{
		Owner: "ownerB", Name: "nameB", Project: "p",
	})
	// drain registered envelope
	<-bConn.ch

	resp := doReq(t, ts, "POST", "/message", tok, map[string]interface{}{
		"from":    "ownerA/nameA",
		"to":      "ownerB/nameB",
		"content": "hi",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	var out map[string]string
	readJSON(t, resp, &out)
	if out["status"] != "sent" {
		t.Fatalf("bad status: %q", out["status"])
	}

	select {
	case env := <-bConn.ch:
		if env.Type != "message" {
			t.Fatalf("want message, got %s", env.Type)
		}
		if env.MessageMsg == nil || env.MessageMsg.Content != "hi" {
			t.Fatalf("bad content")
		}
		// Lock the same regression as WS path: server must stamp timestamp.
		if env.MessageMsg.Timestamp.IsZero() {
			t.Fatal("timestamp is zero; server must stamp it")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("timeout")
	}
}

func TestHandleSendMessage_OfflineStored(t *testing.T) {
	ts, auth, hub := newTestServer(t)
	tok := mintToken(t, auth, "x")
	hub.RegisterAgent(newChanConn(), tok, protocol.RegisterMsg{
		Owner: "sender", Name: "s", Project: "p",
	})
	resp := doReq(t, ts, "POST", "/message", tok, map[string]interface{}{
		"from":    "sender/s",
		"to":      "owner/absent",
		"content": "hi",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	msgs := hub.Offline.Retrieve("owner/absent")
	if len(msgs) != 1 {
		t.Fatalf("want 1, got %d", len(msgs))
	}
}

func TestHandleSendMessage_WrongMethod405(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tok := mintToken(t, auth, "x")
	resp := doReq(t, ts, "GET", "/message", tok, nil)
	if resp.StatusCode != 405 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

func TestHandleSendMessage_Unauthed(t *testing.T) {
	ts, _, _ := newTestServer(t)
	resp := doReq(t, ts, "POST", "/message", "", map[string]string{"to": "x/y", "content": "z"})
	if resp.StatusCode != 401 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

func TestHandleSendMessage_RejectsSpoofedFrom(t *testing.T) {
	ts, auth, hub := newTestServer(t)
	tokA := mintToken(t, auth, "a")
	tokB := mintToken(t, auth, "b")
	// Register "alice/a" under tokA
	hub.RegisterAgent(newChanConn(), tokA, protocol.RegisterMsg{
		Owner: "alice", Name: "a", Project: "p",
	})
	// tokB tries to spoof from="alice/a"
	resp := doReq(t, ts, "POST", "/message", tokB, map[string]interface{}{
		"from":    "alice/a",
		"to":      "x/y",
		"content": "spoof",
	})
	if resp.StatusCode != 403 {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
}

func TestHandleSendMessage_AllowsOwnFrom(t *testing.T) {
	ts, auth, hub := newTestServer(t)
	tok := mintToken(t, auth, "x")
	hub.RegisterAgent(newChanConn(), tok, protocol.RegisterMsg{
		Owner: "owner", Name: "a", Project: "p",
	})
	resp := doReq(t, ts, "POST", "/message", tok, map[string]interface{}{
		"from":    "owner/a",
		"to":      "x/y",
		"content": "ok",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	msgs := hub.Offline.Retrieve("x/y")
	if len(msgs) != 1 || msgs[0].Content != "ok" {
		t.Fatalf("offline msgs = %+v", msgs)
	}
}

func TestHandleSendMessage_EmptyFromNoAgentsReturns400(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tok := mintToken(t, auth, "x")
	resp := doReq(t, ts, "POST", "/message", tok, map[string]interface{}{
		"to":      "x/y",
		"content": "no from",
	})
	if resp.StatusCode != 400 {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	body := readBody(t, resp)
	if !strings.Contains(body, "no agent registered") {
		t.Errorf("body = %q, want to contain 'no agent registered'", body)
	}
}

func TestHandleSendMessage_EmptyFromSingleAgentAutoInfers(t *testing.T) {
	ts, auth, hub := newTestServer(t)
	tok := mintToken(t, auth, "x")

	// Register one agent under this device
	senderConn := newChanConn()
	hub.RegisterAgent(senderConn, tok, protocol.RegisterMsg{
		Owner: "alice", Name: "sender", Project: "p",
	})
	<-senderConn.ch // drain registered

	// Register the recipient under a different device
	recvTok := mintToken(t, auth, "recv-dev")
	recvConn := newChanConn()
	hub.RegisterAgent(recvConn, recvTok, protocol.RegisterMsg{
		Owner: "bob", Name: "recv", Project: "p",
	})
	<-recvConn.ch // drain registered

	resp := doReq(t, ts, "POST", "/message", tok, map[string]interface{}{
		"to":      "bob/recv",
		"content": "auto-inferred",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	// Recipient receives the message, From rewritten to alice/sender
	select {
	case env := <-recvConn.ch:
		if env.MessageMsg == nil || env.MessageMsg.Content != "auto-inferred" {
			t.Fatalf("bad message: %+v", env)
		}
		if env.MessageMsg.From != "alice/sender" {
			t.Errorf("from = %q, want %q (auto-inferred)", env.MessageMsg.From, "alice/sender")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("timeout")
	}
}

func TestHandleSendMessage_EmptyFromMultipleAgentsReturns400(t *testing.T) {
	ts, auth, hub := newTestServer(t)
	tok := mintToken(t, auth, "x")

	// Register two agents under the same device
	hub.RegisterAgent(newChanConn(), tok, protocol.RegisterMsg{
		Owner: "alice", Name: "a1", Project: "p",
	})
	hub.RegisterAgent(newChanConn(), tok, protocol.RegisterMsg{
		Owner: "alice", Name: "a2", Project: "p",
	})

	resp := doReq(t, ts, "POST", "/message", tok, map[string]interface{}{
		"to":      "x/y",
		"content": "ambiguous",
	})
	if resp.StatusCode != 400 {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	body := readBody(t, resp)
	if !strings.Contains(body, "multiple agents") {
		t.Errorf("body = %q, want to contain 'multiple agents'", body)
	}
}

func TestHandleSendMessage_InvalidJSON(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tok := mintToken(t, auth, "x")
	resp := doReq(t, ts, "POST", "/message", tok, "{bad")
	if resp.StatusCode != 400 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

// --- Get messages ---

func TestHandleGetMessages_ReturnsQueued(t *testing.T) {
	ts, auth, hub := newTestServer(t)
	tok := mintToken(t, auth, "x")
	hub.Offline.Store("owner/x", protocol.MessageMsg{Content: "a", Timestamp: time.Now()})
	hub.Offline.Store("owner/x", protocol.MessageMsg{Content: "b", Timestamp: time.Now()})
	resp := doReq(t, ts, "GET", "/messages/owner/x", tok, nil)
	var out struct {
		Messages []protocol.MessageMsg `json:"messages"`
	}
	readJSON(t, resp, &out)
	if len(out.Messages) != 2 {
		t.Fatalf("want 2, got %d", len(out.Messages))
	}
}

func TestHandleGetMessages_EmptyReturnsEmptyArray(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tok := mintToken(t, auth, "x")
	resp := doReq(t, ts, "GET", "/messages/owner/nothing", tok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	var out struct {
		Messages []protocol.MessageMsg `json:"messages"`
	}
	readJSON(t, resp, &out)
	if len(out.Messages) != 0 {
		t.Fatalf("len = %d, want 0", len(out.Messages))
	}
}

func TestHandleGetMessages_EmptyPathReturns400(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tok := mintToken(t, auth, "x")
	resp := doReq(t, ts, "GET", "/messages/", tok, nil)
	if resp.StatusCode != 400 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	if !strings.Contains(readBody(t, resp), "agent_id required") {
		t.Fatalf("bad body")
	}
}

func TestHandleGetMessages_WrongMethod405(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tok := mintToken(t, auth, "x")
	resp := doReq(t, ts, "POST", "/messages/foo/bar", tok, nil)
	if resp.StatusCode != 405 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

func TestHandleGetMessages_Unauthed(t *testing.T) {
	ts, _, _ := newTestServer(t)
	resp := doReq(t, ts, "GET", "/messages/foo/bar", "", nil)
	if resp.StatusCode != 401 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

// --- Admin invite ---

func TestHandleAdminInvite_PostReturnsUsableCode(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	resp := doReq(t, ts, "POST", "/admin/invite", "", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	var out map[string]string
	readJSON(t, resp, &out)
	code := out["invite_code"]
	if code == "" {
		t.Fatal("no code")
	}
	if _, err := auth.RedeemInvite(code, "test-dev"); err != nil {
		t.Fatalf("redeem: %v", err)
	}
}

func TestHandleAdminInvite_WrongMethod405(t *testing.T) {
	ts, _, _ := newTestServer(t)
	resp := doReq(t, ts, "GET", "/admin/invite", "", nil)
	if resp.StatusCode != 405 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

// --- Admin devices ---

func TestHandleAdminDevices_GetLists(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	mintToken(t, auth, "laptop-a")
	mintToken(t, auth, "laptop-b")
	resp := doReq(t, ts, "GET", "/admin/devices", "", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	var out struct {
		Devices []DeviceInfo `json:"devices"`
	}
	readJSON(t, resp, &out)
	if len(out.Devices) != 2 {
		t.Fatalf("want 2, got %d", len(out.Devices))
	}
	// Assert the actual device names round-trip — a stub returning two
	// arbitrary devices would fail here.
	names := map[string]bool{}
	for _, d := range out.Devices {
		names[d.Name] = true
	}
	if !names["laptop-a"] || !names["laptop-b"] {
		t.Fatalf("names = %v, want both laptop-a and laptop-b", names)
	}
}

func TestHandleAdminDevices_DeleteRevokes(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tok := mintToken(t, auth, "a")
	resp := doReq(t, ts, "DELETE", "/admin/devices", "", map[string]string{"token": tok})
	if resp.StatusCode != 200 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	if auth.ValidateToken(tok) {
		t.Fatal("still valid")
	}
}

func TestHandleAdminDevices_DeleteInvalidJSON(t *testing.T) {
	ts, _, _ := newTestServer(t)
	resp := doReq(t, ts, "DELETE", "/admin/devices", "", "{bad")
	if resp.StatusCode != 400 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

func TestHandleAdminDevices_WrongMethod405(t *testing.T) {
	ts, _, _ := newTestServer(t)
	resp := doReq(t, ts, "PUT", "/admin/devices", "", nil)
	if resp.StatusCode != 405 {
		t.Fatalf("status: %d", resp.StatusCode)
	}
}

// --- WebSocket ---

func TestHandleWebSocket_RejectsNonAuthFirstFrame(t *testing.T) {
	ts, _, _ := newTestServer(t)
	c, _, err := websocket.DefaultDialer.Dial(wsURL(ts), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	c.WriteJSON(protocol.Envelope{Type: "register", RegisterMsg: &protocol.RegisterMsg{Owner: "o", Name: "n"}})
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var env protocol.Envelope
	if err := c.ReadJSON(&env); err != nil {
		t.Fatalf("read: %v", err)
	}
	if env.Type != "error" || env.ErrorMsg == nil || env.ErrorMsg.Error != "first message must be auth" {
		t.Fatalf("bad env: %+v", env)
	}
}

func TestHandleWebSocket_RejectsInvalidToken(t *testing.T) {
	ts, _, _ := newTestServer(t)
	c, _, err := websocket.DefaultDialer.Dial(wsURL(ts), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	c.WriteJSON(protocol.Envelope{Type: "auth", AuthMsg: &protocol.AuthMsg{DeviceToken: "not-real"}})
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var env protocol.Envelope
	if err := c.ReadJSON(&env); err != nil {
		t.Fatalf("read: %v", err)
	}
	if env.Type != "error" || env.ErrorMsg.Error != "invalid device token" {
		t.Fatalf("bad env: %+v", env)
	}
}

func TestHandleWebSocket_RejectsMalformedFirstFrame(t *testing.T) {
	ts, _, _ := newTestServer(t)
	c, _, err := websocket.DefaultDialer.Dial(wsURL(ts), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	c.WriteMessage(websocket.TextMessage, []byte("not json"))
	c.SetReadDeadline(time.Now().Add(1 * time.Second))
	if _, _, err := c.ReadMessage(); err == nil {
		t.Fatal("expected error")
	}
}

func TestHandleWebSocket_RejectsNonRegisterSecondFrame(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tok := mintToken(t, auth, "x")
	c, _, err := websocket.DefaultDialer.Dial(wsURL(ts), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	c.WriteJSON(protocol.Envelope{Type: "auth", AuthMsg: &protocol.AuthMsg{DeviceToken: tok}})
	c.WriteJSON(protocol.Envelope{Type: "message", SendMsg: &protocol.SendMsg{To: "x/y", Content: "z"}})
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var env protocol.Envelope
	if err := c.ReadJSON(&env); err != nil {
		t.Fatalf("read: %v", err)
	}
	if env.Type != "error" || env.ErrorMsg.Error != "second message must be register" {
		t.Fatalf("bad env: %+v", env)
	}
}

func TestHandleWebSocket_SuccessfulRegistration(t *testing.T) {
	ts, auth, hub := newTestServer(t)
	tok := mintToken(t, auth, "x")
	c := dialAndHandshake(t, ts, tok, protocol.RegisterMsg{Owner: "alice", Name: "a", Project: "p"})
	waitForAgent(t, hub, "alice/a", true, 500*time.Millisecond)
	c.Close()
	waitForAgent(t, hub, "alice/a", false, 500*time.Millisecond)
}

func TestHandleWebSocket_RelaysSendMessageSetsFromField(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tokA := mintToken(t, auth, "a")
	tokB := mintToken(t, auth, "b")
	_ = dialAndHandshake(t, ts, tokA, protocol.RegisterMsg{Owner: "alice", Name: "a", Project: "p"})
	cB := dialAndHandshake(t, ts, tokB, protocol.RegisterMsg{Owner: "bob", Name: "b", Project: "p"})
	// A sends to B
	// Reuse cA
	// Actually need cA here — re-dial via handshake already returns connection
	// so rebind:
	// We need cA for writing. dialAndHandshake returned it already, let's recapture:
	// Redo:
	// (Already have _ for A; need to keep it.)
	// Reset
	cA := dialAndHandshake(t, ts, mintToken(t, auth, "a2"), protocol.RegisterMsg{Owner: "alice2", Name: "a", Project: "p"})
	cA.WriteJSON(protocol.Envelope{Type: "message", SendMsg: &protocol.SendMsg{To: "bob/b", Content: "ping"}})
	// Drain any agent_online frames on B until we see the message
	cB.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		var env protocol.Envelope
		if err := cB.ReadJSON(&env); err != nil {
			t.Fatalf("read: %v", err)
		}
		if env.Type == "message" {
			if env.MessageMsg.Content != "ping" {
				t.Fatalf("bad content: %q", env.MessageMsg.Content)
			}
			if env.MessageMsg.From != "alice2/a" {
				t.Fatalf("bad from: %q", env.MessageMsg.From)
			}
			if env.MessageMsg.Timestamp.IsZero() {
				t.Fatal("zero timestamp")
			}
			return
		}
	}
}

func TestHandleWebSocket_ListAgentsCommand(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tokA := mintToken(t, auth, "a")
	tokB := mintToken(t, auth, "b")
	cA := dialAndHandshake(t, ts, tokA, protocol.RegisterMsg{Owner: "alice", Name: "a", Project: "demo"})
	_ = dialAndHandshake(t, ts, tokB, protocol.RegisterMsg{Owner: "bob", Name: "b", Project: "demo"})

	cA.WriteJSON(protocol.Envelope{Type: "list_agents", ListAgentsMsg: &protocol.ListAgentsMsg{FilterProject: "demo"}})
	cA.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		var env protocol.Envelope
		if err := cA.ReadJSON(&env); err != nil {
			t.Fatalf("read: %v", err)
		}
		if env.Type == "agents_list" {
			if len(env.AgentsListMsg.Agents) != 2 {
				t.Fatalf("want 2, got %d", len(env.AgentsListMsg.Agents))
			}
			return
		}
	}
}

func TestHandleWebSocket_DisconnectTriggersUnregister(t *testing.T) {
	ts, auth, hub := newTestServer(t)
	tok := mintToken(t, auth, "x")
	c := dialAndHandshake(t, ts, tok, protocol.RegisterMsg{Owner: "solo", Name: "s", Project: "p"})
	waitForAgent(t, hub, "solo/s", true, 500*time.Millisecond)
	c.Close()
	waitForAgent(t, hub, "solo/s", false, 500*time.Millisecond)
}

func TestHandleWebSocket_NonWebSocketRequest(t *testing.T) {
	ts, _, _ := newTestServer(t)
	resp, err := http.Get(ts.URL + "/ws")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", resp.StatusCode)
	}
}

func TestHandleWebSocket_ReadErrorAfterAuth(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tok := mintToken(t, auth, "test-dev-rae")

	c, _, err := websocket.DefaultDialer.Dial(wsURL(ts), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if err := c.WriteJSON(protocol.Envelope{Type: "auth", AuthMsg: &protocol.AuthMsg{DeviceToken: tok}}); err != nil {
		t.Fatalf("auth: %v", err)
	}
	c.Close()
	time.Sleep(100 * time.Millisecond)
}

func TestHandleWebSocket_DuplicateRegisterReplaces(t *testing.T) {
	ts, auth, hub := newTestServer(t)
	tok := mintToken(t, auth, "dup-dev")

	c1 := dialAndHandshake(t, ts, tok, protocol.RegisterMsg{
		Name: "a", Owner: "alice", Project: "p", Description: "first",
	})
	defer c1.Close()

	waitForAgent(t, hub, "alice/a", true, 500*time.Millisecond)

	c2, _, err := websocket.DefaultDialer.Dial(wsURL(ts), nil)
	if err != nil {
		t.Fatalf("dial 2: %v", err)
	}
	defer c2.Close()

	tok2 := mintToken(t, auth, "dup-dev-2")
	c2.WriteJSON(protocol.Envelope{Type: "auth", AuthMsg: &protocol.AuthMsg{DeviceToken: tok2}})
	c2.WriteJSON(protocol.Envelope{Type: "register", RegisterMsg: &protocol.RegisterMsg{
		Name: "a", Owner: "alice", Project: "p", Description: "second",
	}})

	c2.SetReadDeadline(time.Now().Add(2 * time.Second))
	var env protocol.Envelope
	if err := c2.ReadJSON(&env); err != nil {
		t.Fatalf("read: %v", err)
	}
	if env.Type != "registered" {
		t.Errorf("type = %q, want registered", env.Type)
	}

	// The hub must show exactly one entry for alice/a, with the "second"
	// description, proving replacement (not duplication).
	agents := hub.ListAgents("")
	count := 0
	var aliceDesc string
	for _, a := range agents {
		if a.AgentID == "alice/a" {
			count++
			aliceDesc = a.Description
		}
	}
	if count != 1 {
		t.Fatalf("alice/a entries = %d, want 1", count)
	}
	if aliceDesc != "second" {
		t.Errorf("description = %q, want %q (replacement should win)", aliceDesc, "second")
	}

	// c1 should have been closed by the hub during replacement. A read on
	// it should fail (or return a close frame).
	c1.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	var stray protocol.Envelope
	if err := c1.ReadJSON(&stray); err == nil {
		t.Error("c1 should have been closed, but a read succeeded")
	}
}

// --- wsConn concurrency ---

func TestWsConn_SendIsSerialized(t *testing.T) {
	ts, auth, _ := newTestServer(t)
	tokA := mintToken(t, auth, "a")
	tokB := mintToken(t, auth, "b")
	httpTok := mintToken(t, auth, "http")
	// Register an HTTP sender agent under httpTok so we can claim from.
	_ = dialAndHandshake(t, ts, httpTok, protocol.RegisterMsg{Owner: "http", Name: "sender", Project: "p"})
	_ = dialAndHandshake(t, ts, tokA, protocol.RegisterMsg{Owner: "alice", Name: "a", Project: "p"})
	cB := dialAndHandshake(t, ts, tokB, protocol.RegisterMsg{Owner: "bob", Name: "b", Project: "p"})

	const N = 50
	var wg sync.WaitGroup
	for i := 0; i < N; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body := map[string]interface{}{
				"from":    "http/sender",
				"to":      "bob/b",
				"content": "msg-" + itoa(i),
			}
			resp := doReq(t, ts, "POST", "/message", httpTok, body)
			resp.Body.Close()
		}(i)
	}
	wg.Wait()

	seen := make(map[string]bool)
	cB.SetReadDeadline(time.Now().Add(5 * time.Second))
	for len(seen) < N {
		var env protocol.Envelope
		if err := cB.ReadJSON(&env); err != nil {
			t.Fatalf("read after %d: %v", len(seen), err)
		}
		if env.Type != "message" {
			continue
		}
		if seen[env.MessageMsg.Content] {
			t.Fatalf("dup: %s", env.MessageMsg.Content)
		}
		seen[env.MessageMsg.Content] = true
	}
	if len(seen) != N {
		t.Fatalf("want %d, got %d", N, len(seen))
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := false
	if i < 0 {
		neg = true
		i = -i
	}
	var b [20]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	s := string(b[pos:])
	if neg {
		s = "-" + s
	}
	return s
}
