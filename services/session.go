package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// BuildSession membuat sesi database + JWT tanpa menyimpannya.
// Masa berlaku JWT sama dengan masa berlaku sesi (tanpa refresh token).
// sessionTTL opsional: bila kosong memakai cfg.JWTSessionTTL; demo memakai
// batas kedaluwarsa akun demo agar sesi tidak melewati umur akun.
func BuildSession(userID uuid.UUID, userAgent string, cfg *config.Config, sessionTTL ...time.Duration) (*users.AuthSession, *TokenPair, error) {
	ttl := cfg.JWTSessionTTL
	if len(sessionTTL) > 0 && sessionTTL[0] > 0 {
		ttl = sessionTTL[0]
	}

	// Kolom refresh_token_hash tetap NOT NULL di skema; diisi penanda acak
	// internal yang tidak pernah dikirim ke klien dan tidak dipakai untuk login.
	placeholder, err := randomTokenHash()
	if err != nil {
		return nil, nil, utils.Internal(err)
	}

	now := time.Now().UTC()
	sessionID := uuid.New()
	expiresAt := now.Add(ttl)

	token, _, err := IssueAccessToken(cfg.JWTAccessSecret, ttl, userID, sessionID)
	if err != nil {
		return nil, nil, utils.Internal(err)
	}

	var agent *string
	if ua := strings.TrimSpace(userAgent); ua != "" {
		if len(ua) > 255 {
			ua = ua[:255]
		}
		agent = &ua
	}

	session := &users.AuthSession{
		ID:               sessionID,
		UserID:           userID,
		RefreshTokenHash: placeholder,
		UserAgent:        agent,
		ExpiresAt:        expiresAt,
		CreatedAt:        now,
	}

	return session, &TokenPair{
		AccessToken:     token,
		SessionID:       sessionID,
		AccessExpiresAt: expiresAt,
	}, nil
}

// randomTokenHash menghasilkan hash acak untuk kolom placeholder sesi.
func randomTokenHash() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(base64.RawURLEncoding.EncodeToString(buf)))
	return hex.EncodeToString(sum[:]), nil
}
