package server

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/houyuxin/agora/internal/protocol"
)

// MockConn implements a simple message collector for testing hub logic.
type MockConn struct {
	mu       sync.Mutex
	messages []protocol.Envelope
	closed   bool
}

func (c *MockConn) Send(env protocol.Envelope) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.messages = append(c.messages, env)
	return nil
}

func (c *MockConn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	return nil
}

func (c *MockConn) Messages() []protocol.Envelope {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := make([]protocol.Envelope, len(c.messages))
	copy(cp, c.messages)
	return cp
}

func TestHubRegisterAgent(t *testing.T) {
	hub := NewHub(NewAuth(), NewOfflineStore())
	conn := &MockConn{}

	hub.RegisterAgent(conn, "token1", protocol.RegisterMsg{
		Name: "sdk-agent", Owner: "monkey", Project: "myapp", Description: "SDK dev",
	})

	agents := hub.ListAgents("")
	if len(agents) != 1 {
		t.Fatalf("agents count = %d, want 1", len(agents))
	}
	if agents[0].AgentID != "monkey/sdk-agent" {
		t.Errorf("agent_id = %q, want %q", agents[0].AgentID, "monkey/sdk-agent")
	}
}

func TestHubRegisterSendsRegisteredResponse(t *testing.T) {
	hub := NewHub(NewAuth(), NewOfflineStore())
	conn := &MockConn{}

	hub.RegisterAgent(conn, "token1", protocol.RegisterMsg{
		Name: "sdk-agent", Owner: "monkey", Project: "myapp", Description: "SDK dev",
	})

	msgs := conn.Messages()
	if len(msgs) == 0 {
		t.Fatal("no messages sent to agent")
	}
	if msgs[0].Type != "registered" {
		t.Errorf("type = %q, want %q", msgs[0].Type, "registered")
	}
	if msgs[0].RegisteredMsg.AgentID != "monkey/sdk-agent" {
		t.Errorf("agent_id = %q, want %q", msgs[0].RegisteredMsg.AgentID, "monkey/sdk-agent")
	}
}

func TestHubBroadcastOnline(t *testing.T) {
	hub := NewHub(NewAuth(), NewOfflineStore())
	connA := &MockConn{}
	connB := &MockConn{}

	hub.RegisterAgent(connA, "token1", protocol.RegisterMsg{
		Name: "agent-a", Owner: "alice", Project: "p", Description: "A",
	})
	hub.RegisterAgent(connB, "token2", protocol.RegisterMsg{
		Name: "agent-b", Owner: "bob", Project: "p", Description: "B",
	})

	// Agent A should have received agent_online for B
	msgsA := connA.Messages()
	found := false
	for _, m := range msgsA {
		if m.Type == "agent_online" && m.AgentOnlineMsg != nil && m.AgentOnlineMsg.AgentID == "bob/agent-b" {
			found = true
		}
	}
	if !found {
		t.Error("agent A did not receive agent_online for agent B")
	}
}

func TestHubBroadcastOffline(t *testing.T) {
	hub := NewHub(NewAuth(), NewOfflineStore())
	connA := &MockConn{}
	connB := &MockConn{}

	hub.RegisterAgent(connA, "token1", protocol.RegisterMsg{
		Name: "agent-a", Owner: "alice", Project: "p", Description: "A",
	})
	hub.RegisterAgent(connB, "token2", protocol.RegisterMsg{
		Name: "agent-b", Owner: "bob", Project: "p", Description: "B",
	})

	hub.UnregisterAgent("bob/agent-b")

	msgsA := connA.Messages()
	found := false
	for _, m := range msgsA {
		if m.Type == "agent_offline" && m.AgentOfflineMsg != nil && m.AgentOfflineMsg.AgentID == "bob/agent-b" {
			found = true
		}
	}
	if !found {
		t.Error("agent A did not receive agent_offline for agent B")
	}
}

func TestHubRouteMessageOnline(t *testing.T) {
	hub := NewHub(NewAuth(), NewOfflineStore())
	connA := &MockConn{}
	connB := &MockConn{}

	hub.RegisterAgent(connA, "token1", protocol.RegisterMsg{
		Name: "agent-a", Owner: "alice", Project: "p", Description: "A",
	})
	hub.RegisterAgent(connB, "token2", protocol.RegisterMsg{
		Name: "agent-b", Owner: "bob", Project: "p", Description: "B",
	})

	hub.RouteMessage(protocol.SendMsg{
		From: "alice/agent-a", To: "bob/agent-b", Content: "hello",
	})

	msgsB := connB.Messages()
	found := false
	for _, m := range msgsB {
		if m.Type == "message" && m.MessageMsg != nil && m.MessageMsg.Content == "hello" {
			found = true
			if m.MessageMsg.From != "alice/agent-a" {
				t.Errorf("from = %q, want %q", m.MessageMsg.From, "alice/agent-a")
			}
			if m.MessageMsg.Timestamp.IsZero() {
				t.Error("timestamp should be set by server")
			}
		}
	}
	if !found {
		t.Error("agent B did not receive the message")
	}
}

