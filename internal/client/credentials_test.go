package client

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndLoadCredentials(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "credentials.json")

	creds := &Credentials{
		ServerURL:   "https://agora.example.com",
		DeviceToken: "agt_abc123",
		DeviceName:  "test-device",
		PairedAt:    "2026-04-11T10:00:00Z",
	}

	if err := SaveCredentials(path, creds); err != nil {
		t.Fatalf("save: %v", err)
	}

	loaded, err := LoadCredentials(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if loaded.ServerURL != creds.ServerURL {
		t.Errorf("server_url = %q, want %q", loaded.ServerURL, creds.ServerURL)
	}
	if loaded.DeviceToken != creds.DeviceToken {
		t.Errorf("device_token = %q, want %q", loaded.DeviceToken, creds.DeviceToken)
	}
	if loaded.DeviceName != creds.DeviceName {
		t.Errorf("device_name = %q, want %q", loaded.DeviceName, creds.DeviceName)
	}
}

func TestLoadCredentialsMissing(t *testing.T) {
	_, err := LoadCredentials("/nonexistent/path/credentials.json")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadCredentialsCorrupt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "credentials.json")
	os.WriteFile(path, []byte("not json{{{"), 0644)

	_, err := LoadCredentials(path)
	if err == nil {
		t.Fatal("expected error for corrupt JSON")
	}
}

func TestDefaultCredentialsPath(t *testing.T) {
	path := DefaultCredentialsPath()
	if path == "" {
		t.Fatal("empty path")
	}
	if filepath.Base(path) != "credentials.json" {
		t.Errorf("filename = %q, want credentials.json", filepath.Base(path))
	}
}
