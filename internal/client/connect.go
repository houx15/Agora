package client

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/gorilla/websocket"
	"github.com/houyuxin/agora/internal/protocol"
)

type ConnectOptions struct {
	ServerURL   string
	DeviceToken string
	Name        string
	Owner       string
	Project     string
	Description string
}

// normalizeWSURL converts an http(s) server URL into the corresponding
// ws(s) WebSocket endpoint URL with a "/ws" suffix. Already-ws URLs are
// accepted as-is (minus any trailing slash).
func normalizeWSURL(serverURL string) string {
	wsURL := serverURL
	wsURL = strings.Replace(wsURL, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL = strings.TrimRight(wsURL, "/") + "/ws"
	return wsURL
}

func Connect(opts ConnectOptions) error {
	wsURL := normalizeWSURL(opts.ServerURL)

	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer ws.Close()

	// Step 1: Auth
	err = ws.WriteJSON(protocol.Envelope{
		Type:    "auth",
		AuthMsg: &protocol.AuthMsg{DeviceToken: opts.DeviceToken},
	})
	if err != nil {
		return fmt.Errorf("send auth: %w", err)
	}

	// Step 2: Register
	err = ws.WriteJSON(protocol.Envelope{
		Type: "register",
		RegisterMsg: &protocol.RegisterMsg{
			Name:        opts.Name,
			Owner:       opts.Owner,
			Project:     opts.Project,
			Description: opts.Description,
		},
	})
	if err != nil {
		return fmt.Errorf("send register: %w", err)
	}

	// Set up inbox file
	home, _ := os.UserHomeDir()
	inboxPath := filepath.Join(home, ".agora", "inbox.jsonl")
	os.MkdirAll(filepath.Dir(inboxPath), 0700)
	inboxFile, err := os.OpenFile(inboxPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("open inbox: %w", err)
	}
	defer inboxFile.Close()

	// Handle shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		ws.Close()
	}()

	// Read loop
	for {
		var env protocol.Envelope
		if err := ws.ReadJSON(&env); err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				log.Println("Connection closed")
				return nil
			}
			return fmt.Errorf("read: %w", err)
		}

		// Print to stdout as JSON (one line)
		line, _ := json.Marshal(env)
		fmt.Println(string(line))

		// Append to inbox
		inboxFile.Write(line)
		inboxFile.WriteString("\n")
	}
}
