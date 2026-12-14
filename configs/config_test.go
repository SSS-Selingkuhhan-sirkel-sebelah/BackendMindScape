package config

import (
	"strings"
	"testing"
	"time"
)

func TestNormalizeAddr(t *testing.T) {
	cases := map[string]string{
		"":       ":3000",
		"8080":   ":8080",
		":8080":  ":8080",
		" 9000 ": ":9000",
	}
	for in, want := range cases {
		if got := normalizeAddr(in); got != want {
			t.Errorf("normalizeAddr(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGetEnvHelpers(t *testing.T) {
	t.Setenv("X_INT", "42")
	if got := getEnvInt("X_INT", 1); got != 42 {
		t.Errorf("getEnvInt = %d, want 42", got)
	}
	t.Setenv("X_INT", "bukan-angka")
	if got := getEnvInt("X_INT", 7); got != 7 {
		t.Errorf("getEnvInt invalid harus fallback 7, dapat %d", got)
	}

	t.Setenv("X_BOOL", "true")
	if !getEnvBool("X_BOOL", false) {
		t.Error("getEnvBool harus true")
	}

	t.Setenv("X_DUR", "8s")
	if got := getEnvDuration("X_DUR", time.Second); got != 8*time.Second {
		t.Errorf("getEnvDuration = %s, want 8s", got)
	}

	t.Setenv("X_LIST", " http://a.test , http://b.test ,, ")
	got := getEnvList("X_LIST", nil)
	if len(got) != 2 || got[0] != "http://a.test" || got[1] != "http://b.test" {
		t.Errorf("getEnvList = %#v", got)
	}
}

func TestValidateRequiresSecretsAndDB(t *testing.T) {
	cfg := &Config{}
	if err := cfg.Validate(); err == nil {
		t.Fatal("konfigurasi kosong harus ditolak")
	}

	cfg = &Config{
		DatabaseURL:     "postgres://user:pass@localhost:5432/db?sslmode=disable",
		JWTAccessSecret: strings.Repeat("x", 32),
		CookieSameSite:  "lax",
		BcryptCost:      12,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("konfigurasi valid ditolak: %v", err)
	}
	if cfg.DSN() != cfg.DatabaseURL {
		t.Error("DSN harus memakai DATABASE_URL bila diisi")
	}
}

func TestValidateRejectsShortJWTSecret(t *testing.T) {
	cfg := &Config{
		DatabaseURL:     "postgres://x",
		JWTAccessSecret: "pendek",
		CookieSameSite:  "lax",
		BcryptCost:      12,
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("JWT_SECRET < 32 karakter harus ditolak")
	}
}
