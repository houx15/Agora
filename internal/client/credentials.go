package client

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Credentials struct {
	ServerURL   string `json:"server_url"`
	DeviceToken string `json:"device_token"`
	DeviceName  string `json:"device_name"`
	PairedAt    string `json:"paired_at"`
}

var userHomeDir = os.UserHomeDir

func DefaultCredentialsPath() string {
	home, err := userHomeDir()
	if err != nil {
		return filepath.Join(".", ".agora", "credentials.json")
	}
	return filepath.Join(home, ".agora", "credentials.json")
}

func SaveCredentials(path string, creds *Credentials) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create dir: %w", err)
	}

	// json.MarshalIndent on a plain struct of strings cannot fail.
	data, _ := json.MarshalIndent(creds, "", "  ")

	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}

func LoadCredentials(path string) (*Credentials, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read credentials: %w", err)
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, fmt.Errorf("parse credentials: %w", err)
	}
	return &creds, nil
}
