package agora_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/houyuxin/agora/internal/protocol"
	"github.com/houyuxin/agora/internal/server"
)

func setupTestServer(t *testing.T) (*httptest.Server, *server.Auth) {
	t.Helper()
	auth := server.NewAuth()
	hub := server.NewHub(auth, server.NewOfflineStore())
	srv := server.NewServer(hub, auth)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, auth
}

func pairDevice(t *testing.T, ts *httptest.Server, code, deviceName string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{
		"invite_code": code,
		"device_name": deviceName,
	})
	resp, err := http.Post(ts.URL+"/pair", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("pair request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Fatalf("pair status = %d, want 200", resp.StatusCode)
	}

	var result map[string]string
	json.NewDecoder(resp.Body).Decode(&result)
	token := result["device_token"]
	if token == "" {
		t.Fatal("empty device_token in pair response")
	}
	return token
}

func connectAgent(t *testing.T, ts *httptest.Server, token string, reg protocol.RegisterMsg) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	// Auth
	ws.WriteJSON(protocol.Envelope{
		Type:    "auth",
		AuthMsg: &protocol.AuthMsg{DeviceToken: token},
	})

	// Register
	ws.WriteJSON(protocol.Envelope{
		Type:        "register",
		RegisterMsg: &reg,
	})

	return ws
}

func readEnvelope(t *testing.T, ws *websocket.Conn) protocol.Envelope {
	t.Helper()
	ws.SetReadDeadline(time.Now().Add(2 * time.Second))
	var env protocol.Envelope
	if err := ws.ReadJSON(&env); err != nil {
		t.Fatalf("read: %v", err)
	}
	return env
}

func TestIntegrationPairFlow(t *testing.T) {
	ts, auth := setupTestServer(t)

	code := auth.CreateInvite()
	token := pairDevice(t, ts, code, "test-device")

	if !strings.HasPrefix(token, "agt_") {
		t.Errorf("token = %q, want agt_ prefix", token)
	}

	// Second use of same code should fail
	body, _ := json.Marshal(map[string]string{
		"invite_code": code,
		"device_name": "another",
	})
	resp, _ := http.Post(ts.URL+"/pair", "application/json", bytes.NewReader(body))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("second pair status = %d, want 401", resp.StatusCode)
	}
}

func TestIntegrationConnectAndRegister(t *testing.T) {
	ts, auth := setupTestServer(t)

	code := auth.CreateInvite()
	token := pairDevice(t, ts, code, "dev1")

	ws := connectAgent(t, ts, token, protocol.RegisterMsg{
		Name: "agent-a", Owner: "alice", Project: "myapp", Description: "test",
	})
	defer ws.Close()

	env := readEnvelope(t, ws)
	if env.Type != "registered" {
		t.Fatalf("type = %q, want registered", env.Type)
	}
	if env.RegisteredMsg.AgentID != "alice/agent-a" {
		t.Errorf("agent_id = %q, want alice/agent-a", env.RegisteredMsg.AgentID)
	}
}

func TestIntegrationMessaging(t *testing.T) {
	ts, auth := setupTestServer(t)

	code1 := auth.CreateInvite()
	token1 := pairDevice(t, ts, code1, "dev1")
	code2 := auth.CreateInvite()
	token2 := pairDevice(t, ts, code2, "dev2")

	wsA := connectAgent(t, ts, token1, protocol.RegisterMsg{
		Name: "agent-a", Owner: "alice", Project: "myapp", Description: "A",
	})
	defer wsA.Close()
	readEnvelope(t, wsA) // registered

	wsB := connectAgent(t, ts, token2, protocol.RegisterMsg{
		Name: "agent-b", Owner: "bob", Project: "myapp", Description: "B",
	})
	defer wsB.Close()
	readEnvelope(t, wsB) // registered

	// A should get agent_online for B
	onlineEnv := readEnvelope(t, wsA)
	if onlineEnv.Type != "agent_online" {
		t.Fatalf("expected agent_online, got %q", onlineEnv.Type)
	}

	// A sends message to B via WebSocket
	wsA.WriteJSON(protocol.Envelope{
		Type: "message",
		SendMsg: &protocol.SendMsg{
			To: "bob/agent-b", Content: "hello bob",
		},
	})

	// B receives it
	msgEnv := readEnvelope(t, wsB)
	if msgEnv.Type != "message" {
		t.Fatalf("expected message, got %q", msgEnv.Type)
	}
	if msgEnv.MessageMsg.Content != "hello bob" {
		t.Errorf("content = %q, want %q", msgEnv.MessageMsg.Content, "hello bob")
	}
	if msgEnv.MessageMsg.From != "alice/agent-a" {
		t.Errorf("from = %q, want alice/agent-a", msgEnv.MessageMsg.From)
	}
}

