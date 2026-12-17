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

func TestSetAuthCookiesSameSiteNoneSecure(t *testing.T) {
	cfg := &config.Config{
		AppEnv:         "production",
		CookieSecure:   true,
		CookieSameSite: "none",
	}
	pair := &services.TokenPair{
		AccessToken:      "access-token",
		RefreshToken:     "refresh-token",
		AccessExpiresAt:  time.Now().Add(15 * time.Minute),
		RefreshExpiresAt: time.Now().Add(24 * time.Hour),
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
	for _, name := range []string{config.AccessCookieName, config.RefreshCookieName} {
		ck, ok := cookies[name]
		if !ok {
			t.Fatalf("cookie %s tidak ditemukan", name)
		}
		if !ck.Secure {
			t.Errorf("%s: Secure harus true", name)
		}
		if !ck.HttpOnly {
			t.Errorf("%s: HttpOnly harus true", name)
		}
		if ck.SameSite != http.SameSiteNoneMode {
			t.Errorf("%s: SameSite = %v, want None", name, ck.SameSite)
		}
	}
	if cookies[config.RefreshCookieName].Path != "/api/v1/auth" {
		t.Errorf("path ms_rt = %q", cookies[config.RefreshCookieName].Path)
	}
}
