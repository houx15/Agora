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

func TestEnvelopeMarshal_DispatchesByPopulatedPointer(t *testing.T) {
	tests := []struct {
		name    string
		env     Envelope
		wantKVs map[string]interface{}
		absent  []string
	}{
		{
			name:    "auth",
			env:     Envelope{Type: "auth", AuthMsg: &AuthMsg{DeviceToken: "agt_1"}},
			wantKVs: map[string]interface{}{"type": "auth", "device_token": "agt_1"},
		},
		{
			name: "register",
			env: Envelope{Type: "register", RegisterMsg: &RegisterMsg{
				Owner: "o", Name: "n", Project: "p", Description: "d",
			}},
			wantKVs: map[string]interface{}{"type": "register", "owner": "o", "name": "n", "project": "p", "description": "d"},
		},
		{
			name:    "list_agents",
			env:     Envelope{Type: "list_agents", ListAgentsMsg: &ListAgentsMsg{FilterProject: "x"}},
			wantKVs: map[string]interface{}{"type": "list_agents", "filter_project": "x"},
		},
		{
			name: "registered",
			env: Envelope{Type: "registered", RegisteredMsg: &RegisteredMsg{
				AgentID:      "a/b",
				OnlineAgents: []AgentInfo{{AgentID: "c/d", Project: "p", Description: "d"}},
			}},
			wantKVs: map[string]interface{}{"type": "registered", "agent_id": "a/b"},
		},
		{
			name: "agent_online",
			env: Envelope{Type: "agent_online", AgentOnlineMsg: &AgentOnlineMsg{
				AgentID: "a/b", Project: "p", Description: "d",
			}},
			wantKVs: map[string]interface{}{"type": "agent_online", "agent_id": "a/b", "project": "p", "description": "d"},
		},
		{
			name:    "agent_offline",
			env:     Envelope{Type: "agent_offline", AgentOfflineMsg: &AgentOfflineMsg{AgentID: "a/b"}},
			wantKVs: map[string]interface{}{"type": "agent_offline", "agent_id": "a/b"},
		},
		{
			name: "agents_list",
			env: Envelope{Type: "agents_list", AgentsListMsg: &AgentsListMsg{
				Agents: []AgentInfo{{AgentID: "a/b", Project: "p", Description: "d"}},
			}},
			wantKVs: map[string]interface{}{"type": "agents_list"},
		},
		{
			name:    "error",
			env:     Envelope{Type: "error", ErrorMsg: &ErrorMsg{Error: "boom"}},
			wantKVs: map[string]interface{}{"type": "error", "error": "boom"},
		},
		{
			name:    "send-only",
			env:     Envelope{Type: "message", SendMsg: &SendMsg{To: "a/b", Content: "hi"}},
			wantKVs: map[string]interface{}{"type": "message", "to": "a/b", "content": "hi"},
			absent:  []string{"timestamp"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(tt.env)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var m map[string]interface{}
			if err := json.Unmarshal(data, &m); err != nil {
				t.Fatalf("unmarshal to map: %v", err)
			}
			for k, want := range tt.wantKVs {
				got, ok := m[k]
				if !ok {
					t.Errorf("missing key %q; got map=%v", k, m)
					continue
				}
				if got != want {
					t.Errorf("key %q = %v, want %v", k, got, want)
				}
			}
			// Verify compound keys present.
			if tt.name == "registered" {
				if _, ok := m["online_agents"]; !ok {
					t.Errorf("missing online_agents; got %v", m)
				}
				if arr, ok := m["online_agents"].([]interface{}); !ok || len(arr) != 1 {
					t.Errorf("online_agents not array of len 1: %v", m["online_agents"])
				}
			}
			if tt.name == "agents_list" {
				if _, ok := m["agents"]; !ok {
					t.Errorf("missing agents key; got %v", m)
				}
			}
			for _, k := range tt.absent {
				if _, ok := m[k]; ok {
					t.Errorf("expected key %q absent, found in %v", k, m)
				}
			}
		})
	}
}

func TestEnvelopeMarshal_EmptySubEmitsOnlyType(t *testing.T) {
	// ListAgentsMsg has only omitempty fields, so an empty one marshals to
	// "{}". Envelope marshal should short-circuit and return just {"type":...}.
	env := Envelope{Type: "list_agents", ListAgentsMsg: &ListAgentsMsg{}}
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(m) != 1 || m["type"] != "list_agents" {
		t.Errorf("want only type=list_agents, got %v", m)
	}
}

