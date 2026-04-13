package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// randRead is a package-level indirection over crypto/rand.Read so tests can
// inject a failing reader to exercise the panic branches.
var randRead = rand.Read

var (
	ErrInvalidInvite = errors.New("invalid or expired invite code")
	ErrInvalidToken  = errors.New("invalid device token")
)

const (
	inviteCodeLen  = 8
	deviceTokenLen = 32 // bytes, hex-encoded with agt_ prefix
	inviteTTL      = 1 * time.Hour
)

type Invite struct {
	Code      string
	ExpiresAt time.Time
}

type DeviceInfo struct {
	Token    string
	Name     string
	PairedAt time.Time
}

type Auth struct {
	mu      sync.RWMutex
	invites map[string]*Invite
	devices map[string]*DeviceInfo
}

func NewAuth() *Auth {
	return &Auth{
		invites: make(map[string]*Invite),
		devices: make(map[string]*DeviceInfo),
	}
}

func (a *Auth) CreateInvite() string {
	return a.CreateInviteWithExpiry(inviteTTL)
}

func (a *Auth) CreateInviteWithExpiry(ttl time.Duration) string {
	code := randomAlphanumeric(inviteCodeLen)

	a.mu.Lock()
	defer a.mu.Unlock()
	a.invites[code] = &Invite{
		Code:      code,
		ExpiresAt: time.Now().Add(ttl),
	}
	return code
}

func (a *Auth) RedeemInvite(code string, deviceName string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	inv, ok := a.invites[code]
	if !ok {
		return "", ErrInvalidInvite
	}
	if time.Now().After(inv.ExpiresAt) {
		delete(a.invites, code)
		return "", ErrInvalidInvite
	}

	// Single-use: delete immediately
	delete(a.invites, code)

	token := generateDeviceToken()
	a.devices[token] = &DeviceInfo{
		Token:    token,
		Name:     deviceName,
		PairedAt: time.Now(),
	}
	return token, nil
}

func (a *Auth) ValidateToken(token string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	_, ok := a.devices[token]
	return ok
}

func (a *Auth) RevokeToken(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.devices, token)
}

func (a *Auth) ListDevices() []DeviceInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()

	result := make([]DeviceInfo, 0, len(a.devices))
	for _, d := range a.devices {
		result = append(result, *d)
	}
	return result
}

func generateDeviceToken() string {
	b := make([]byte, deviceTokenLen)
	if _, err := randRead(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return "agt_" + hex.EncodeToString(b)
}

func randomAlphanumeric(n int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	if _, err := randRead(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	for i := range b {
		b[i] = charset[b[i]%byte(len(charset))]
	}
	return string(b)
}
