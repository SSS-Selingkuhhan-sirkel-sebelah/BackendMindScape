package tests

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	database "github.com/ehanz12/BackendMindScape/databases"
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/handlers"
	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/ehanz12/BackendMindScape/models/coach"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// TestPrivacyFlow menguji F13 end-to-end: konfirmasi wajib, penghapusan akun
// dan seluruh data turunan, pembersihan cookie/sesi, isolasi antar user, serta
// status HTTP.
func TestPrivacyFlow(t *testing.T) {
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
		JWTAccessSecret:       strings.Repeat("integration-privacy-secret-", 2),
		JWTAccessTTL:          15 * time.Minute,
		JWTRefreshTTL:         24 * time.Hour,
		CookieSecure:          false,
		CookieSameSite:        "lax",
		BcryptCost:            10,
		GlobalRateLimitPerMin: 10000,
		AuthRateLimitPerMin:   10000,
		DemoRateLimitPerMin:   10000,
		CoachRateLimitPerMin:  12,
		DemoTTL:               24 * time.Hour,
		DemoCleanupInterval:   time.Hour,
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
	if err := db.Exec("DELETE FROM users WHERE email LIKE 'itest-privacy-%@example.com'").Error; err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email LIKE 'itest-privacy-%@example.com'").Error
	})

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	alice, aliceID := registerPrivacyUser(t, app, "alice")
	bob, bobID := registerPrivacyUser(t, app, "bob")

	// Alice membuat data di beberapa tabel agar cascade benar-benar teruji.
	resp, env := alice.do(t, "POST", "/api/v1/checkins", map[string]any{
		"mood": 4,
		"note": "Catatan pribadi yang harus ikut terhapus.",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("checkin alice = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "POST", "/api/v1/coach/chat", map[string]any{
		"message": "Aku ingin memahami pola fokuskku.",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("coach chat alice = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "POST", "/api/v1/safety/help", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("safety help alice = %d body=%s", resp.StatusCode, env.raw)
	}

	assertCount(t, db, &checkins.Checkin{}, aliceID, 1, "checkin alice sebelum hapus")
	assertCount(t, db, &coach.CoachMessage{}, aliceID, 2, "chat alice sebelum hapus")
	assertCount(t, db, &coach.SafetyEvent{}, aliceID, 1, "safety event alice sebelum hapus")

	oldAccess := alice.cookies[config.AccessCookieName]
	oldRefresh := alice.cookies[config.RefreshCookieName]
	if oldAccess == "" || oldRefresh == "" {
		t.Fatal("cookie sesi alice tidak tersedia")
	}

	// Konfirmasi wajib: body kosong, salah, atau field asing ditolak.
	resp, env = alice.do(t, "DELETE", "/api/v1/me/data", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("hapus tanpa body = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "DELETE", "/api/v1/me/data", map[string]any{"confirm": "YA"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("konfirmasi salah = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "DELETE", "/api/v1/me/data", map[string]any{
		"confirm": "HAPUS",
		"user_id": aliceID.String(),
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("field asing harus ditolak = %d body=%s", resp.StatusCode, env.raw)
	}
	if !userExists(t, db, aliceID) {
		t.Fatal("user tidak boleh terhapus sebelum konfirmasi valid")
	}

	// Metode & auth.
	resp, env = alice.do(t, "GET", "/api/v1/me/data", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /me/data = %d body=%s", resp.StatusCode, env.raw)
	}
	anonymous := newTestClient(app)
	resp, env = anonymous.do(t, "DELETE", "/api/v1/me/data", map[string]any{"confirm": "HAPUS"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("hapus tanpa auth = %d body=%s", resp.StatusCode, env.raw)
	}

	// Penghapusan permanen (konfirmasi case-insensitive).
	resp, env = alice.do(t, "DELETE", "/api/v1/me/data", map[string]any{"confirm": "hapus"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("hapus data = %d body=%s", resp.StatusCode, env.raw)
	}
	var deleted dto.DeleteMyDataResponse
	env.into(t, &deleted)
	if !deleted.Deleted || deleted.DeletedAt.IsZero() || deleted.Message == "" {
		t.Fatalf("response hapus tidak lengkap: %+v", deleted)
	}
	if strings.Contains(env.raw, `"user_id"`) || strings.Contains(env.raw, "password") {
		t.Fatalf("response hapus membocorkan data internal: %s", env.raw)
	}

	// Cookie sesi dibersihkan oleh response.
	if _, ok := alice.cookies[config.AccessCookieName]; ok {
		t.Fatal("cookie access harus dihapus")
	}
	if _, ok := alice.cookies[config.RefreshCookieName]; ok {
		t.Fatal("cookie refresh harus dihapus")
	}

	// Token lama tidak bisa dipakai lagi karena user + sesi sudah dihapus.
	alice.cookies[config.AccessCookieName] = oldAccess
	resp, env = alice.do(t, "GET", "/api/v1/me", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("akses token lama setelah hapus = %d body=%s", resp.StatusCode, env.raw)
	}
	refresher := newTestClient(app)
	refresher.cookies[config.RefreshCookieName] = oldRefresh
	resp, env = refresher.do(t, "POST", "/api/v1/auth/refresh", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("refresh token lama setelah hapus = %d body=%s", resp.StatusCode, env.raw)
	}

	// Seluruh baris milik Alice hilang, katalog global tetap ada.
	if userExists(t, db, aliceID) {
		t.Fatal("user alice masih ada setelah penghapusan")
	}
	assertCount(t, db, &checkins.Checkin{}, aliceID, 0, "checkin alice")
	assertCount(t, db, &users.Consent{}, aliceID, 0, "consent alice")
	assertCount(t, db, &users.AuthSession{}, aliceID, 0, "sesi alice")
	assertCount(t, db, &coach.CoachMessage{}, aliceID, 0, "coach alice")
	assertCount(t, db, &coach.SafetyEvent{}, aliceID, 0, "safety alice")

	// User lain tidak tersentuh.
	resp, env = bob.do(t, "GET", "/api/v1/me", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bob setelah hapus alice = %d body=%s", resp.StatusCode, env.raw)
	}
	if !userExists(t, db, bobID) {
		t.Fatal("user bob ikut terhapus")
	}
	assertCount(t, db, &users.Consent{}, bobID, 3, "consent bob")
}

func registerPrivacyUser(t *testing.T, app *fiber.App, suffix string) (*testClient, uuid.UUID) {
	t.Helper()

	client := newTestClient(app)
	email := fmt.Sprintf("itest-privacy-%d-%s@example.com", time.Now().UnixNano(), suffix)
	resp, env := client.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        email,
		"password":     "rahasia12345",
		"display_name": "Privacy " + suffix,
		"timezone":     "Asia/Jakarta",
		"consents": map[string]bool{
			"checkin_data":    true,
			"typing_dynamics": true,
			"coach_llm":       true,
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register %s = %d body=%s", suffix, resp.StatusCode, env.raw)
	}
	var body struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	env.into(t, &body)
	id, err := uuid.Parse(body.User.ID)
	if err != nil {
		t.Fatalf("user id %s tidak valid: %v", suffix, err)
	}
	return client, id
}
