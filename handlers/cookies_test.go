package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/gofiber/fiber/v2"
)

func TestSetAuthCookieSameSiteNoneSecure(t *testing.T) {
	cfg := &config.Config{
		AppEnv:         "production",
		CookieSecure:   true,
		CookieSameSite: "none",
	}
	pair := &services.TokenPair{
		AccessToken:     "access-token",
		AccessExpiresAt: time.Now().Add(30 * 24 * time.Hour),
	}

	app := fiber.New()
	app.Get("/login", func(c *fiber.Ctx) error {
		setAuthCookies(c, cfg, pair)
		return c.SendStatus(fiber.StatusOK)
	})

	resp, err := app.Test(httptest.NewRequest("GET", "/login", nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	cookies := map[string]*http.Cookie{}
	for _, ck := range resp.Cookies() {
		cookies[ck.Name] = ck
	}
	if len(cookies) != 1 {
		t.Fatalf("harus hanya satu cookie sesi, dapat %d", len(cookies))
	}
	ck, ok := cookies[config.AccessCookieName]
	if !ok {
		t.Fatalf("cookie %s tidak ditemukan", config.AccessCookieName)
	}
	if !ck.Secure {
		t.Error("Secure harus true")
	}
	if !ck.HttpOnly {
		t.Error("HttpOnly harus true")
	}
	if ck.SameSite != http.SameSiteNoneMode {
		t.Errorf("SameSite = %v, want None", ck.SameSite)
	}
	if ck.Path != "/" {
		t.Errorf("Path = %q, want /", ck.Path)
	}
}
