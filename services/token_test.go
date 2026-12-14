package services

import (
	"testing"
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

func TestIssueAndParseAccessToken(t *testing.T) {
	secret := "test-secret-yang-cukup-panjang-untuk-hs256"
	userID, sessionID := uuid.New(), uuid.New()

	raw, expiresAt, err := IssueAccessToken(secret, 15*time.Minute, userID, sessionID)
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}
	if raw == "" || !expiresAt.After(time.Now()) {
		t.Fatal("token/expiry tidak valid")
	}

	claims, err := ParseAccessToken(secret, raw)
	if err != nil {
		t.Fatalf("ParseAccessToken: %v", err)
	}
	if claims.UserID != userID {
		t.Errorf("UserID = %s, want %s", claims.UserID, userID)
	}
	if claims.SessionID != sessionID {
		t.Errorf("SessionID = %s, want %s", claims.SessionID, sessionID)
	}
	if claims.Issuer != tokenIssuer {
		t.Errorf("Issuer = %s, want %s", claims.Issuer, tokenIssuer)
	}
}

func TestParseAccessTokenExpired(t *testing.T) {
	secret := "test-secret-yang-cukup-panjang-untuk-hs256"
	raw, _, err := IssueAccessToken(secret, -time.Minute, uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}
	if _, err := ParseAccessToken(secret, raw); err != ErrTokenExpired {
		t.Fatalf("harus ErrTokenExpired, dapat %v", err)
	}
}

func TestParseAccessTokenInvalid(t *testing.T) {
	secret := "test-secret-yang-cukup-panjang-untuk-hs256"
	raw, _, err := IssueAccessToken(secret, time.Minute, uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}

	if _, err := ParseAccessToken("secret-lain-yang-juga-panjang-sekali", raw); err != ErrTokenInvalid {
		t.Fatalf("secret salah harus ErrTokenInvalid, dapat %v", err)
	}
	if _, err := ParseAccessToken(secret, raw+"x"); err != ErrTokenInvalid {
		t.Fatalf("token rusak harus ErrTokenInvalid, dapat %v", err)
	}
}

func TestRefreshTokenHashIsDeterministic(t *testing.T) {
	raw, hash, err := generateRefreshToken()
	if err != nil {
		t.Fatalf("generateRefreshToken: %v", err)
	}
	if raw == "" || hash == "" || raw == hash {
		t.Fatal("token/hash tidak boleh kosong atau identik")
	}
	if HashRefreshToken(raw) != hash {
		t.Fatal("hash tidak deterministik")
	}
	if hashRefreshTokenFixed := HashRefreshToken("abc"); hashRefreshTokenFixed != HashRefreshToken("abc") {
		t.Fatal("HashRefreshToken tidak stabil")
	}
}

func TestSessionRevokedOrExpired(t *testing.T) {
	now := time.Now().UTC()
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)

	if sessionRevokedOrExpired(sessionWith(nil, future)) {
		t.Error("sesi aktif tidak boleh dianggap berakhir")
	}
	if !sessionRevokedOrExpired(sessionWith(nil, past)) {
		t.Error("sesi kedaluwarsa harus ditolak")
	}
	if !sessionRevokedOrExpired(sessionWith(&now, future)) {
		t.Error("sesi yang dicabut harus ditolak")
	}
}

func sessionWith(revokedAt *time.Time, expiresAt time.Time) *users.AuthSession {
	return &users.AuthSession{RevokedAt: revokedAt, ExpiresAt: expiresAt}
}
