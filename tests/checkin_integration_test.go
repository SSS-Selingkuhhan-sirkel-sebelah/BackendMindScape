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
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/gofiber/fiber/v2"
)

// TestCheckinFlow menguji F3 end-to-end: consent guard, create, upsert,
// validasi, katalog tag, rentang tanggal, dan isolasi antar user.
func TestCheckinFlow(t *testing.T) {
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
		JWTAccessSecret:       strings.Repeat("integration-checkin-secret-", 2),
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

	if err := db.Exec("DELETE FROM users WHERE email LIKE 'itest-checkin-%@example.com'").Error; err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email LIKE 'itest-checkin-%@example.com'").Error
	})

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	today := time.Now().In(loc).Format("2006-01-02")
	tomorrow := time.Now().In(loc).AddDate(0, 0, 1).Format("2006-01-02")

	alice := newTestClient(app)
	aliceEmail := fmt.Sprintf("itest-checkin-%d-alice@example.com", time.Now().UnixNano())
	resp, env := alice.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        aliceEmail,
		"password":     "rahasia12345",
		"display_name": "Alice Checkin",
		"timezone":     "Asia/Jakarta",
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
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email = ?", aliceEmail).Error
	})

	// 1. Tanpa consent checkin_data -> 403 dengan details.signal.
	resp, env = alice.do(t, "POST", "/api/v1/checkins", map[string]any{
		"checkin_date": today,
		"mood":         4,
	})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("checkin tanpa consent status = %d body=%s", resp.StatusCode, env.raw)
	}
	var errBody struct {
		Code    string            `json:"code"`
		Details map[string]string `json:"details"`
	}
	env.errorInto(t, &errBody)
	if errBody.Code != "CONSENT_REQUIRED" || errBody.Details["signal"] != "checkin_data" {
		t.Fatalf("error consent tidak sesuai: %+v", errBody)
	}

	resp, env = alice.do(t, "GET", "/api/v1/checkins", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("list tanpa consent status = %d body=%s", resp.StatusCode, env.raw)
	}

	// 2. Katalog tag tidak memerlukan consent check-in, hanya auth.
	resp, env = alice.do(t, "GET", "/api/v1/activity-tags", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("activity-tags status = %d body=%s", resp.StatusCode, env.raw)
	}
	var tagList dto.ActivityTagListResponse
	env.into(t, &tagList)
	if len(tagList.Tags) != 9 {
		t.Fatalf("jumlah tag = %d, want 9", len(tagList.Tags))
	}

	// 3. Grant consent checkin_data.
	resp, env = alice.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"checkin_data": true},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("grant consent status = %d body=%s", resp.StatusCode, env.raw)
	}

	// 4. Create check-in hari ini.
	resp, env = alice.do(t, "POST", "/api/v1/checkins", map[string]any{
		"checkin_date": today,
		"mood":         4,
		"energy":       3,
		"stress_self":  2,
		"sleep_hours":  7.55,
		"note":         "  Hari ini tenang  ",
		"tags":         []string{"olahraga_ringan", "tidur_cukup", "olahraga_ringan"},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create checkin status = %d body=%s", resp.StatusCode, env.raw)
	}
	var created dto.CheckinResponse
	env.into(t, &created)
	if created.CheckinDate != today {
		t.Fatalf("checkin_date = %q, want %q", created.CheckinDate, today)
	}
	if created.Mood != 4 || created.Energy == nil || *created.Energy != 3 {
		t.Fatalf("payload check-in tidak sesuai: %+v", created)
	}
	if created.SleepHours == nil || *created.SleepHours != 7.6 {
		t.Fatalf("sleep_hours = %v, want 7.6", created.SleepHours)
	}
	if created.Note == nil || *created.Note != "Hari ini tenang" {
		t.Fatalf("note = %v", created.Note)
	}
	if len(created.Tags) != 2 {
		t.Fatalf("tags = %+v, want 2", created.Tags)
	}

	// 5. Verifikasi baris nyata di database.
	var checkinCount int64
	if err := db.Model(&checkins.Checkin{}).
		Where("user_id = ?", registerBody.User.ID).
		Count(&checkinCount).Error; err != nil {
		t.Fatalf("hitung check-in: %v", err)
	}
	if checkinCount != 1 {
		t.Fatalf("checkins = %d, want 1", checkinCount)
	}
	var tagCount int
	if err := db.Raw(`
		SELECT count(*) FROM checkin_tags ct
		JOIN checkins c ON c.id = ct.checkin_id
		WHERE c.user_id = ?`, registerBody.User.ID).Scan(&tagCount).Error; err != nil {
		t.Fatalf("hitung tag: %v", err)
	}
	if tagCount != 2 {
		t.Fatalf("checkin_tags = %d, want 2", tagCount)
	}

	// 6. Isi ulang tanggal yang sama -> 200, tetap satu baris, tag diganti.
	resp, env = alice.do(t, "POST", "/api/v1/checkins", map[string]any{
		"checkin_date": today,
		"mood":         2,
		"tags":         []string{"lembur"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upsert checkin status = %d body=%s", resp.StatusCode, env.raw)
	}
	var updated dto.CheckinResponse
	env.into(t, &updated)
	if updated.Mood != 2 || updated.Energy != nil || updated.Note != nil {
		t.Fatalf("upsert tidak mengganti field: %+v", updated)
	}
	if len(updated.Tags) != 1 || updated.Tags[0].Code != "lembur" {
		t.Fatalf("tags setelah upsert = %+v", updated.Tags)
	}
	if err := db.Model(&checkins.Checkin{}).
		Where("user_id = ?", registerBody.User.ID).
		Count(&checkinCount).Error; err != nil {
		t.Fatalf("hitung check-in setelah upsert: %v", err)
	}
	if checkinCount != 1 {
		t.Fatalf("checkins setelah upsert = %d, want 1", checkinCount)
	}
	if err := db.Raw(`
		SELECT count(*) FROM checkin_tags ct
		JOIN checkins c ON c.id = ct.checkin_id
		WHERE c.user_id = ?`, registerBody.User.ID).Scan(&tagCount).Error; err != nil {
		t.Fatalf("hitung tag setelah upsert: %v", err)
	}
	if tagCount != 1 {
		t.Fatalf("checkin_tags setelah upsert = %d, want 1", tagCount)
	}

	// 7. List dengan rentang eksplisit.
	resp, env = alice.do(t, "GET", "/api/v1/checkins?from="+today+"&to="+today, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list checkin status = %d body=%s", resp.StatusCode, env.raw)
	}
	var list dto.CheckinListResponse
	env.into(t, &list)
	if list.From != today || list.To != today || len(list.Checkins) != 1 {
		t.Fatalf("list check-in tidak sesuai: %+v", list)
	}
	if list.Checkins[0].Mood != 2 {
		t.Fatalf("mood list = %d, want 2", list.Checkins[0].Mood)
	}

	// 8. Default range (30 hari) juga memuat hari ini.
	resp, env = alice.do(t, "GET", "/api/v1/checkins", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("default list status = %d body=%s", resp.StatusCode, env.raw)
	}
	env.into(t, &list)
	if len(list.Checkins) != 1 {
		t.Fatalf("default list = %d baris, want 1", len(list.Checkins))
	}

	// 9. Validasi input.
	for name, payload := range map[string]map[string]any{
		"mood di luar rentang": {"checkin_date": today, "mood": 9},
		"tanggal masa depan":   {"checkin_date": tomorrow, "mood": 3},
		"tag tidak dikenal":    {"checkin_date": today, "mood": 3, "tags": []string{"tidak_ada"}},
		"tanggal invalid":      {"checkin_date": "2026-13-01", "mood": 3},
	} {
		resp, env = alice.do(t, "POST", "/api/v1/checkins", payload)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status = %d body=%s, want 400", name, resp.StatusCode, env.raw)
		}
	}

	resp, env = alice.do(t, "GET", "/api/v1/checkins?from=2026-12-10&to=2026-12-01", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("range terbalik status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "GET", "/api/v1/checkins?from=bukan-tanggal", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("from invalid status = %d body=%s", resp.StatusCode, env.raw)
	}

	// 10. Isolasi antar user.
	bob := newTestClient(app)
	bobEmail := fmt.Sprintf("itest-checkin-%d-bob@example.com", time.Now().UnixNano())
	resp, env = bob.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        bobEmail,
		"password":     "rahasia12345",
		"display_name": "Bob Checkin",
		"timezone":     "Asia/Jakarta",
		"consents":     map[string]bool{"checkin_data": true},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register bob status = %d body=%s", resp.StatusCode, env.raw)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email = ?", bobEmail).Error
	})
	resp, env = bob.do(t, "GET", "/api/v1/checkins?from="+today+"&to="+today, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list bob status = %d body=%s", resp.StatusCode, env.raw)
	}
	env.into(t, &list)
	if len(list.Checkins) != 0 {
		t.Fatalf("bob melihat %d check-in milik orang lain", len(list.Checkins))
	}

	// 11. Tanpa autentikasi.
	resp, _ = newTestClient(app).do(t, "GET", "/api/v1/checkins", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("checkin tanpa auth status = %d, want 401", resp.StatusCode)
	}
}
