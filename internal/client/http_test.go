package client

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/houyuxin/agora/internal/protocol"
)

func TestNewHTTPClient_TrimsTrailingSlash(t *testing.T) {
	inputs := []string{
		"http://example.com/",
		"http://example.com",
		"http://example.com////",
	}
	for _, in := range inputs {
		c := NewHTTPClient(in, "tok")
		if c.serverURL != "http://example.com" {
			t.Errorf("for input %q, serverURL = %q, want %q", in, c.serverURL, "http://example.com")
		}
	}
}

func TestHTTPClient_Pair_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/pair" {
			t.Errorf("path = %s", r.URL.Path)
		}
		var body struct {
			InviteCode string `json:"invite_code"`
			DeviceName string `json:"device_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body.InviteCode != "CODE123" || body.DeviceName != "laptop" {
			t.Errorf("body = %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"device_token":"agt_test123"}`))
	}))
	defer srv.Close()

	c := NewHTTPClient(srv.URL, "")
	tok, err := c.Pair("CODE123", "laptop")
	if err != nil {
		t.Fatalf("pair: %v", err)
	}
	if tok != "agt_test123" {
		t.Errorf("tok = %q", tok)
	}
}

func TestHTTPClient_Pair_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte("invalid invite"))
	}))
	defer srv.Close()

	c := NewHTTPClient(srv.URL, "")
	_, err := c.Pair("X", "Y")
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "pair failed") || !strings.Contains(msg, "401") {
		t.Errorf("error = %q", msg)
	}
}

func TestHTTPClient_Pair_NetworkError(t *testing.T) {
	c := NewHTTPClient("http://127.0.0.1:1", "")
	_, err := c.Pair("X", "Y")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "pair:") {
		t.Errorf("error = %q", err.Error())
	}
}

func TestHTTPClient_Pair_DecodeError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{bad`))
	}))
	defer srv.Close()

	c := NewHTTPClient(srv.URL, "")
	_, err := c.Pair("X", "Y")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "decode:") {
		t.Errorf("error = %q", err.Error())
	}
}

func TestHTTPClient_SendMessage_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/message" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok123" {
			t.Errorf("auth = %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("content-type = %q", got)
		}
		var msg protocol.SendMsg
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			t.Errorf("decode: %v", err)
		}
		if msg.To != "owner/recv" || msg.Content != "hello" {
			t.Errorf("msg = %+v", msg)
		}
		if v, _ := msg.Context["k"].(string); v != "v" {
			t.Errorf("context k = %v", msg.Context["k"])
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()

	c := NewHTTPClient(srv.URL, "tok123")
	if err := c.SendMessage("owner/recv", "hello", map[string]interface{}{"k": "v"}); err != nil {
		t.Fatalf("send: %v", err)
	}
}

func TestHTTPClient_SendMessage_NilContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var m map[string]interface{}
		if err := json.Unmarshal(body, &m); err != nil {
			t.Errorf("unmarshal: %v", err)
		}
		// context should be absent (omitempty) or null
		if v, ok := m["context"]; ok && v != nil {
			t.Errorf("expected context absent/null, got %v", v)
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()

	c := NewHTTPClient(srv.URL, "tok")
	if err := c.SendMessage("a/b", "hi", nil); err != nil {
		t.Fatalf("send: %v", err)
	}
}

func TestHTTPClient_SendMessage_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer srv.Close()

	c := NewHTTPClient(srv.URL, "tok")
	err := c.SendMessage("a/b", "hi", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "server returned 500") {
		t.Errorf("error = %q", err.Error())
	}
}

func TestHTTPClient_SendMessage_NetworkError(t *testing.T) {
	c := NewHTTPClient("http://127.0.0.1:1", "tok")
	err := c.SendMessage("a/b", "hi", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "send:") {
		t.Errorf("error = %q", err.Error())
	}
}

func TestHTTPClient_ListAgents_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"agents":[{"agent_id":"a/b","project":"p","description":"d"},{"agent_id":"c/d","project":"p2","description":"d2"}]}`))
	}))
	defer srv.Close()

	c := NewHTTPClient(srv.URL, "tok")
	agents, err := c.ListAgents("")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(agents) != 2 {
		t.Fatalf("len = %d", len(agents))
	}
	if agents[0].AgentID != "a/b" {
		t.Errorf("agents[0] = %+v", agents[0])
	}
}

func TestHTTPClient_ListAgents_WithProjectFilter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("project"); got != "demo" {
			t.Errorf("project query = %q", got)
		}
		_, _ = w.Write([]byte(`{"agents":[{"agent_id":"a/b","project":"demo","description":"d"}]}`))
	}))
	defer srv.Close()

	c := NewHTTPClient(srv.URL, "tok")
	agents, err := c.ListAgents("demo")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(agents) != 1 {
		t.Errorf("len = %d", len(agents))
	}
}

func TestHTTPClient_ListAgents_AuthHeaderSet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer tok456" {
			t.Errorf("auth = %q", got)
		}
		_, _ = w.Write([]byte(`{"agents":[]}`))
	}))
	defer srv.Close()

	c := NewHTTPClient(srv.URL, "tok456")
	if _, err := c.ListAgents(""); err != nil {
		t.Fatalf("list: %v", err)
	}
}

func TestHTTPClient_ListAgents_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
	}))
	defer srv.Close()

	c := NewHTTPClient(srv.URL, "tok")
	_, err := c.ListAgents("")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "server returned 401") {
		t.Errorf("error = %q", err.Error())
	}
}

func TestHTTPClient_ListAgents_NetworkError(t *testing.T) {
	c := NewHTTPClient("http://127.0.0.1:1", "tok")
	_, err := c.ListAgents("")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "list:") {
		t.Errorf("error = %q", err.Error())
	}
}

func TestHTTPClient_ListAgents_DecodeError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{bad`))
	}))
	defer srv.Close()

	c := NewHTTPClient(srv.URL, "tok")
	_, err := c.ListAgents("")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "decode:") {
		t.Errorf("error = %q", err.Error())
	}
}
