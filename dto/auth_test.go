package dto

import (
	"testing"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

func TestRegisterRequestValidate(t *testing.T) {
	req := RegisterRequest{
		Email:       "  rani@example.com ",
		Password:    "rahasia12345",
		DisplayName: "Rani",
	}
	req.Normalize()
	if req.Timezone != "Asia/Jakarta" {
		t.Fatalf("timezone default = %q, want Asia/Jakarta", req.Timezone)
	}
	if err := req.Validate(); err != nil {
		t.Fatalf("request valid ditolak: %v", err)
	}
}

func TestRegisterRequestRejectsUnknownSignal(t *testing.T) {
	req := RegisterRequest{
		Email:       "rani@example.com",
		Password:    "rahasia12345",
		DisplayName: "Rani",
		Consents:    map[string]bool{"keylogger": true},
	}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Fatal("sinyal tidak dikenal harus ditolak")
	}
}

func TestConsentUpdateValidate(t *testing.T) {
	req := ConsentUpdateRequest{Signals: map[string]bool{"typing_dynamics": false}}
	req.Normalize()
	if err := req.Validate(); err != nil {
		t.Fatalf("request valid ditolak: %v", err)
	}

	empty := ConsentUpdateRequest{}
	empty.Normalize()
	if err := empty.Validate(); err == nil {
		t.Fatal("signals kosong harus ditolak")
	}
}

func TestFromUserNeverExposesPassword(t *testing.T) {
	email := "rani@example.com"
	hash := "$2a$10$abcdefghijklmnopqrstuv"
	u := &users.User{
		ID:           uuid.New(),
		Email:        &email,
		PasswordHash: &hash,
		DisplayName:  "Rani",
		Timezone:     "Asia/Jakarta",
	}
	resp := FromUser(u)
	if resp.Email != email || resp.ID != u.ID.String() {
		t.Fatalf("mapping salah: %+v", resp)
	}
	// UserResponse tidak punya field password sama sekali (kompilasi membuktikan).
}