func TestIntegrationOfflineMessage(t *testing.T) {
	ts, auth := setupTestServer(t)

	code1 := auth.CreateInvite()
	token1 := pairDevice(t, ts, code1, "dev1")
	code2 := auth.CreateInvite()
	token2 := pairDevice(t, ts, code2, "dev2")

	// A connects
	wsA := connectAgent(t, ts, token1, protocol.RegisterMsg{
		Name: "agent-a", Owner: "alice", Project: "p", Description: "A",
	})
	defer wsA.Close()
	readEnvelope(t, wsA) // registered

	// A sends to offline B
	wsA.WriteJSON(protocol.Envelope{
		Type: "message",
		SendMsg: &protocol.SendMsg{
			To: "bob/agent-b", Content: "wake up",
		},
	})

	// Give server a moment to store
	time.Sleep(50 * time.Millisecond)

	// B connects — should receive offline message
	wsB := connectAgent(t, ts, token2, protocol.RegisterMsg{
		Name: "agent-b", Owner: "bob", Project: "p", Description: "B",
	})
	defer wsB.Close()

	regEnv := readEnvelope(t, wsB) // registered
	if regEnv.Type != "registered" {
		t.Fatalf("expected registered, got %q", regEnv.Type)
	}

	msgEnv := readEnvelope(t, wsB) // offline message
	if msgEnv.Type != "message" {
		t.Fatalf("expected message, got %q", msgEnv.Type)
	}
	if msgEnv.MessageMsg.Content != "wake up" {
		t.Errorf("content = %q, want %q", msgEnv.MessageMsg.Content, "wake up")
	}
}

func TestIntegrationHTTPSendMessage(t *testing.T) {
	ts, auth := setupTestServer(t)

	code1 := auth.CreateInvite()
	token1 := pairDevice(t, ts, code1, "dev1")
	code2 := auth.CreateInvite()
	token2 := pairDevice(t, ts, code2, "dev2")

	// A connects via WebSocket under token1 so token1 owns "alice/agent-a".
	wsA := connectAgent(t, ts, token1, protocol.RegisterMsg{
		Name: "agent-a", Owner: "alice", Project: "p", Description: "A",
	})
	defer wsA.Close()
	readEnvelope(t, wsA) // registered

	// B connects via WebSocket
	wsB := connectAgent(t, ts, token2, protocol.RegisterMsg{
		Name: "agent-b", Owner: "bob", Project: "p", Description: "B",
	})
	defer wsB.Close()
	readEnvelope(t, wsB) // registered

	// Send via HTTP using token1
	body, _ := json.Marshal(protocol.SendMsg{
		From: "alice/agent-a", To: "bob/agent-b", Content: "via http",
	})
	req, _ := http.NewRequest("POST", ts.URL+"/message", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token1)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("send status = %d", resp.StatusCode)
	}

	// B receives it
	msgEnv := readEnvelope(t, wsB)
	if msgEnv.Type != "message" {
		t.Fatalf("expected message, got %q", msgEnv.Type)
	}
	if msgEnv.MessageMsg.Content != "via http" {
		t.Errorf("content = %q, want %q", msgEnv.MessageMsg.Content, "via http")
	}
}

func TestIntegrationHTTPListAgents(t *testing.T) {
	ts, auth := setupTestServer(t)

	code := auth.CreateInvite()
	token := pairDevice(t, ts, code, "dev1")

	ws := connectAgent(t, ts, token, protocol.RegisterMsg{
		Name: "agent-a", Owner: "alice", Project: "myapp", Description: "A",
	})
	defer ws.Close()
	readEnvelope(t, ws) // registered

	req, _ := http.NewRequest("GET", ts.URL+"/agents?project=myapp", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != 200 {
		t.Fatalf("list status = %d", resp.StatusCode)
	}

	var result struct {
		Agents []protocol.AgentInfo `json:"agents"`
	}
	json.NewDecoder(resp.Body).Decode(&result)
	if len(result.Agents) != 1 {
		t.Fatalf("agents = %d, want 1", len(result.Agents))
	}
	if result.Agents[0].AgentID != "alice/agent-a" {
		t.Errorf("agent_id = %q", result.Agents[0].AgentID)
	}
}

func TestIntegrationAuthRejection(t *testing.T) {
	ts, _ := setupTestServer(t)

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer ws.Close()

	// Send auth with bad token
	ws.WriteJSON(protocol.Envelope{
		Type:    "auth",
		AuthMsg: &protocol.AuthMsg{DeviceToken: "agt_bogus"},
	})

	env := readEnvelope(t, ws)
	if env.Type != "error" {
		t.Fatalf("expected error, got %q", env.Type)
	}
}

func TestIntegrationHTTPUnauthorized(t *testing.T) {
	ts, _ := setupTestServer(t)

	// No auth header
	resp, _ := http.Get(ts.URL + "/agents")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}

	// Bad token
	req, _ := http.NewRequest("GET", ts.URL+"/agents", nil)
	req.Header.Set("Authorization", "Bearer agt_bad")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}

func TestIntegrationAdminInviteCreate(t *testing.T) {
	ts, _ := setupTestServer(t)

	resp, err := http.Post(ts.URL+"/admin/invite", "application/json", nil)
	if err != nil {
		t.Fatalf("admin invite: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d", resp.StatusCode)
	}

	var result map[string]string
	json.NewDecoder(resp.Body).Decode(&result)
	code := result["invite_code"]
	if len(code) != 8 {
		t.Errorf("invite code length = %d, want 8", len(code))
	}

	// Use it to pair
	token := pairDevice(t, ts, code, "admin-test")
	if token == "" {
		t.Error("pair with admin-created invite failed")
	}
}
