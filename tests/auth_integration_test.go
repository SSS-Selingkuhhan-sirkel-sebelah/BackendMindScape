package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	database "github.com/ehanz12/BackendMindScape/databases"
	"github.com/ehanz12/BackendMindScape/handlers"
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/gofiber/fiber/v2"
)

// TestAuthConsentFlow adalah integration test Phase 1.
// Jalankan dengan:
//
//	TEST_DATABASE_URL='postgres://user:pass@localhost:5432/mindscape_test?sslmode=disable' go test ./tests -v
//
// Test dilewati bila TEST_DATABASE_URL tidak diset, sehingga `go test ./...`
// tetap cepat dan tidak membutuhkan database.
func TestAuthConsentFlow(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL tidak diset; melewati integration test")
	}

	cfg := &config.Config{
		AppEnv:                "test",
		DatabaseURL:           dsn,
		DBMaxOpenConns:        5,
		DBMaxIdleConns:        2,
		DBConnMaxLifetimeMin:  5,
		DBConnMaxIdleTimeMin:  2,
		JWTAccessSecret:       strings.Repeat("integration-test-secret-", 2),
		JWTAccessTTL:          15 * time.Minute,
		JWTRefreshTTL:         24 * time.Hour,
		CookieSecure:          false,
		CookieSameSite:        "lax",
		BcryptCost:            10,
		GlobalRateLimitPerMin: 10000,
		AuthRateLimitPerMin:   10000,
	}

	ctx := context.Background()
	db, err := database.ConnectDB(ctx, cfg)
	if err != nil {
		t.Fatalf("ConnectDB: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := database.Migrate(ctx, cfg); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// Bersihkan data test sebelumnya (cascade ke tabel anak).
	if err := db.Exec("DELETE FROM users WHERE email LIKE 'itest-%@example.com'").Error; err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email LIKE 'itest-%@example.com'").Error
	})

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	alice := newTestClient(app)
	aliceEmail := fmt.Sprintf("itest-%d-alice@example.com", time.Now().UnixNano())

	// 1. Register.
	resp, env := alice.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        aliceEmail,
		"password":     "rahasia12345",
		"display_name": "Alice",
		"timezone":     "Asia/Jakarta",
		"consents":     map[string]bool{"typing_dynamics": true, "tab_activity": true},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register status = %d body=%s", resp.StatusCode, env.raw)
	}
	if strings.Contains(env.raw, "password_hash") || strings.Contains(env.raw, "ms_at") {
		t.Fatal("response register membocorkan hash/token")
	}
	if alice.cookies["ms_at"] == "" || alice.cookies["ms_rt"] == "" {
		t.Fatal("cookie autentikasi tidak diset")
	}
	var registerBody struct {
		User struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
	}
	env.into(t, &registerBody)
	if registerBody.User.ID == "" || registerBody.User.Email != aliceEmail {
		t.Fatalf("payload user tidak sesuai: %+v", registerBody.User)
	}

	// 2. Duplicate register -> 409.
	resp, _ = newTestClient(app).do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email": aliceEmail, "password": "rahasia12345", "display_name": "Alice",
	})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate register status = %d, want 409", resp.StatusCode)
	}

	// 3. /me memakai cookie.
	resp, env = alice.do(t, "GET", "/api/v1/me", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me status = %d body=%s", resp.StatusCode, env.raw)
	}

	// 4. Consent awal.
	resp, env = alice.do(t, "GET", "/api/v1/consents", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("consents status = %d body=%s", resp.StatusCode, env.raw)
	}
	var consentBody struct {
		Consents []struct {
			Signal  string `json:"signal"`
			Granted bool   `json:"granted"`
		} `json:"consents"`
	}
	env.into(t, &consentBody)
	if len(consentBody.Consents) != 2 {
		t.Fatalf("jumlah consent = %d, want 2", len(consentBody.Consents))
	}

	// 5. Revoke satu consent.
	resp, env = alice.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"tab_activity": false, "coach_llm": true},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update consents status = %d body=%s", resp.StatusCode, env.raw)
	}
	var updatedBody struct {
		Consents []struct {
			Signal  string `json:"signal"`
			Granted bool   `json:"granted"`
		} `json:"consents"`
	}
	env.into(t, &updatedBody)
	foundRevoked := false
	for _, c := range updatedBody.Consents {
		if c.Signal == "tab_activity" && !c.Granted {
			foundRevoked = true
		}
	}
	if !foundRevoked {
		t.Fatal("consent tab_activity tidak berubah menjadi revoked")
	}

	// 6. Rotasi refresh token.
	oldRefresh := alice.cookies["ms_rt"]
	resp, env = alice.do(t, "POST", "/api/v1/auth/refresh", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("refresh status = %d body=%s", resp.StatusCode, env.raw)
	}
	if alice.cookies["ms_rt"] == oldRefresh {
		t.Fatal("refresh token tidak dirotasi")
	}

	// 7. Token lama tidak boleh dipakai lagi.
	reuse := newTestClient(app)
	reuse.cookies["ms_rt"] = oldRefresh
	resp, _ = reuse.do(t, "POST", "/api/v1/auth/refresh", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("reuse refresh status = %d, want 401", resp.StatusCode)
	}

	// 8. Logout mencabut sesi.
	resp, env = alice.do(t, "POST", "/api/v1/auth/logout", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("logout status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, _ = alice.do(t, "GET", "/api/v1/me", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me setelah logout status = %d, want 401", resp.StatusCode)
	}

	// 9. Login ulang & isolasi data antar user.
	alice = newTestClient(app)
	resp, env = alice.do(t, "POST", "/api/v1/auth/login", map[string]any{
		"email": aliceEmail, "password": "rahasia12345",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d body=%s", resp.StatusCode, env.raw)
	}

	bob := newTestClient(app)
	resp, env = bob.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        fmt.Sprintf("itest-%d-bob@example.com", time.Now().UnixNano()),
		"password":     "rahasia12345",
		"display_name": "Bob",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register bob status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = bob.do(t, "GET", "/api/v1/consents", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("consents bob status = %d body=%s", resp.StatusCode, env.raw)
	}
	var bobConsents struct {
		Consents []any `json:"consents"`
	}
	env.into(t, &bobConsents)
	if len(bobConsents.Consents) != 0 {
		t.Fatalf("bob melihat consent user lain: %d", len(bobConsents.Consents))
	}

	// 10. Kredensial salah & endpoint tanpa auth.
	resp, _ = newTestClient(app).do(t, "POST", "/api/v1/auth/login", map[string]any{
		"email": aliceEmail, "password": "salah-sekali",
	})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("login salah status = %d, want 401", resp.StatusCode)
	}
	resp, _ = newTestClient(app).do(t, "GET", "/api/v1/me", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me tanpa cookie status = %d, want 401", resp.StatusCode)
	}

	// 11. Endpoint tidak dikenal -> 404 dengan envelope.
	resp, env = alice.do(t, "GET", "/api/v1/tidak-ada", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown endpoint status = %d body=%s", resp.StatusCode, env.raw)
	}
	var notFound struct {
		Code string `json:"code"`
	}
	env.errorInto(t, &notFound)
	if notFound.Code != "NOT_FOUND" {
		t.Fatalf("kode error = %q, want NOT_FOUND", notFound.Code)
	}

	// 12. Metode salah pada endpoint yang ada -> 405.
	resp, _ = newTestClient(app).do(t, "GET", "/api/v1/auth/login", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("wrong method status = %d, want 405", resp.StatusCode)
	}

	// 13. Health check.
	resp, env = newTestClient(app).do(t, "GET", "/healthz", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status = %d body=%s", resp.StatusCode, env.raw)
	}
}

