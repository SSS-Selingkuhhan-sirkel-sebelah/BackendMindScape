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
		JWTSessionTTL:   30 * 24 * time.Hour,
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
		JWTSessionTTL:   30 * 24 * time.Hour,
		CookieSameSite:  "lax",
		BcryptCost:      12,
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("JWT_SECRET < 32 karakter harus ditolak")
	}
}

func validBaseConfig() *Config {
	return &Config{
		AppEnv:          "production",
		DatabaseURL:     "postgres://x",
		JWTAccessSecret: strings.Repeat("x", 32),
		JWTSessionTTL:   30 * 24 * time.Hour,
		CookieSameSite:  "lax",
		CookieSecure:    true,
		BcryptCost:      12,
	}
}

func TestValidateCookieSecurity(t *testing.T) {
	cases := []struct {
		name       string
		sameSite   string
		secure     bool
		appEnv     string
		wantErr    bool
		errContain string
	}{
		{name: "production secure lax", sameSite: "lax", secure: true, appEnv: "production"},
		{name: "production none secure", sameSite: "none", secure: true, appEnv: "production"},
		{name: "development lax insecure", sameSite: "lax", secure: false, appEnv: "development"},
		{name: "none tanpa secure", sameSite: "none", secure: false, appEnv: "development", wantErr: true, errContain: "COOKIE_SECURE"},
		{name: "production tanpa secure", sameSite: "lax", secure: false, appEnv: "production", wantErr: true, errContain: "APP_ENV=production"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validBaseConfig()
			cfg.AppEnv = tc.appEnv
			cfg.CookieSameSite = tc.sameSite
			cfg.CookieSecure = tc.secure
			err := cfg.Validate()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("harus gagal, dapat nil")
				}
				if !strings.Contains(err.Error(), tc.errContain) {
					t.Fatalf("error = %v, ingin mengandung %q", err, tc.errContain)
				}
				return
			}
			if err != nil {
				t.Fatalf("tidak boleh gagal: %v", err)
			}
		})
	}
}

func TestValidateCORSOrigins(t *testing.T) {
	cases := []struct {
		name    string
		origins []string
		wantErr bool
	}{
		{name: "kosong", origins: nil},
		{name: "eksplisit", origins: []string{"https://app.example.com", "http://localhost:5173"}},
		{name: "trailing slash", origins: []string{"https://app.example.com/"}},
		{name: "wildcard", origins: []string{"*"}, wantErr: true},
		{name: "wildcard subdomain", origins: []string{"https://*.example.com"}, wantErr: true},
		{name: "tanpa scheme", origins: []string{"app.example.com"}, wantErr: true},
		{name: "dengan path", origins: []string{"https://app.example.com/login"}, wantErr: true},
		{name: "bukan http", origins: []string{"ftp://app.example.com"}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validBaseConfig()
			cfg.CORSOrigins = tc.origins
			err := cfg.Validate()
			if tc.wantErr && err == nil {
				t.Fatal("origin tidak valid harus ditolak")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("origin valid ditolak: %v", err)
			}
		})
	}
}

func TestValidateSessionTTL(t *testing.T) {
	cfg := validBaseConfig()
	cfg.JWTSessionTTL = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("JWT_SESSION_TTL <= 0 harus ditolak")
	}
}