func TestHubRouteMessageOffline(t *testing.T) {
	hub := NewHub(NewAuth(), NewOfflineStore())
	connA := &MockConn{}

	hub.RegisterAgent(connA, "token1", protocol.RegisterMsg{
		Name: "agent-a", Owner: "alice", Project: "p", Description: "A",
	})

	// Send to offline agent
	hub.RouteMessage(protocol.SendMsg{
		From: "alice/agent-a", To: "bob/agent-b", Content: "you there?",
	})

	// Now bob comes online — should receive the stored message
	connB := &MockConn{}
	hub.RegisterAgent(connB, "token2", protocol.RegisterMsg{
		Name: "agent-b", Owner: "bob", Project: "p", Description: "B",
	})

	msgsB := connB.Messages()
	found := false
	for _, m := range msgsB {
		if m.Type == "message" && m.MessageMsg != nil && m.MessageMsg.Content == "you there?" {
			found = true
		}
	}
	if !found {
		t.Error("agent B did not receive offline message on connect")
	}
}

func TestHubListAgentsFilterProject(t *testing.T) {
	hub := NewHub(NewAuth(), NewOfflineStore())

	hub.RegisterAgent(&MockConn{}, "t1", protocol.RegisterMsg{
		Name: "a1", Owner: "alice", Project: "proj-a", Description: "A",
	})
	hub.RegisterAgent(&MockConn{}, "t2", protocol.RegisterMsg{
		Name: "a2", Owner: "bob", Project: "proj-b", Description: "B",
	})

	agents := hub.ListAgents("proj-a")
	if len(agents) != 1 {
		t.Fatalf("filtered agents = %d, want 1", len(agents))
	}
	if agents[0].AgentID != "alice/a1" {
		t.Errorf("agent_id = %q, want %q", agents[0].AgentID, "alice/a1")
	}

	all := hub.ListAgents("")
	if len(all) != 2 {
		t.Fatalf("all agents = %d, want 2", len(all))
	}
}

func TestHubDuplicateRegistration(t *testing.T) {
	hub := NewHub(NewAuth(), NewOfflineStore())
	conn1 := &MockConn{}
	conn2 := &MockConn{}

	hub.RegisterAgent(conn1, "t1", protocol.RegisterMsg{
		Name: "agent-a", Owner: "alice", Project: "p", Description: "first",
	})
	// Same agent_id, different connection — should replace
	hub.RegisterAgent(conn2, "t1", protocol.RegisterMsg{
		Name: "agent-a", Owner: "alice", Project: "p", Description: "second",
	})

	agents := hub.ListAgents("")
	if len(agents) != 1 {
		t.Fatalf("agents = %d, want 1", len(agents))
	}
	if agents[0].Description != "second" {
		t.Errorf("description = %q, want %q", agents[0].Description, "second")
	}
}

// Verify JSON roundtrip of a message through the hub doesn't lose context field
func TestHubRouteMessagePreservesContext(t *testing.T) {
	hub := NewHub(NewAuth(), NewOfflineStore())
	connA := &MockConn{}
	connB := &MockConn{}

	hub.RegisterAgent(connA, "t1", protocol.RegisterMsg{
		Name: "a", Owner: "alice", Project: "p", Description: "A",
	})
	hub.RegisterAgent(connB, "t2", protocol.RegisterMsg{
		Name: "b", Owner: "bob", Project: "p", Description: "B",
	})

	ctx := map[string]interface{}{"commit": "abc123"}
	hub.RouteMessage(protocol.SendMsg{
		From: "alice/a", To: "bob/b", Content: "done", Context: ctx,
	})

	msgsB := connB.Messages()
	for _, m := range msgsB {
		if m.Type == "message" && m.MessageMsg != nil {
			// Verify context survived
			raw, _ := json.Marshal(m.MessageMsg.Context)
			if string(raw) == "{}" || string(raw) == "null" {
				t.Error("context was lost")
			}
			return
		}
	}
	t.Error("message not found")
}

func TestHubAgentsForDevice(t *testing.T) {
	hub := NewHub(NewAuth(), NewOfflineStore())
	hub.RegisterAgent(&MockConn{}, "tokA", protocol.RegisterMsg{Owner: "alice", Name: "a1", Project: "p"})
	hub.RegisterAgent(&MockConn{}, "tokA", protocol.RegisterMsg{Owner: "alice", Name: "a2", Project: "p"})
	hub.RegisterAgent(&MockConn{}, "tokB", protocol.RegisterMsg{Owner: "bob", Name: "b1", Project: "p"})

	gotA := hub.AgentsForDevice("tokA")
	if len(gotA) != 2 || !gotA["alice/a1"] || !gotA["alice/a2"] {
		t.Errorf("tokA agents = %v", gotA)
	}
	gotB := hub.AgentsForDevice("tokB")
	if len(gotB) != 1 || !gotB["bob/b1"] {
		t.Errorf("tokB agents = %v", gotB)
	}
	if len(hub.AgentsForDevice("unknown")) != 0 {
		t.Errorf("unknown token should yield 0")
	}
}

// Suppress unused import warning - time is used indirectly via protocol types
var _ = time.Now
