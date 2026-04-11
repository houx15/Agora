package protocol

import "time"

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
