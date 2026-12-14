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
	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// TestWindowIngestFlow menguji F4 end-to-end: consent bertingkat, ingestion
// agregat, penolakan field terlarang, idempotensi, dan kepemilikan sesi.
func TestWindowIngestFlow(t *testing.T) {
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
		JWTAccessSecret:       strings.Repeat("integration-window-secret-", 2),
		JWTAccessTTL:          15 * time.Minute,
		JWTRefreshTTL:         24 * time.Hour,
		CookieSecure:          false,
		CookieSameSite:        "lax",
		BcryptCost:            10,
		GlobalRateLimitPerMin: 10000,
		AuthRateLimitPerMin:   10000,
		DemoRateLimitPerMin:   10000,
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

	if err := db.Exec("DELETE FROM users WHERE email LIKE 'itest-window-%@example.com'").Error; err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email LIKE 'itest-window-%@example.com'").Error
	})

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	start := time.Now().In(loc).Add(-10 * time.Minute).Truncate(time.Minute)
	end := start.Add(5 * time.Minute)

	alice := newTestClient(app)
	aliceEmail := fmt.Sprintf("itest-window-%d-alice@example.com", time.Now().UnixNano())
	resp, env := alice.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        aliceEmail,
		"password":     "rahasia12345",
		"display_name": "Alice Window",
		"timezone":     "Asia/Jakarta",
		"consents":     map[string]bool{"typing_dynamics": true},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register status = %d body=%s", resp.StatusCode, env.raw)
	}
	var registerBody struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	env.into(t, &registerBody)
	aliceID, _ := uuid.Parse(registerBody.User.ID)
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email = ?", aliceEmail).Error
	})

	payload := func() map[string]any {
		return map[string]any{
			"window_start":    start.Format(time.RFC3339),
			"window_end":      end.Format(time.RFC3339),
			"typing_wpm":      55.126,
			"error_rate":      0.0412,
			"pause_ms_median": 320,
			"tab_leave_count": 2,
			"idle_ratio":      0.12,
			"scroll_velocity": 150.9,
			"task_type":       "deep_work",
		}
	}

	// 1. Consent bertingkat: typing sudah, tab belum.
	resp, env = alice.do(t, "POST", "/api/v1/windows", payload())
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("tanpa consent tab status = %d body=%s", resp.StatusCode, env.raw)
	}
	var errBody struct {
		Code    string            `json:"code"`
		Details map[string]string `json:"details"`
	}
	env.errorInto(t, &errBody)
	if errBody.Code != "CONSENT_REQUIRED" || errBody.Details["signal"] != "tab_activity" {
		t.Fatalf("error consent tab tidak sesuai: %+v", errBody)
	}

	// 2. Grant tab -> idle belum.
	resp, env = alice.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"tab_activity": true},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("grant tab status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "POST", "/api/v1/windows", payload())
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("tanpa consent idle status = %d body=%s", resp.StatusCode, env.raw)
	}
	env.errorInto(t, &errBody)
	if errBody.Details["signal"] != "idle_activity" {
		t.Fatalf("signal = %q, want idle_activity", errBody.Details["signal"])
	}

	// 3. Grant idle -> scroll belum (hanya dicek bila payload membawa scroll).
	resp, env = alice.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"idle_activity": true},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("grant idle status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "POST", "/api/v1/windows", payload())
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("tanpa consent scroll status = %d body=%s", resp.StatusCode, env.raw)
	}
	env.errorInto(t, &errBody)
	if errBody.Details["signal"] != "scroll_activity" {
		t.Fatalf("signal = %q, want scroll_activity", errBody.Details["signal"])
	}

	// 4. Grant scroll -> ingestion sukses.
	resp, env = alice.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"scroll_activity": true},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("grant scroll status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "POST", "/api/v1/windows", payload())
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create window status = %d body=%s", resp.StatusCode, env.raw)
	}
	if strings.Contains(env.raw, `"user_id"`) {
		t.Fatal("response window tidak boleh memuat user_id")
	}
	var created dto.WindowResponse
	env.into(t, &created)
	if created.ID == 0 {
		t.Fatal("id window tidak diisi")
	}
	if created.HourOfDay != int16(start.Hour()) {
		t.Fatalf("hour_of_day = %d, want %d", created.HourOfDay, start.Hour())
	}
	if created.TypingWPM == nil || *created.TypingWPM != 55.13 {
		t.Fatalf("typing_wpm = %v, want 55.13", created.TypingWPM)
	}
	if created.TaskType == nil || *created.TaskType != "deep_work" {
		t.Fatalf("task_type = %v", created.TaskType)
	}

	var count int64
	if err := db.Model(&focus.FeatureWindow{}).
		Where("user_id = ?", aliceID).Count(&count).Error; err != nil {
		t.Fatalf("hitung window: %v", err)
	}
	if count != 1 {
		t.Fatalf("feature_windows = %d, want 1", count)
	}
	var stored focus.FeatureWindow
	if err := db.Where("user_id = ?", aliceID).First(&stored).Error; err != nil {
		t.Fatalf("ambil window: %v", err)
	}
	if stored.UserID != aliceID {
		t.Fatalf("user_id tersimpan = %s, want %s", stored.UserID, aliceID)
	}

	// 5. Idempotensi: payload sama -> 200, ID sama, tetap satu baris.
	resp, env = alice.do(t, "POST", "/api/v1/windows", payload())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("repeat window status = %d body=%s", resp.StatusCode, env.raw)
	}
	var repeated dto.WindowResponse
	env.into(t, &repeated)
	if repeated.ID != created.ID {
		t.Fatalf("id berubah pada repeat: %d -> %d", created.ID, repeated.ID)
	}

	// Payload berbeda pada window_start yang sama: data lama dipertahankan.
	changed := payload()
	changed["typing_wpm"] = 99.0
	resp, env = alice.do(t, "POST", "/api/v1/windows", changed)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("conflict window status = %d body=%s", resp.StatusCode, env.raw)
	}
	env.into(t, &repeated)
	if repeated.TypingWPM == nil || *repeated.TypingWPM != 55.13 {
		t.Fatalf("first-write-wins gagal: typing_wpm = %v", repeated.TypingWPM)
	}
	if err := db.Model(&focus.FeatureWindow{}).
		Where("user_id = ?", aliceID).Count(&count).Error; err != nil {
		t.Fatalf("hitung window setelah repeat: %v", err)
	}
	if count != 1 {
		t.Fatalf("feature_windows setelah repeat = %d, want 1", count)
	}

	// 6. Field terlarang/asing ditolak sebelum menyentuh database.
	for name, extra := range map[string]map[string]any{
		"url":       {"url": "https://contoh.example"},
		"keystroke": {"keystrokes": "abc"},
		"site":      {"site_name": "contoh"},
		"owner":     {"user_id": uuid.New().String()},
	} {
		bad := payload()
		for k, v := range extra {
			bad[k] = v
		}
		resp, env = alice.do(t, "POST", "/api/v1/windows", bad)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status = %d body=%s, want 400", name, resp.StatusCode, env.raw)
		}
	}
	if err := db.Model(&focus.FeatureWindow{}).
		Where("user_id = ?", aliceID).Count(&count).Error; err != nil {
		t.Fatalf("hitung window setelah field terlarang: %v", err)
	}
	if count != 1 {
		t.Fatalf("field terlarang menambah baris: %d", count)
	}

	// 7. Validasi durasi, masa depan, dan task type.
	future := start.Add(24 * time.Hour)
	for name, mutate := range map[string]func(map[string]any){
		"durasi terlalu panjang": func(p map[string]any) {
			p["window_end"] = start.Add(31 * time.Minute).Format(time.RFC3339)
		},
		"masa depan": func(p map[string]any) {
			p["window_start"] = future.Format(time.RFC3339)
			p["window_end"] = future.Add(5 * time.Minute).Format(time.RFC3339)
		},
		"task tidak dikenal": func(p map[string]any) { p["task_type"] = "belanja" },
		"tanpa window_start": func(p map[string]any) { delete(p, "window_start") },
	} {
		bad := payload()
		mutate(bad)
		resp, env = alice.do(t, "POST", "/api/v1/windows", bad)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status = %d body=%s, want 400", name, resp.StatusCode, env.raw)
		}
	}

	// 8. Kepemilikan session_id: sesi milik user lain ditolak.
	bob := newTestClient(app)
	bobEmail := fmt.Sprintf("itest-window-%d-bob@example.com", time.Now().UnixNano())
	resp, env = bob.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        bobEmail,
		"password":     "rahasia12345",
		"display_name": "Bob Window",
		"timezone":     "Asia/Jakarta",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register bob status = %d body=%s", resp.StatusCode, env.raw)
	}
	var bobBody struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	env.into(t, &bobBody)
	bobID, _ := uuid.Parse(bobBody.User.ID)
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email = ?", bobEmail).Error
	})

	bobSession := &focus.FocusSession{
		ID:        uuid.New(),
		UserID:    bobID,
		StartedAt: time.Now().UTC().Add(-20 * time.Minute),
	}
	if err := db.Create(bobSession).Error; err != nil {
		t.Fatalf("buat sesi bob: %v", err)
	}
	withBobSession := payload()
	withBobSession["window_start"] = start.Add(-30 * time.Minute).Format(time.RFC3339)
	withBobSession["window_end"] = start.Add(-25 * time.Minute).Format(time.RFC3339)
	withBobSession["session_id"] = bobSession.ID.String()
	resp, env = alice.do(t, "POST", "/api/v1/windows", withBobSession)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("sesi milik orang lain status = %d body=%s, want 404", resp.StatusCode, env.raw)
	}

	// Sesi milik sendiri diterima.
	aliceSession := &focus.FocusSession{
		ID:        uuid.New(),
		UserID:    aliceID,
		StartedAt: time.Now().UTC().Add(-20 * time.Minute),
	}
	if err := db.Create(aliceSession).Error; err != nil {
		t.Fatalf("buat sesi alice: %v", err)
	}
	withOwnSession := payload()
	withOwnSession["window_start"] = start.Add(-45 * time.Minute).Format(time.RFC3339)
	withOwnSession["window_end"] = start.Add(-40 * time.Minute).Format(time.RFC3339)
	withOwnSession["session_id"] = aliceSession.ID.String()
	resp, env = alice.do(t, "POST", "/api/v1/windows", withOwnSession)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("sesi sendiri status = %d body=%s, want 201", resp.StatusCode, env.raw)
	}
	var own dto.WindowResponse
	env.into(t, &own)
	if own.SessionID == nil || *own.SessionID != aliceSession.ID {
		t.Fatalf("session_id response = %v, want %s", own.SessionID, aliceSession.ID)
	}

	// 9. Tanpa autentikasi.
	resp, _ = newTestClient(app).do(t, "POST", "/api/v1/windows", payload())
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("window tanpa auth status = %d, want 401", resp.StatusCode)
	}
}
