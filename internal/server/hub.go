package server

import (
	"fmt"
	"sync"
	"time"

	"github.com/houyuxin/agora/internal/protocol"
)

// Conn is the interface for sending messages to a connected agent.
// Implemented by real WebSocket connections and mock connections in tests.
type Conn interface {
	Send(env protocol.Envelope) error
	Close() error
}

type agentEntry struct {
	conn        Conn
	deviceToken string
	info        protocol.AgentInfo
}

type Hub struct {
	mu      sync.RWMutex
	auth    *Auth
	Offline *OfflineStore
	agents  map[string]*agentEntry // agent_id → entry
}

func NewHub(auth *Auth, offline *OfflineStore) *Hub {
	return &Hub{
		auth:    auth,
		Offline: offline,
		agents:  make(map[string]*agentEntry),
	}
}

func (h *Hub) RegisterAgent(conn Conn, deviceToken string, reg protocol.RegisterMsg) error {
	agentID := fmt.Sprintf("%s/%s", reg.Owner, reg.Name)
	now := time.Now()

	info := protocol.AgentInfo{
		AgentID:     agentID,
		Project:     reg.Project,
		Description: reg.Description,
		OnlineSince: now,
	}

	h.mu.Lock()

	// If agent already registered, close old connection
	if old, ok := h.agents[agentID]; ok {
		old.conn.Close()
	}

	h.agents[agentID] = &agentEntry{
		conn:        conn,
		deviceToken: deviceToken,
		info:        info,
	}

	// Collect current online agents (excluding self) for the registered response
	online := make([]protocol.AgentInfo, 0)
	for id, entry := range h.agents {
		if id != agentID {
			online = append(online, entry.info)
		}
	}

	h.mu.Unlock()

	// Send registered response
	conn.Send(protocol.Envelope{
		Type: "registered",
		RegisteredMsg: &protocol.RegisteredMsg{
			AgentID:      agentID,
			OnlineAgents: online,
		},
	})

	// Broadcast agent_online to others
	h.broadcast(agentID, protocol.Envelope{
		Type: "agent_online",
		AgentOnlineMsg: &protocol.AgentOnlineMsg{
			AgentID:     agentID,
			Project:     reg.Project,
			Description: reg.Description,
		},
	})

	// Deliver offline messages
	offlineMsgs := h.Offline.Retrieve(agentID)
	for _, msg := range offlineMsgs {
		conn.Send(protocol.Envelope{
			Type:       "message",
			MessageMsg: &msg,
		})
	}

	return nil
}

func (h *Hub) UnregisterAgent(agentID string) {
	h.mu.Lock()
	entry, ok := h.agents[agentID]
	if ok {
		delete(h.agents, agentID)
		entry.conn.Close()
	}
	h.mu.Unlock()

	if ok {
		h.broadcast(agentID, protocol.Envelope{
			Type: "agent_offline",
			AgentOfflineMsg: &protocol.AgentOfflineMsg{
				AgentID: agentID,
			},
		})
	}
}

func (h *Hub) RouteMessage(msg protocol.SendMsg) {
	now := time.Now()
	deliveryMsg := protocol.MessageMsg{
		From:      msg.From,
		To:        msg.To,
		Content:   msg.Content,
		Context:   msg.Context,
		Timestamp: now,
	}

	h.mu.RLock()
	target, online := h.agents[msg.To]
	h.mu.RUnlock()

	if online {
		target.conn.Send(protocol.Envelope{
			Type:       "message",
			MessageMsg: &deliveryMsg,
		})
	} else {
		h.Offline.Store(msg.To, deliveryMsg)
	}
}

func (h *Hub) ListAgents(filterProject string) []protocol.AgentInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()

	result := make([]protocol.AgentInfo, 0, len(h.agents))
	for _, entry := range h.agents {
		if filterProject == "" || entry.info.Project == filterProject {
			result = append(result, entry.info)
		}
	}
	return result
}

func (h *Hub) broadcast(excludeAgentID string, env protocol.Envelope) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for id, entry := range h.agents {
		if id != excludeAgentID {
			entry.conn.Send(env)
		}
	}
}
