package dto

import (
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/utils"
)

// Signals adalah daftar sinyal consent yang didukung, sesuai CHECK constraint
// di tabel consents.
var Signals = []users.ConsentSignal{
	users.ConsentSignalTypingDynamics,
	users.ConsentSignalTabActivity,
	users.ConsentSignalIdleActivity,
	users.ConsentSignalScrollActivity,
	users.ConsentSignalCheckinData,
	users.ConsentSignalCoachLLM,
	users.ConsentSignalFocusNotes,
}

// IsValidSignal memeriksa apakah string termasuk sinyal yang dikenal.
func IsValidSignal(s string) bool {
	for _, sig := range Signals {
		if string(sig) == s {
			return true
		}
	}
	return false
}

// RegisterRequest adalah payload POST /v1/auth/register.
type RegisterRequest struct {
	Email       string          `json:"email"`
	Password    string          `json:"password"`
	DisplayName string          `json:"display_name"`
	Timezone    string          `json:"timezone"`
	Consents    map[string]bool `json:"consents,omitempty"`
}

// Normalize merapikan input sebelum divalidasi/disimpan.
func (r *RegisterRequest) Normalize() {
	r.Email = strings.TrimSpace(r.Email)
	r.DisplayName = strings.TrimSpace(r.DisplayName)
	r.Timezone = strings.TrimSpace(r.Timezone)
	if r.Timezone == "" {
		r.Timezone = "Asia/Jakarta"
	}
}

// Validate memvalidasi seluruh field register.
func (r *RegisterRequest) Validate() error {
	v := utils.NewValidator()
	v.Email("email", r.Email)
	if err := utils.ValidatePassword(r.Password); err != nil {
		v.Add("password", err.Error())
	}
	v.LenRange("display_name", r.DisplayName, 1, 100)
	v.Timezone("timezone", r.Timezone)
	for signal := range r.Consents {
		if !IsValidSignal(signal) {
			v.Add("consents", "sinyal tidak dikenali: "+signal)
			break
		}
	}
	return v.Err()
}

// ToConsentMap mengubah payload consent menjadi tipe domain.
func (r *RegisterRequest) ToConsentMap() map[users.ConsentSignal]bool {
	if len(r.Consents) == 0 {
		return nil
	}
	out := make(map[users.ConsentSignal]bool, len(r.Consents))
	for k, v := range r.Consents {
		if IsValidSignal(k) {
			out[users.ConsentSignal(k)] = v
		}
	}
	return out
}

// LoginRequest adalah payload POST /v1/auth/login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (r *LoginRequest) Normalize() { r.Email = strings.TrimSpace(r.Email) }

func (r *LoginRequest) Validate() error {
	v := utils.NewValidator()
	v.Email("email", r.Email)
	if r.Password == "" {
		v.Add("password", "wajib diisi")
	}
	return v.Err()
}

// ConsentUpdateRequest adalah payload PUT /v1/consents.
type ConsentUpdateRequest struct {
	Signals       map[string]bool `json:"signals"`
	PolicyVersion string          `json:"policy_version,omitempty"`
}

func (r *ConsentUpdateRequest) Normalize() {
	r.PolicyVersion = strings.TrimSpace(r.PolicyVersion)
	if r.PolicyVersion == "" {
		r.PolicyVersion = "v1"
	}
}

func (r *ConsentUpdateRequest) Validate() error {
	v := utils.NewValidator()
	if len(r.Signals) == 0 {
		v.Add("signals", "minimal satu sinyal harus dikirim")
	}
	for signal := range r.Signals {
		if !IsValidSignal(signal) {
			v.Add("signals", "sinyal tidak dikenali: "+signal)
			break
		}
	}
	v.LenRange("policy_version", r.PolicyVersion, 1, 20)
	return v.Err()
}

// ToConsentMap mengubah payload menjadi tipe domain.
func (r *ConsentUpdateRequest) ToConsentMap() map[users.ConsentSignal]bool {
	out := make(map[users.ConsentSignal]bool, len(r.Signals))
	for k, v := range r.Signals {
		out[users.ConsentSignal(k)] = v
	}
	return out
}

// UserResponse adalah representasi user yang aman dikirim ke frontend.
// Password hash tidak pernah disertakan.
type UserResponse struct {
	ID          string     `json:"id"`
	Email       string     `json:"email,omitempty"`
	DisplayName string     `json:"display_name"`
	Timezone    string     `json:"timezone"`
	IsDemo      bool       `json:"is_demo"`
	OnboardedAt *time.Time `json:"onboarded_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// FromUser memetakan model User ke DTO.
func FromUser(u *users.User) UserResponse {
	resp := UserResponse{
		ID:          u.ID.String(),
		DisplayName: u.DisplayName,
		Timezone:    u.Timezone,
		IsDemo:      u.IsDemo,
		CreatedAt:   u.CreatedAt.UTC(),
	}
	if u.Email != nil {
		resp.Email = *u.Email
	}
	if u.OnboardedAt != nil {
		t := u.OnboardedAt.UTC()
		resp.OnboardedAt = &t
	}
	return resp
}

// AuthResponse dikembalikan setelah register/login/refresh.
// Token tidak ikut di body karena disimpan di cookie httpOnly.
type AuthResponse struct {
	User             UserResponse `json:"user"`
	AccessExpiresAt  time.Time    `json:"access_expires_at"`
	RefreshExpiresAt time.Time    `json:"refresh_expires_at"`
}

// ConsentResponse adalah representasi satu baris consent.
type ConsentResponse struct {
	Signal        string     `json:"signal"`
	Granted       bool       `json:"granted"`
	PolicyVersion string     `json:"policy_version"`
	GrantedAt     *time.Time `json:"granted_at,omitempty"`
	RevokedAt     *time.Time `json:"revoked_at,omitempty"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// FromConsent memetakan model Consent ke DTO.
func FromConsent(c *users.Consent) ConsentResponse {
	resp := ConsentResponse{
		Signal:        string(c.Signal),
		Granted:       c.Granted,
		PolicyVersion: c.PolicyVersion,
		UpdatedAt:     c.UpdatedAt.UTC(),
	}
	if c.GrantedAt != nil {
		t := c.GrantedAt.UTC()
		resp.GrantedAt = &t
	}
	if c.RevokedAt != nil {
		t := c.RevokedAt.UTC()
		resp.RevokedAt = &t
	}
	return resp
}