// testClient menyimpan cookie seperti browser agar alur auth bisa diuji end-to-end.
type testClient struct {
	app     *fiber.App
	cookies map[string]string
}

func newTestClient(app *fiber.App) *testClient {
	return &testClient{app: app, cookies: map[string]string{}}
}

type testEnvelope struct {
	raw     string
	Data    json.RawMessage `json:"data"`
	Error   json.RawMessage `json:"error"`
	hasJSON bool
}

func (e *testEnvelope) into(t *testing.T, out any) {
	t.Helper()
	if err := json.Unmarshal(e.Data, out); err != nil {
		t.Fatalf("decode data: %v (body=%s)", err, e.raw)
	}
}

func (e *testEnvelope) errorInto(t *testing.T, out any) {
	t.Helper()
	if len(e.Error) == 0 || string(e.Error) == "null" {
		t.Fatalf("response tidak punya error (body=%s)", e.raw)
	}
	if err := json.Unmarshal(e.Error, out); err != nil {
		t.Fatalf("decode error: %v (body=%s)", err, e.raw)
	}
}

func (cl *testClient) do(t *testing.T, method, path string, body any) (*http.Response, *testEnvelope) {
	t.Helper()

	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(payload)
	}

	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if len(cl.cookies) > 0 {
		parts := make([]string, 0, len(cl.cookies))
		for k, v := range cl.cookies {
			parts = append(parts, k+"="+v)
		}
		req.Header.Set("Cookie", strings.Join(parts, "; "))
	}

	resp, err := cl.app.Test(req, -1)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}

	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 || c.Value == "" {
			delete(cl.cookies, c.Name)
			continue
		}
		cl.cookies[c.Name] = c.Value
	}

	buf := new(bytes.Buffer)
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		t.Fatalf("read body: %v", err)
	}
	resp.Body.Close()

	env := &testEnvelope{raw: buf.String()}
	if json.Unmarshal(buf.Bytes(), env) == nil {
		env.hasJSON = true
	}
	return resp, env
}
