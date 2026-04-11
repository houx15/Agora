package server

import (
	"testing"
	"time"

	"github.com/houyuxin/agora/internal/protocol"
)

func TestOfflineStoreAndRetrieve(t *testing.T) {
	store := NewOfflineStore()
	msg := protocol.MessageMsg{
		From:      "a/agent1",
		To:        "b/agent2",
		Content:   "hello",
		Timestamp: time.Now(),
	}
	store.Store("b/agent2", msg)

	msgs := store.Retrieve("b/agent2")
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want 1", len(msgs))
	}
	if msgs[0].Content != "hello" {
		t.Errorf("content = %q, want %q", msgs[0].Content, "hello")
	}
}

func TestOfflineRetrieveClears(t *testing.T) {
	store := NewOfflineStore()
	msg := protocol.MessageMsg{
		From: "a/agent1", To: "b/agent2", Content: "hi", Timestamp: time.Now(),
	}
	store.Store("b/agent2", msg)
	store.Retrieve("b/agent2")

	msgs := store.Retrieve("b/agent2")
	if len(msgs) != 0 {
		t.Fatalf("got %d messages after retrieve, want 0", len(msgs))
	}
}

func TestOfflineMaxMessages(t *testing.T) {
	store := NewOfflineStore()
	for i := 0; i < 110; i++ {
		store.Store("b/agent2", protocol.MessageMsg{
			From: "a/agent1", To: "b/agent2", Content: "msg", Timestamp: time.Now(),
		})
	}

	msgs := store.Retrieve("b/agent2")
	if len(msgs) != 100 {
		t.Fatalf("got %d messages, want 100 (max cap)", len(msgs))
	}
}

func TestOfflineExpiry(t *testing.T) {
	store := NewOfflineStore()
	old := protocol.MessageMsg{
		From: "a/agent1", To: "b/agent2", Content: "old",
		Timestamp: time.Now().Add(-25 * time.Hour),
	}
	fresh := protocol.MessageMsg{
		From: "a/agent1", To: "b/agent2", Content: "fresh",
		Timestamp: time.Now(),
	}
	store.Store("b/agent2", old)
	store.Store("b/agent2", fresh)

	msgs := store.Retrieve("b/agent2")
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want 1 (expired filtered out)", len(msgs))
	}
	if msgs[0].Content != "fresh" {
		t.Errorf("content = %q, want %q", msgs[0].Content, "fresh")
	}
}

func TestOfflineRetrieveEmpty(t *testing.T) {
	store := NewOfflineStore()
	msgs := store.Retrieve("nonexistent/agent")
	if len(msgs) != 0 {
		t.Fatalf("got %d messages for unknown agent, want 0", len(msgs))
	}
}