func TestEnvelopeMarshal_EmptyEnvelopeEmitsOnlyType(t *testing.T) {
	env := Envelope{Type: "heartbeat"}
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(m) != 1 {
		t.Errorf("expected 1 key, got %d: %v", len(m), m)
	}
	if m["type"] != "heartbeat" {
		t.Errorf("type = %v, want heartbeat", m["type"])
	}
}

func TestEnvelopeUnmarshal_PopulatesCorrectPointer(t *testing.T) {
	tests := []struct {
		name   string
		json   string
		verify func(t *testing.T, e Envelope)
	}{
		{
			name: "auth",
			json: `{"type":"auth","device_token":"agt_x"}`,
			verify: func(t *testing.T, e Envelope) {
				if e.AuthMsg == nil || e.AuthMsg.DeviceToken != "agt_x" {
					t.Errorf("AuthMsg = %+v", e.AuthMsg)
				}
			},
		},
		{
			name: "register",
			json: `{"type":"register","name":"n","owner":"o","project":"p","description":"d"}`,
			verify: func(t *testing.T, e Envelope) {
				if e.RegisterMsg == nil || e.RegisterMsg.Name != "n" || e.RegisterMsg.Owner != "o" {
					t.Errorf("RegisterMsg = %+v", e.RegisterMsg)
				}
			},
		},
		{
			name: "list_agents",
			json: `{"type":"list_agents","filter_project":"x"}`,
			verify: func(t *testing.T, e Envelope) {
				if e.ListAgentsMsg == nil || e.ListAgentsMsg.FilterProject != "x" {
					t.Errorf("ListAgentsMsg = %+v", e.ListAgentsMsg)
				}
			},
		},
		{
			name: "registered",
			json: `{"type":"registered","agent_id":"a/b","online_agents":[{"agent_id":"c/d","project":"p","description":"d"}]}`,
			verify: func(t *testing.T, e Envelope) {
				if e.RegisteredMsg == nil || e.RegisteredMsg.AgentID != "a/b" || len(e.RegisteredMsg.OnlineAgents) != 1 {
					t.Errorf("RegisteredMsg = %+v", e.RegisteredMsg)
				}
			},
		},
		{
			name: "agent_online",
			json: `{"type":"agent_online","agent_id":"a/b","project":"p","description":"d"}`,
			verify: func(t *testing.T, e Envelope) {
				if e.AgentOnlineMsg == nil || e.AgentOnlineMsg.AgentID != "a/b" {
					t.Errorf("AgentOnlineMsg = %+v", e.AgentOnlineMsg)
				}
			},
		},
		{
			name: "agent_offline",
			json: `{"type":"agent_offline","agent_id":"a/b"}`,
			verify: func(t *testing.T, e Envelope) {
				if e.AgentOfflineMsg == nil || e.AgentOfflineMsg.AgentID != "a/b" {
					t.Errorf("AgentOfflineMsg = %+v", e.AgentOfflineMsg)
				}
			},
		},
		{
			name: "agents_list",
			json: `{"type":"agents_list","agents":[{"agent_id":"a/b","project":"p","description":"d"}]}`,
			verify: func(t *testing.T, e Envelope) {
				if e.AgentsListMsg == nil || len(e.AgentsListMsg.Agents) != 1 {
					t.Errorf("AgentsListMsg = %+v", e.AgentsListMsg)
				}
			},
		},
		{
			name: "error",
			json: `{"type":"error","error":"boom"}`,
			verify: func(t *testing.T, e Envelope) {
				if e.ErrorMsg == nil || e.ErrorMsg.Error != "boom" {
					t.Errorf("ErrorMsg = %+v", e.ErrorMsg)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var env Envelope
			if err := json.Unmarshal([]byte(tt.json), &env); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			tt.verify(t, env)
		})
	}
}

func TestEnvelopeUnmarshal_UnknownTypeIsNotError(t *testing.T) {
	var env Envelope
	if err := json.Unmarshal([]byte(`{"type":"future_thing","x":1}`), &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if env.Type != "future_thing" {
		t.Errorf("type = %q", env.Type)
	}
	if env.AuthMsg != nil || env.RegisterMsg != nil || env.SendMsg != nil ||
		env.ListAgentsMsg != nil || env.RegisteredMsg != nil || env.AgentOnlineMsg != nil ||
		env.AgentOfflineMsg != nil || env.AgentsListMsg != nil || env.MessageMsg != nil ||
		env.ErrorMsg != nil {
		t.Errorf("expected all sub-pointers nil, got %+v", env)
	}
}

func TestEnvelopeUnmarshal_InvalidJSONReturnsError(t *testing.T) {
	var env Envelope
	if err := json.Unmarshal([]byte(`{bad`), &env); err == nil {
		t.Errorf("expected error for invalid JSON")
	}
}

func TestEnvelopeUnmarshal_FirstPassTypeMismatchReturnsError(t *testing.T) {
	// Call UnmarshalJSON directly with a JSON value that is syntactically
	// valid but cannot be decoded into the {Type string} first-pass struct
	// (e.g. an array). The top-level json.Unmarshal would reject this before
	// delegating, so to exercise the first-pass error branch we invoke the
	// custom UnmarshalJSON method directly.
	var env Envelope
	if err := env.UnmarshalJSON([]byte(`[1,2,3]`)); err == nil {
		t.Errorf("expected error from first-pass unmarshal")
	}
}

func TestEnvelopeUnmarshal_MessageTypePopulatesBothSendAndMessage(t *testing.T) {
	raw := []byte(`{"type":"message","from":"a/x","to":"b/y","content":"hi"}`)
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if env.SendMsg == nil {
		t.Fatal("SendMsg nil")
	}
	if env.MessageMsg == nil {
		t.Fatal("MessageMsg nil")
	}
	if env.SendMsg.To != "b/y" || env.SendMsg.Content != "hi" {
		t.Errorf("SendMsg = %+v", env.SendMsg)
	}
	if env.MessageMsg.To != "b/y" {
		t.Errorf("MessageMsg.To = %q", env.MessageMsg.To)
	}
	if !env.MessageMsg.Timestamp.IsZero() {
		t.Errorf("expected zero timestamp, got %v", env.MessageMsg.Timestamp)
	}
}

func TestEnvelopeRoundtrip_ServerDeliveryPreservesTimestamp(t *testing.T) {
	rawIn := []byte(`{"type":"message","to":"b/y","content":"hi"}`)
	var env Envelope
	if err := json.Unmarshal(rawIn, &env); err != nil {
		t.Fatalf("unmarshal in: %v", err)
	}
	if env.MessageMsg == nil || env.SendMsg == nil {
		t.Fatalf("expected both populated, got %+v", env)
	}

	want := time.Date(2026, 4, 11, 10, 0, 0, 0, time.UTC)
	env.MessageMsg.From = "a/x"
	env.MessageMsg.To = "b/y"
	env.MessageMsg.Content = "hi"
	env.MessageMsg.Timestamp = want

	rawOut, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal out: %v", err)
	}

	var got Envelope
	if err := json.Unmarshal(rawOut, &got); err != nil {
		t.Fatalf("unmarshal out: %v", err)
	}
	if got.MessageMsg == nil {
		t.Fatal("got.MessageMsg nil")
	}
	if !got.MessageMsg.Timestamp.Equal(want) {
		t.Errorf("timestamp = %v, want %v", got.MessageMsg.Timestamp, want)
	}

	var m map[string]interface{}
	if err := json.Unmarshal(rawOut, &m); err != nil {
		t.Fatalf("unmarshal map: %v", err)
	}
	ts, ok := m["timestamp"]
	if !ok {
		t.Fatalf("missing timestamp key in %v", m)
	}
	if ts == "0001-01-01T00:00:00Z" {
		t.Errorf("timestamp is zero value: %v", ts)
	}
}

func TestEnvelopeMarshal_SendOnlyEnvelopeEmitsNoTimestamp(t *testing.T) {
	env := Envelope{Type: "message", SendMsg: &SendMsg{To: "x", Content: "y"}}
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if m["to"] != "x" || m["content"] != "y" {
		t.Errorf("map = %v", m)
	}
	if _, ok := m["timestamp"]; ok {
		t.Errorf("unexpected timestamp key: %v", m)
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
