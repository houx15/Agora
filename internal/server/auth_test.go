package server

import (
	"errors"
	"testing"
	"time"
)

func TestGenerateDeviceToken_PanicsOnRandError(t *testing.T) {
	orig := randRead
	randRead = func(b []byte) (int, error) { return 0, errors.New("no entropy") }
	defer func() { randRead = orig }()

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = generateDeviceToken()
}

func TestRandomAlphanumeric_PanicsOnRandError(t *testing.T) {
	orig := randRead
	randRead = func(b []byte) (int, error) { return 0, errors.New("no entropy") }
	defer func() { randRead = orig }()

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = randomAlphanumeric(8)
}

func TestCreateInvite(t *testing.T) {
	auth := NewAuth()
	code := auth.CreateInvite()

	if len(code) != 8 {
		t.Errorf("invite code length = %d, want 8", len(code))
	}

	// Code should be alphanumeric
	for _, c := range code {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			t.Errorf("invite code contains non-alphanumeric char: %c", c)
		}
	}
}

func TestCreateInviteUnique(t *testing.T) {
	auth := NewAuth()
	seen := make(map[string]bool)
	for i := 0; i < 100; i++ {
		code := auth.CreateInvite()
		if seen[code] {
			t.Fatalf("duplicate invite code: %s", code)
		}
		seen[code] = true
	}
}

func TestRedeemInviteSuccess(t *testing.T) {
	auth := NewAuth()
	code := auth.CreateInvite()

	token, err := auth.RedeemInvite(code, "my-device")
	if err != nil {
		t.Fatalf("redeem: %v", err)
	}
	if token == "" {
		t.Fatal("token is empty")
	}
	if len(token) < 10 {
		t.Errorf("token too short: %q", token)
	}
}

func TestRedeemInviteSingleUse(t *testing.T) {
	auth := NewAuth()
	code := auth.CreateInvite()

	_, err := auth.RedeemInvite(code, "device-1")
	if err != nil {
		t.Fatalf("first redeem: %v", err)
	}

	_, err = auth.RedeemInvite(code, "device-2")
	if err == nil {
		t.Fatal("expected error on second redeem, got nil")
	}
}

func TestRedeemInviteInvalidCode(t *testing.T) {
	auth := NewAuth()

	_, err := auth.RedeemInvite("BADCODE1", "device")
	if err == nil {
		t.Fatal("expected error for invalid code, got nil")
	}
}

func TestRedeemInviteExpired(t *testing.T) {
	auth := NewAuth()
	code := auth.CreateInviteWithExpiry(-1 * time.Hour) // already expired

	_, err := auth.RedeemInvite(code, "device")
	if err == nil {
		t.Fatal("expected error for expired code, got nil")
	}
}

func TestValidateDeviceToken(t *testing.T) {
	auth := NewAuth()
	code := auth.CreateInvite()
	token, _ := auth.RedeemInvite(code, "device")

	if !auth.ValidateToken(token) {
		t.Error("expected valid token to pass validation")
	}
	if auth.ValidateToken("agt_bogus") {
		t.Error("expected invalid token to fail validation")
	}
}

func TestRevokeDeviceToken(t *testing.T) {
	auth := NewAuth()
	code := auth.CreateInvite()
	token, _ := auth.RedeemInvite(code, "device")

	auth.RevokeToken(token)

	if auth.ValidateToken(token) {
		t.Error("expected revoked token to fail validation")
	}
}

func TestListDevices(t *testing.T) {
	auth := NewAuth()

	code1 := auth.CreateInvite()
	auth.RedeemInvite(code1, "laptop")
	code2 := auth.CreateInvite()
	auth.RedeemInvite(code2, "desktop")

	devices := auth.ListDevices()
	if len(devices) != 2 {
		t.Fatalf("devices count = %d, want 2", len(devices))
	}
}
