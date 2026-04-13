package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"

	"github.com/gorilla/websocket"
	"github.com/houyuxin/agora/internal/protocol"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type Server struct {
	hub  *Hub
	auth *Auth
	mux  *http.ServeMux
}

func NewServer(hub *Hub, auth *Auth) *Server {
	s := &Server{hub: hub, auth: auth}
	s.mux = http.NewServeMux()
	s.mux.HandleFunc("/ws", s.handleWebSocket)
	s.mux.HandleFunc("/pair", s.handlePair)
	s.mux.HandleFunc("/agents", s.handleListAgents)
	s.mux.HandleFunc("/message", s.handleSendMessage)
	s.mux.HandleFunc("/messages/", s.handleGetMessages)

	// Admin endpoints (for agora-server CLI subcommands)
	s.mux.HandleFunc("/admin/invite", s.handleAdminInvite)
	s.mux.HandleFunc("/admin/devices", s.handleAdminDevices)

	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) ListenAndServe(addr string) error {
	log.Printf("Agora server running on %s", addr)
	return http.ListenAndServe(addr, s.mux)
}

// --- WebSocket ---

type wsConn struct {
	mu   sync.Mutex
	conn *websocket.Conn
}

func (w *wsConn) Send(env protocol.Envelope) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.conn.WriteJSON(env)
}

func (w *wsConn) Close() error {
	return w.conn.Close()
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("websocket upgrade: %v", err)
		return
	}
	defer ws.Close()

	// Step 1: Expect auth message
	var authEnv protocol.Envelope
	if err := ws.ReadJSON(&authEnv); err != nil {
		log.Printf("read auth: %v", err)
		return
	}
	if authEnv.Type != "auth" || authEnv.AuthMsg == nil {
		ws.WriteJSON(protocol.Envelope{
			Type:     "error",
			ErrorMsg: &protocol.ErrorMsg{Error: "first message must be auth"},
		})
		return
	}
	if !s.auth.ValidateToken(authEnv.AuthMsg.DeviceToken) {
		ws.WriteJSON(protocol.Envelope{
			Type:     "error",
			ErrorMsg: &protocol.ErrorMsg{Error: "invalid device token"},
		})
		return
	}
	deviceToken := authEnv.AuthMsg.DeviceToken

	// Step 2: Expect register message
	var regEnv protocol.Envelope
	if err := ws.ReadJSON(&regEnv); err != nil {
		log.Printf("read register: %v", err)
		return
	}
	if regEnv.Type != "register" || regEnv.RegisterMsg == nil {
		ws.WriteJSON(protocol.Envelope{
			Type:     "error",
			ErrorMsg: &protocol.ErrorMsg{Error: "second message must be register"},
		})
		return
	}

	conn := &wsConn{conn: ws}
	agentID := fmt.Sprintf("%s/%s", regEnv.RegisterMsg.Owner, regEnv.RegisterMsg.Name)

	s.hub.RegisterAgent(conn, deviceToken, *regEnv.RegisterMsg)
	defer s.hub.UnregisterConn(agentID, conn)

	// Message loop
	for {
		var env protocol.Envelope
		if err := ws.ReadJSON(&env); err != nil {
			log.Printf("agent %s disconnected: %v", agentID, err)
			return
		}

		switch env.Type {
		case "message":
			if env.SendMsg != nil {
				env.SendMsg.From = agentID // Server sets the from field
				s.hub.RouteMessage(*env.SendMsg)
			}
		case "list_agents":
			filter := ""
			if env.ListAgentsMsg != nil {
				filter = env.ListAgentsMsg.FilterProject
			}
			agents := s.hub.ListAgents(filter)
			conn.Send(protocol.Envelope{
				Type:          "agents_list",
				AgentsListMsg: &protocol.AgentsListMsg{Agents: agents},
			})
		}
	}
}

// --- HTTP Endpoints ---

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		InviteCode string `json:"invite_code"`
		DeviceName string `json:"device_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	token, err := s.auth.RedeemInvite(req.InviteCode, req.DeviceName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{
		"device_token": token,
	})
}

func (s *Server) authenticateHTTP(r *http.Request) bool {
	_, ok := s.bearerToken(r)
	return ok
}

// bearerToken extracts and validates a bearer token from the Authorization
// header. Returns the token and true on success.
func (s *Server) bearerToken(r *http.Request) (string, bool) {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		return "", false
	}
	token := strings.TrimPrefix(auth, "Bearer ")
	if !s.auth.ValidateToken(token) {
		return "", false
	}
	return token, true
}

func (s *Server) handleListAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.authenticateHTTP(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	project := r.URL.Query().Get("project")
	agents := s.hub.ListAgents(project)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"agents": agents,
	})
}

func (s *Server) handleSendMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token, ok := s.bearerToken(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var msg protocol.SendMsg
	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	// Validate that `from` is an agent currently registered by this device.
	// This prevents a client holding a valid device token from spoofing
	// messages as other agents.
	//
	// If `from` is empty, auto-infer it when the device has exactly one
	// registered agent. This is the common CLI case: `agora send` doesn't
	// take a --from flag; the caller is implicitly the single agent the
	// local connect loop registered.
	owned := s.hub.AgentsForDevice(token)
	if msg.From == "" {
		switch len(owned) {
		case 0:
			http.Error(w, "no agent registered for this device; run `agora connect` first", http.StatusBadRequest)
			return
		case 1:
			for id := range owned {
				msg.From = id
			}
		default:
			http.Error(w, "multiple agents registered for this device; specify `from`", http.StatusBadRequest)
			return
		}
	} else if !owned[msg.From] {
		http.Error(w, "from not owned by device", http.StatusForbidden)
		return
	}

	s.hub.RouteMessage(msg)
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "sent"})
}

func (s *Server) handleGetMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.authenticateHTTP(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// Extract agent_id from /messages/{owner}/{name}
	path := strings.TrimPrefix(r.URL.Path, "/messages/")
	if path == "" {
		http.Error(w, "agent_id required", http.StatusBadRequest)
		return
	}

	msgs := s.hub.Offline.Retrieve(path)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"messages": msgs,
	})
}

// --- Admin Endpoints ---

func (s *Server) handleAdminInvite(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	code := s.auth.CreateInvite()
	json.NewEncoder(w).Encode(map[string]string{"invite_code": code})
}

func (s *Server) handleAdminDevices(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		devices := s.auth.ListDevices()
		json.NewEncoder(w).Encode(map[string]interface{}{"devices": devices})
	case http.MethodDelete:
		var req struct {
			Token string `json:"token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		s.auth.RevokeToken(req.Token)
		json.NewEncoder(w).Encode(map[string]string{"status": "revoked"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
