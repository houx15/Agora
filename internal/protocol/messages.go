package protocol

import (
	"encoding/json"
	"time"
)

// Envelope wraps all WebSocket messages. Type determines which field is populated.
type Envelope struct {
	Type string `json:"type"`

	// Client → Server
	*AuthMsg       `json:",omitempty"`
	*RegisterMsg   `json:",omitempty"`
	*SendMsg       `json:",omitempty"`
	*ListAgentsMsg `json:",omitempty"`

	// Server → Client
	*RegisteredMsg   `json:",omitempty"`
	*AgentOnlineMsg  `json:",omitempty"`
	*AgentOfflineMsg `json:",omitempty"`
	*AgentsListMsg   `json:",omitempty"`
	*MessageMsg      `json:",omitempty"`
	*ErrorMsg        `json:",omitempty"`
}

// MarshalJSON provides type-driven serialization to avoid field ambiguity
// between embedded structs that share field names (e.g. SendMsg and MessageMsg
// both have from/to/content).
func (e Envelope) MarshalJSON() ([]byte, error) {
	// Build a merged map: start with type, then add the active sub-struct fields.
	base := map[string]interface{}{"type": e.Type}

	var sub interface{}
	switch {
	case e.AuthMsg != nil:
		sub = e.AuthMsg
	case e.RegisterMsg != nil:
		sub = e.RegisterMsg
	case e.ListAgentsMsg != nil:
		sub = e.ListAgentsMsg
	case e.RegisteredMsg != nil:
		sub = e.RegisteredMsg
	case e.AgentOnlineMsg != nil:
		sub = e.AgentOnlineMsg
	case e.AgentOfflineMsg != nil:
		sub = e.AgentOfflineMsg
	case e.AgentsListMsg != nil:
		sub = e.AgentsListMsg
	case e.MessageMsg != nil:
		// MessageMsg before SendMsg: both are populated for type "message",
		// but MessageMsg has the timestamp field, so prefer it for serialization.
		sub = e.MessageMsg
	case e.SendMsg != nil:
		sub = e.SendMsg
	case e.ErrorMsg != nil:
		sub = e.ErrorMsg
	}

	if sub != nil {
		subData, err := json.Marshal(sub)
		if err != nil {
			return nil, err
		}
		var subMap map[string]interface{}
		if err := json.Unmarshal(subData, &subMap); err != nil {
			return nil, err
		}
		for k, v := range subMap {
			base[k] = v
		}
	}
	return json.Marshal(base)
}

// UnmarshalJSON provides type-driven deserialization to avoid field ambiguity
// between embedded structs that share field names (e.g. SendMsg and MessageMsg
// both have from/to/content).
func (e *Envelope) UnmarshalJSON(data []byte) error {
	// First pass: extract the type field only.
	var raw struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	e.Type = raw.Type

	// Second pass: unmarshal the appropriate sub-struct based on type.
	switch raw.Type {
	case "auth":
		e.AuthMsg = &AuthMsg{}
		return json.Unmarshal(data, e.AuthMsg)
	case "register":
		e.RegisterMsg = &RegisterMsg{}
		return json.Unmarshal(data, e.RegisterMsg)
	case "list_agents":
		e.ListAgentsMsg = &ListAgentsMsg{}
		return json.Unmarshal(data, e.ListAgentsMsg)
	case "registered":
		e.RegisteredMsg = &RegisteredMsg{}
		return json.Unmarshal(data, e.RegisteredMsg)
	case "agent_online":
		e.AgentOnlineMsg = &AgentOnlineMsg{}
		return json.Unmarshal(data, e.AgentOnlineMsg)
	case "agent_offline":
		e.AgentOfflineMsg = &AgentOfflineMsg{}
		return json.Unmarshal(data, e.AgentOfflineMsg)
	case "agents_list":
		e.AgentsListMsg = &AgentsListMsg{}
		return json.Unmarshal(data, e.AgentsListMsg)
	case "message":
		// "message" type is used for both sending (client→server, SendMsg fields)
		// and delivery (server→client, MessageMsg fields). Populate both so the
		// server can read SendMsg and clients can read MessageMsg.
		e.SendMsg = &SendMsg{}
		json.Unmarshal(data, e.SendMsg)
		e.MessageMsg = &MessageMsg{}
		return json.Unmarshal(data, e.MessageMsg)
	case "error":
		e.ErrorMsg = &ErrorMsg{}
		return json.Unmarshal(data, e.ErrorMsg)
	}
	// Unknown type — no sub-struct to populate, but not an error.
	return nil
}

// --- Client → Server ---

type AuthMsg struct {
	DeviceToken string `json:"device_token"`
}

type RegisterMsg struct {
	Name         string   `json:"name"`
	Owner        string   `json:"owner"`
	Project      string   `json:"project"`
	Description  string   `json:"description"`
	Capabilities []string `json:"capabilities,omitempty"`
}

type SendMsg struct {
	From    string                 `json:"from,omitempty"`
	To      string                 `json:"to"`
	Content string                 `json:"content"`
	Context map[string]interface{} `json:"context,omitempty"`
}

type ListAgentsMsg struct {
	FilterProject string `json:"filter_project,omitempty"`
}

// --- Server → Client ---

type RegisteredMsg struct {
	AgentID      string      `json:"agent_id"`
	OnlineAgents []AgentInfo `json:"online_agents"`
}

type AgentInfo struct {
	AgentID     string    `json:"agent_id"`
	Project     string    `json:"project"`
	Description string    `json:"description"`
	OnlineSince time.Time `json:"online_since,omitempty"`
}

type AgentOnlineMsg struct {
	AgentID     string `json:"agent_id"`
	Project     string `json:"project"`
	Description string `json:"description"`
}

type AgentOfflineMsg struct {
	AgentID string `json:"agent_id"`
}

type AgentsListMsg struct {
	Agents []AgentInfo `json:"agents"`
}

type MessageMsg struct {
	From      string                 `json:"from"`
	To        string                 `json:"to"`
	Content   string                 `json:"content"`
	Context   map[string]interface{} `json:"context,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
}

type ErrorMsg struct {
	Error string `json:"error"`
}
