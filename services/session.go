package services

import (
	"strings"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// BuildSession membuat sesi database + pasangan token tanpa menyimpannya.
// Dipakai bersama oleh AuthService (register/login/refresh) dan DemoService.
func BuildSession(userID uuid.UUID, userAgent string, cfg *config.Config) (*users.AuthSession, *TokenPair, error) {
	rawRefresh, hash, err := generateRefreshToken()
	if err != nil {
		return nil, nil, utils.Internal(err)
	}

	now := time.Now().UTC()
	sessionID := uuid.New()
	refreshExpiresAt := now.Add(cfg.JWTRefreshTTL)

	accessToken, accessExpiresAt, err := IssueAccessToken(
		cfg.JWTAccessSecret, cfg.JWTAccessTTL, userID, sessionID)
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
		RefreshTokenHash: hash,
		UserAgent:        agent,
		ExpiresAt:        refreshExpiresAt,
		CreatedAt:        now,
	}

	return session, &TokenPair{
		AccessToken:      accessToken,
		RefreshToken:     rawRefresh,
		SessionID:        sessionID,
		AccessExpiresAt:  accessExpiresAt,
		RefreshExpiresAt: refreshExpiresAt,
	}, nil
}
