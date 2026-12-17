package services

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestIssueAndParseAccessToken(t *testing.T) {
	secret := "test-secret-yang-cukup-panjang-untuk-hs256"
	userID, sessionID := uuid.New(), uuid.New()

	raw, expiresAt, err := IssueAccessToken(secret, 24*time.Hour, userID, sessionID)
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
	if claims.ExpiresAt == nil || claims.ExpiresAt.Time.Sub(expiresAt) > time.Second ||
		expiresAt.Sub(claims.ExpiresAt.Time) > time.Second {
		t.Errorf("expiry JWT tidak sama dengan expiry sesi: %v vs %v", claims.ExpiresAt, expiresAt)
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
