package middlewares_test

import (
	"io"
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

func TestCORSPreflightWithCredentials(t *testing.T) {
	cfg := &config.Config{CORSOrigins: []string{"https://app.example.com"}}
	app := fiber.New()
	app.Use(middlewares.CORS(cfg))
	app.Post("/submit", func(c *fiber.Ctx) error { return c.SendString("ok") })

	req := httptest.NewRequest("OPTIONS", "http://api.example.com/submit", nil)
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "content-type")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusNoContent {
		t.Fatalf("status = %d, want 204", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Errorf("Allow-Origin = %q", got)
	}
	if got := resp.Header.Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Allow-Credentials = %q, want true", got)
	}
}

func TestCORSDisallowedOriginGetsNoAllowOrigin(t *testing.T) {
	cfg := &config.Config{CORSOrigins: []string{"https://app.example.com"}}
	app := fiber.New()
	app.Use(middlewares.CORS(cfg))
	app.Post("/submit", func(c *fiber.Ctx) error { return c.SendString("ok") })

	req := httptest.NewRequest("OPTIONS", "http://api.example.com/submit", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	req.Header.Set("Access-Control-Request-Method", "POST")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("origin ditolak tidak boleh mendapat Allow-Origin, dapat %q", got)
	}
}

func TestCORSWithoutOriginsDoesNotPanic(t *testing.T) {
	cfg := &config.Config{}
	app := fiber.New()
	app.Use(middlewares.CORS(cfg))
	app.Post("/submit", func(c *fiber.Ctx) error { return c.SendString("ok") })

	req := httptest.NewRequest("OPTIONS", "http://api.example.com/submit", nil)
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("Access-Control-Request-Method", "POST")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("daftar origin kosong tidak boleh mengizinkan origin, dapat %q", got)
	}
}

func TestOriginCheck(t *testing.T) {
	cfg := &config.Config{CORSOrigins: []string{"https://app.example.com"}}

	newApp := func() *fiber.App {
		app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler})
		app.Use(middlewares.OriginCheck(cfg))
		app.Post("/write", func(c *fiber.Ctx) error { return c.SendString("ok") })
		app.Get("/read", func(c *fiber.Ctx) error { return c.SendString("ok") })
		return app
	}

	cases := []struct {
		name       string
		method     string
		host       string
		origin     string
		referer    string
		wantStatus int
	}{
		{name: "origin diizinkan", method: "POST", host: "api.example.com", origin: "https://app.example.com", wantStatus: 200},
		{name: "origin ditolak", method: "POST", host: "api.example.com", origin: "https://evil.example.com", wantStatus: 403},
		{name: "tanpa origin lolos", method: "POST", host: "api.example.com", wantStatus: 200},
		{name: "GET origin asing lolos", method: "GET", host: "api.example.com", origin: "https://evil.example.com", wantStatus: 200},
		{name: "referer diizinkan", method: "POST", host: "api.example.com", referer: "https://app.example.com/form", wantStatus: 200},
		{name: "same host diizinkan", method: "POST", host: "api.example.com", origin: "https://api.example.com", wantStatus: 200},
		{name: "origin null ditolak", method: "POST", host: "api.example.com", origin: "null", wantStatus: 403},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			url := "https://" + tc.host + "/write"
			if tc.method == "GET" {
				url = "https://" + tc.host + "/read"
			}
			req := httptest.NewRequest(tc.method, url, nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.referer != "" {
				req.Header.Set("Referer", tc.referer)
			}
			resp, err := newApp().Test(req)
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}
			if tc.wantStatus == 403 {
				body, _ := io.ReadAll(resp.Body)
				if !strings.Contains(string(body), "FORBIDDEN") {
					t.Errorf("body tidak memakai envelope FORBIDDEN: %s", body)
				}
			}
		})
	}
}
