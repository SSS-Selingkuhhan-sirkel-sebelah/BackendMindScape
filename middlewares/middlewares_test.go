package middlewares_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/handlers"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/gofiber/fiber/v2"
)

func TestRecoverReturnsInternalError(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler})
	app.Use(middlewares.Recover())
	app.Get("/panic", func(c *fiber.Ctx) error {
		panic("boom")
	})

	resp, err := app.Test(httptest.NewRequest("GET", "/panic", nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 500 {
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}
	buf := make([]byte, 256)
	n, _ := resp.Body.Read(buf)
	if !strings.Contains(string(buf[:n]), "INTERNAL_ERROR") {
		t.Fatalf("body tidak memakai envelope error: %s", buf[:n])
	}
}

func TestSecureHeaders(t *testing.T) {
	cfg := &config.Config{AppEnv: "development"}
	app := fiber.New()
	app.Use(middlewares.Secure(cfg))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendString("ok") })

	resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("X-Content-Type-Options tidak diset")
	}
	if resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Error("X-Frame-Options tidak diset")
	}
	if !strings.Contains(resp.Header.Get("Permissions-Policy"), "camera=()") {
		t.Error("Permissions-Policy kamera tidak diblokir")
	}
	if resp.Header.Get("Strict-Transport-Security") != "" {
		t.Error("HSTS tidak boleh aktif di development")
	}
}

func TestRequestIDHeader(t *testing.T) {
	app := fiber.New()
	app.Use(middlewares.RequestID())
	app.Get("/", func(c *fiber.Ctx) error { return c.SendString("ok") })

	resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if resp.Header.Get("X-Request-ID") == "" {
		t.Error("X-Request-ID tidak diisi")
	}
}
