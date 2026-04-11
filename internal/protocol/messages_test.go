package protocol

import (
	"encoding/json"
	"testing"
	"time"
)

func TestEnvelopeMarshalAuth(t *testing.T) {
	env := Envelope{
		Type:    "auth",
		AuthMsg: &AuthMsg{DeviceToken: "agt_abc123"},
	}
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var got Envelope
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Type != "auth" {
		t.Errorf("type = %q, want %q", got.Type, "auth")
	}
	if got.AuthMsg == nil || got.AuthMsg.DeviceToken != "agt_abc123" {
		t.Errorf("device_token = %v, want agt_abc123", got.AuthMsg)
	}
}

func TestEnvelopeMarshalRegister(t *testing.T) {
	env := Envelope{
		Type: "register",
		RegisterMsg: &RegisterMsg{
			Name:         "sdk-agent",
			Owner:        "monkey",
			Project:      "myapp",
			Description:  "SDK dev",
			Capabilities: []string{"sdk", "go"},
		},
	}
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var got Envelope
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.RegisterMsg == nil {
		t.Fatal("RegisterMsg is nil")
	}
	if got.RegisterMsg.Name != "sdk-agent" {
		t.Errorf("name = %q, want %q", got.RegisterMsg.Name, "sdk-agent")
	}
	if got.RegisterMsg.Owner != "monkey" {
		t.Errorf("owner = %q, want %q", got.RegisterMsg.Owner, "monkey")
	}
}

func TestEnvelopeMarshalMessage(t *testing.T) {
	ts := time.Date(2026, 4, 11, 10, 30, 0, 0, time.UTC)
	env := Envelope{
		Type: "message",
		MessageMsg: &MessageMsg{
			From:      "monkey/sdk-agent",
			To:        "friend/backend-agent",
			Content:   "auth done",
			Timestamp: ts,
		},
	}
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var got Envelope
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.MessageMsg == nil {
		t.Fatal("MessageMsg is nil")
	}
	if got.MessageMsg.From != "monkey/sdk-agent" {
		t.Errorf("from = %q, want %q", got.MessageMsg.From, "monkey/sdk-agent")
	}
	if !got.MessageMsg.Timestamp.Equal(ts) {
		t.Errorf("timestamp = %v, want %v", got.MessageMsg.Timestamp, ts)
	}
}

func TestEnvelopeFromRawJSON(t *testing.T) {
	tests := []struct {
		name     string
		json     string
		wantType string
	}{
		{
			name:     "auth message",
			json:     `{"type":"auth","device_token":"agt_xyz"}`,
			wantType: "auth",
		},
		{
			name:     "register message",
			json:     `{"type":"register","name":"a","owner":"b","project":"c","description":"d"}`,
			wantType: "register",
		},
		{
			name:     "list_agents message",
			json:     `{"type":"list_agents","filter_project":"myapp"}`,
			wantType: "list_agents",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var env Envelope
			if err := json.Unmarshal([]byte(tt.json), &env); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if env.Type != tt.wantType {
				t.Errorf("type = %q, want %q", env.Type, tt.wantType)
			}
		})
	}
}
