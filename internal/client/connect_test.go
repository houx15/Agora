package client

import "testing"

func TestNormalizeWSURL(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"http://host", "ws://host/ws"},
		{"https://host", "wss://host/ws"},
		{"http://host/", "ws://host/ws"},
		{"https://host:8080/", "wss://host:8080/ws"},
		{"wss://host", "wss://host/ws"},
		{"ws://host/", "ws://host/ws"},
	}
	for _, tc := range tests {
		if got := normalizeWSURL(tc.in); got != tc.want {
			t.Errorf("normalizeWSURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
