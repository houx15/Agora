package server

import (
	"sync"
	"time"

	"github.com/houyuxin/agora/internal/protocol"
)

const (
	maxOfflineMessages = 100
	offlineTTL         = 24 * time.Hour
)

type OfflineStore struct {
	mu       sync.Mutex
	messages map[string][]protocol.MessageMsg // agent_id → messages
}

func NewOfflineStore() *OfflineStore {
	return &OfflineStore{
		messages: make(map[string][]protocol.MessageMsg),
	}
}

func (s *OfflineStore) Store(agentID string, msg protocol.MessageMsg) {
	s.mu.Lock()
	defer s.mu.Unlock()

	msgs := s.messages[agentID]
	msgs = append(msgs, msg)

	// Cap at max
	if len(msgs) > maxOfflineMessages {
		msgs = msgs[len(msgs)-maxOfflineMessages:]
	}
	s.messages[agentID] = msgs
}

func (s *OfflineStore) Retrieve(agentID string) []protocol.MessageMsg {
	s.mu.Lock()
	defer s.mu.Unlock()

	msgs := s.messages[agentID]
	delete(s.messages, agentID)

	// Filter expired
	cutoff := time.Now().Add(-offlineTTL)
	result := make([]protocol.MessageMsg, 0, len(msgs))
	for _, m := range msgs {
		if m.Timestamp.After(cutoff) {
			result = append(result, m)
		}
	}
	return result
}
