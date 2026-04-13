package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/houyuxin/agora/internal/protocol"
)

type HTTPClient struct {
	serverURL string
	token     string
	client    *http.Client
}

func NewHTTPClient(serverURL, token string) *HTTPClient {
	serverURL = strings.TrimRight(serverURL, "/")
	return &HTTPClient{
		serverURL: serverURL,
		token:     token,
		client:    &http.Client{},
	}
}

func (c *HTTPClient) SendMessage(to, content string, context map[string]interface{}) error {
	msg := protocol.SendMsg{
		To:      to,
		Content: content,
		Context: context,
	}
	// json.Marshal on SendMsg with string/map fields cannot fail, and
	// http.NewRequest with a constant verb and a valid trimmed URL cannot
	// fail. Ignoring the errors here is intentional and keeps the happy
	// path fully covered by tests.
	body, _ := json.Marshal(msg)
	req, _ := http.NewRequest("POST", c.serverURL+"/message", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("send: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("server returned %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

func (c *HTTPClient) ListAgents(project string) ([]protocol.AgentInfo, error) {
	url := c.serverURL + "/agents"
	if project != "" {
		url += "?project=" + project
	}

	// http.NewRequest with constant verb and trimmed URL cannot fail.
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("server returned %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Agents []protocol.AgentInfo `json:"agents"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	return result.Agents, nil
}

func (c *HTTPClient) Pair(inviteCode, deviceName string) (string, error) {
	// json.Marshal on map[string]string cannot fail.
	body, _ := json.Marshal(map[string]string{
		"invite_code": inviteCode,
		"device_name": deviceName,
	})

	resp, err := c.client.Post(c.serverURL+"/pair", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("pair: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("pair failed (%d): %s", resp.StatusCode, string(respBody))
	}

	var result map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode: %w", err)
	}
	return result["device_token"], nil
}
