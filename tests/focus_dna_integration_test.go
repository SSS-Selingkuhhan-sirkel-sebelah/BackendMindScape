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
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TestFocusDNAFlow menguji F9 end-to-end: K-Means dengan k 2..4 via
// silhouette, jam emas/lesu, durasi fokus, jadwal berat-pagi/ringan-siang,
// status data kurang, isolasi user, consent, dan pemakaian ulang snapshot.
func TestFocusDNAFlow(t *testing.T) {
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
		JWTAccessSecret:       strings.Repeat("integration-focusdna-secret-", 2),
		JWTAccessTTL:          15 * time.Minute,
		JWTRefreshTTL:         24 * time.Hour,
		CookieSecure:          false,
		CookieSameSite:        "lax",
		BcryptCost:            10,
		GlobalRateLimitPerMin: 10000,
		AuthRateLimitPerMin:   10000,
		DemoRateLimitPerMin:   10000,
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
	if err := db.Exec("DELETE FROM users WHERE email LIKE 'itest-focusdna-%@example.com'").Error; err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email LIKE 'itest-focusdna-%@example.com'").Error
	})

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	// Alice: pola jam yang jelas (pagi kuat, sore lesu).
	alice, aliceID := registerFocusDNAUser(t, app, "alice")
	insertFocusDNARhythm(t, db, aliceID, loc, today, 6,
		focusDNASample{hour: 9, wpm: 64, errorRate: 0.025, pause: 220, tab: 1, idle: 0.06, scroll: 70},
		focusDNASample{hour: 11, wpm: 61, errorRate: 0.030, pause: 240, tab: 1, idle: 0.08, scroll: 80},
		focusDNASample{hour: 14, wpm: 49, errorRate: 0.055, pause: 330, tab: 3, idle: 0.15, scroll: 130},
		focusDNASample{hour: 16, wpm: 36, errorRate: 0.110, pause: 520, tab: 6, idle: 0.28, scroll: 210},
	)

	resp, env := alice.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("focus-dna status = %d body=%s", resp.StatusCode, env.raw)
	}
	if strings.Contains(env.raw, `"user_id"`) {
		t.Fatal("response focus-dna tidak boleh memuat user_id")
	}

	var body dto.FocusDNAResponse
	env.into(t, &body)
	if body.Status != "siap" {
		t.Fatalf("status = %q, want siap (body=%s)", body.Status, env.raw)
	}
	if body.DataLabel != "data_pengguna" {
		t.Fatalf("data_label = %q", body.DataLabel)
	}
	if body.ActiveDays != 6 || body.DistinctHours != 4 {
		t.Fatalf("active_days=%d distinct_hours=%d, want 6/4", body.ActiveDays, body.DistinctHours)
	}
	if body.K < 2 || body.K > 4 || len(body.Clusters) != body.K {
		t.Fatalf("k=%d clusters=%d, want 2..4 dan sama", body.K, len(body.Clusters))
	}
	if body.Silhouette == nil || body.Quality == "" {
		t.Fatalf("silhouette/quality kosong: %+v", body)
	}
	if body.ComputedAt == nil || body.OptimalFocusMinutes == nil || *body.OptimalFocusMinutes <= 0 {
		t.Fatalf("computed_at/optimal_focus_minutes kosong: %+v", body)
	}
	if !containsHour(body.GoldenHours, 9) || !containsHour(body.GoldenHours, 11) {
		t.Fatalf("golden_hours = %v, harus memuat 9 dan 11", body.GoldenHours)
	}
	if !containsHour(body.SluggishHours, 16) {
		t.Fatalf("sluggish_hours = %v, harus memuat 16", body.SluggishHours)
	}
	if body.Clusters[0].Label != "jam_emas" {
		t.Fatalf("klaster pertama = %q, want jam_emas", body.Clusters[0].Label)
	}
	if body.Clusters[len(body.Clusters)-1].Label != "lesu" {
		t.Fatalf("klaster terakhir = %q, want lesu", body.Clusters[len(body.Clusters)-1].Label)
	}
	if body.Schedule == nil || len(body.Schedule.Blocks) == 0 {
		t.Fatalf("jadwal kosong: %+v", body.Schedule)
	}
	if body.Schedule.Rule == "" || !strings.Contains(body.Schedule.Rule, "berat") || !strings.Contains(body.Schedule.Rule, "ringan") {
		t.Fatalf("rule jadwal tidak informatif: %q", body.Schedule.Rule)
	}
	heavy := body.Schedule.Blocks[0]
	// Setelah jam 09:00, blok berat memakai sisa jam emas berikutnya (11:00);
	// setelah semua jam emas lewat, jadwal disusun untuk besok (09:00).
	if (heavy.Start != "09:00" && heavy.Start != "11:00") || heavy.Difficulty != "berat" || heavy.TaskType != "deep_work" || heavy.ClusterLabel != "jam_emas" {
		t.Fatalf("blok berat pagi salah: %+v", heavy)
	}
	if body.Schedule.ForDate != body.ForDate {
		t.Fatalf("for_date jadwal=%s vs response=%s", body.Schedule.ForDate, body.ForDate)
	}
	if !containsString(body.Explainer.FeaturesUsed, "typing_wpm") ||
		!containsString(body.Explainer.FeaturesUsed, "tab_leave_count") {
		t.Fatalf("features_used tidak lengkap: %v", body.Explainer.FeaturesUsed)
	}
	if body.Explainer.Method == "" || body.Explainer.Note == "" || body.Disclaimer == "" {
		t.Fatalf("explainer/disclaimer kosong: %+v", body.Explainer)
	}
	assertCount(t, db, &ml.FocusCluster{}, aliceID, int64(body.K), "focus clusters")

	// GET kedua memakai snapshot tersimpan; tidak ada K-Means ulang.
	firstComputed := *body.ComputedAt
	resp, env = alice.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("focus-dna kedua status = %d body=%s", resp.StatusCode, env.raw)
	}
	var second dto.FocusDNAResponse
	env.into(t, &second)
	if second.ComputedAt == nil || !second.ComputedAt.Equal(firstComputed) {
		t.Fatalf("snapshot segar tidak boleh dihitung ulang: %v -> %v", firstComputed, second.ComputedAt)
	}
	assertCount(t, db, &ml.FocusCluster{}, aliceID, int64(second.K), "focus clusters setelah GET kedua")

	// Window yang berubah setelah snapshot memicu perhitungan ulang.
	if err := db.Model(&focus.FeatureWindow{}).
		Where("user_id = ? AND hour_of_day = ?", aliceID, 9).
		Update("window_end", time.Now().UTC()).Error; err != nil {
		t.Fatalf("update window: %v", err)
	}
	resp, env = alice.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("focus-dna setelah data baru status = %d body=%s", resp.StatusCode, env.raw)
	}
	var refreshed dto.FocusDNAResponse
	env.into(t, &refreshed)
	if refreshed.ComputedAt == nil || !refreshed.ComputedAt.After(firstComputed) {
		t.Fatalf("snapshot harus dihitung ulang setelah window berubah: %v", refreshed.ComputedAt)
	}

	// Durasi optimal dapat berasal dari sesi fokus yang selesai.
	erin, erinID := registerFocusDNAUser(t, app, "erin")
	insertFocusDNARhythm(t, db, erinID, loc, today, 6,
		focusDNASample{hour: 9, wpm: 60, errorRate: 0.03, pause: 250, tab: 1, idle: 0.08, scroll: 90},
		focusDNASample{hour: 11, wpm: 58, errorRate: 0.035, pause: 260, tab: 1, idle: 0.09, scroll: 95},
		focusDNASample{hour: 14, wpm: 48, errorRate: 0.06, pause: 340, tab: 3, idle: 0.16, scroll: 140},
		focusDNASample{hour: 16, wpm: 40, errorRate: 0.10, pause: 480, tab: 5, idle: 0.24, scroll: 190},
	)
	insertFocusDNASessions(t, db, erinID, []int32{60, 45, 50})

	resp, env = erin.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("focus-dna erin status = %d body=%s", resp.StatusCode, env.raw)
	}
	var erinBody dto.FocusDNAResponse
	env.into(t, &erinBody)
	if erinBody.DurationSource != "sesi_fokus" {
		t.Fatalf("duration_source = %q, want sesi_fokus", erinBody.DurationSource)
	}
	if erinBody.OptimalFocusMinutes == nil || *erinBody.OptimalFocusMinutes != 50 {
		t.Fatalf("optimal_focus_minutes = %v, want 50", erinBody.OptimalFocusMinutes)
	}

	// Bob punya 3 hari aktif dan 2 jam berbeda: sudah memenuhi ambang minimum.
	bob, bobID := registerFocusDNAUser(t, app, "bob")
	insertFocusDNARhythm(t, db, bobID, loc, today, 3,
		focusDNASample{hour: 9, wpm: 58, errorRate: 0.035, pause: 260, tab: 2, idle: 0.09, scroll: 90},
		focusDNASample{hour: 11, wpm: 52, errorRate: 0.05, pause: 300, tab: 2, idle: 0.12, scroll: 110},
		focusDNASample{hour: 14, wpm: 44, errorRate: 0.08, pause: 380, tab: 4, idle: 0.18, scroll: 150},
	)
	resp, env = bob.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("focus-dna bob status = %d body=%s", resp.StatusCode, env.raw)
	}
	var bobBody dto.FocusDNAResponse
	env.into(t, &bobBody)
	if bobBody.Status != "siap" || bobBody.Reason != "" {
		t.Fatalf("status bob = %q/%q, want siap", bobBody.Status, bobBody.Reason)
	}
	if bobBody.MinActiveDays != 3 || bobBody.ActiveDays != 3 || bobBody.DaysNeeded != 0 {
		t.Fatalf("min=%d active=%d days_needed=%d, want 3/3/0", bobBody.MinActiveDays, bobBody.ActiveDays, bobBody.DaysNeeded)
	}
	if len(bobBody.Clusters) == 0 || bobBody.Schedule == nil {
		t.Fatalf("bob dengan 3 hari aktif harus punya klaster/jadwal: %+v", bobBody)
	}
	assertCount(t, db, &ml.FocusCluster{}, bobID, int64(bobBody.K), "focus clusters bob")

	// Bob2 baru punya 2 hari aktif: masih kurang 1 hari.
	bob2, bob2ID := registerFocusDNAUser(t, app, "bob2")
	insertFocusDNARhythm(t, db, bob2ID, loc, today, 2,
		focusDNASample{hour: 9, wpm: 55, errorRate: 0.04, pause: 280, tab: 2, idle: 0.10, scroll: 100},
		focusDNASample{hour: 14, wpm: 48, errorRate: 0.06, pause: 330, tab: 3, idle: 0.15, scroll: 130},
	)
	resp, env = bob2.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("focus-dna bob2 status = %d body=%s", resp.StatusCode, env.raw)
	}
	var bob2Body dto.FocusDNAResponse
	env.into(t, &bob2Body)
	if bob2Body.Status != "belum_cukup_data" || bob2Body.Reason != "hari_aktif_kurang" {
		t.Fatalf("status bob2 = %q/%q", bob2Body.Status, bob2Body.Reason)
	}
	if bob2Body.DaysNeeded != 1 || bob2Body.ActiveDays != 2 || bob2Body.MinActiveDays != 3 {
		t.Fatalf("days_needed=%d active_days=%d min=%d, want 1/2/3", bob2Body.DaysNeeded, bob2Body.ActiveDays, bob2Body.MinActiveDays)
	}
	if len(bob2Body.Clusters) != 0 || bob2Body.Schedule != nil {
		t.Fatalf("bob2 tidak boleh punya klaster/jadwal: %+v", bob2Body)
	}
	assertCount(t, db, &ml.FocusCluster{}, bob2ID, 0, "focus clusters bob2")

	// Carol tanpa data: 200 dengan status jelas.
	carol, carolID := registerFocusDNAUser(t, app, "carol")
	resp, env = carol.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("focus-dna carol status = %d body=%s", resp.StatusCode, env.raw)
	}
	var carolBody dto.FocusDNAResponse
	env.into(t, &carolBody)
	if carolBody.Status != "belum_ada_data" || carolBody.DaysNeeded != 3 || carolBody.ActiveDays != 0 {
		t.Fatalf("status carol salah: %+v", carolBody)
	}
	assertCount(t, db, &ml.FocusCluster{}, carolID, 0, "focus clusters carol")

	// Dave punya ritme berbeda: jam emas Alice tidak boleh bocor.
	dave, daveID := registerFocusDNAUser(t, app, "dave")
	insertFocusDNARhythm(t, db, daveID, loc, today, 6,
		focusDNASample{hour: 7, wpm: 34, errorRate: 0.12, pause: 520, tab: 6, idle: 0.28, scroll: 210},
		focusDNASample{hour: 8, wpm: 38, errorRate: 0.10, pause: 480, tab: 5, idle: 0.24, scroll: 190},
		focusDNASample{hour: 19, wpm: 62, errorRate: 0.028, pause: 230, tab: 1, idle: 0.07, scroll: 80},
		focusDNASample{hour: 20, wpm: 60, errorRate: 0.032, pause: 245, tab: 1, idle: 0.09, scroll: 90},
	)
	resp, env = dave.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("focus-dna dave status = %d body=%s", resp.StatusCode, env.raw)
	}
	var daveBody dto.FocusDNAResponse
	env.into(t, &daveBody)
	if !containsHour(daveBody.GoldenHours, 19) && !containsHour(daveBody.GoldenHours, 20) {
		t.Fatalf("golden_hours dave = %v, want 19/20", daveBody.GoldenHours)
	}
	if containsHour(daveBody.GoldenHours, 9) || containsHour(daveBody.GoldenHours, 11) {
		t.Fatalf("jam emas Alice bocor ke Dave: %v", daveBody.GoldenHours)
	}

	// Demo: snapshot sintetis dari seeder harus diganti hasil K-Means asli.
	demoClient := newTestClient(app)
	resp, env = demoClient.do(t, "POST", "/api/v1/demo/start", nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("demo start status = %d body=%s", resp.StatusCode, env.raw)
	}
	var demoStart dto.DemoStartResponse
	env.into(t, &demoStart)
	demoID, err := uuid.Parse(demoStart.User.ID)
	if err != nil {
		t.Fatalf("demo user id tidak valid: %v", err)
	}
	t.Cleanup(func() { _ = db.Exec("DELETE FROM users WHERE id = ?", demoID).Error })

	resp, env = demoClient.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("focus-dna demo status = %d body=%s", resp.StatusCode, env.raw)
	}
	var demoBody dto.FocusDNAResponse
	env.into(t, &demoBody)
	if demoBody.Status != "siap" || demoBody.DataLabel != "demo_sintetis" {
		t.Fatalf("status demo = %q/%q", demoBody.Status, demoBody.DataLabel)
	}
	if demoBody.K < 2 || demoBody.K > 4 || len(demoBody.GoldenHours) == 0 {
		t.Fatalf("focus dna demo tidak lengkap: k=%d golden=%v", demoBody.K, demoBody.GoldenHours)
	}
	if demoBody.ComputedAt == nil {
		t.Fatal("demo focus dna harus punya computed_at")
	}
	assertCount(t, db, &ml.FocusCluster{}, demoID, int64(demoBody.K), "focus clusters demo")

	// Tanpa auth -> 401; metode salah -> 405.
	anon := newTestClient(app)
	resp, _ = anon.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa auth status = %d, want 401", resp.StatusCode)
	}
	resp, _ = anon.do(t, "POST", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("metode salah status = %d, want 405", resp.StatusCode)
	}

	// Cabut consent tab -> snapshot dihitung ulang tanpa fitur tab.
	resp, env = alice.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"tab_activity": false},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke tab status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("focus-dna setelah revoke tab status = %d body=%s", resp.StatusCode, env.raw)
	}
	var afterRevoke dto.FocusDNAResponse
	env.into(t, &afterRevoke)
	if afterRevoke.ComputedAt == nil || !afterRevoke.ComputedAt.After(*refreshed.ComputedAt) {
		t.Fatalf("consent berubah harus memicu perhitungan ulang: %v", afterRevoke.ComputedAt)
	}
	if containsString(afterRevoke.Explainer.FeaturesUsed, "tab_leave_count") {
		t.Fatalf("fitur tab masih dipakai setelah consent dicabut: %v", afterRevoke.Explainer.FeaturesUsed)
	}

	// Cabut consent typing -> 403.
	resp, env = alice.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"typing_dynamics": false},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke typing status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("focus-dna tanpa consent typing status = %d body=%s", resp.StatusCode, env.raw)
	}
	var errBody struct {
		Code    string            `json:"code"`
		Details map[string]string `json:"details"`
	}
	env.errorInto(t, &errBody)
	if errBody.Code != "CONSENT_REQUIRED" || errBody.Details["signal"] != "typing_dynamics" {
		t.Fatalf("error consent tidak sesuai: %+v", errBody)
	}
}

type focusDNASample struct {
	hour      int
	wpm       float64
	errorRate float64
	pause     int32
	tab       int32
	idle      float64
	scroll    float64
}

func registerFocusDNAUser(t *testing.T, app *fiber.App, suffix string) (*testClient, uuid.UUID) {
	t.Helper()

	client := newTestClient(app)
	email := fmt.Sprintf("itest-focusdna-%d-%s@example.com", time.Now().UnixNano(), suffix)
	resp, env := client.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        email,
		"password":     "rahasia12345",
		"display_name": "Focus DNA " + suffix,
		"timezone":     "Asia/Jakarta",
		"consents": map[string]bool{
			"typing_dynamics": true,
			"tab_activity":    true,
			"idle_activity":   true,
			"scroll_activity": true,
			"checkin_data":    true,
			"coach_llm":       true,
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register %s status = %d body=%s", suffix, resp.StatusCode, env.raw)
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

// insertFocusDNARhythm menulis satu set window per hari untuk `days` hari
// terakhir (tidak termasuk hari ini agar tidak ada timestamp masa depan).
func insertFocusDNARhythm(
	t *testing.T,
	db *gorm.DB,
	userID uuid.UUID,
	loc *time.Location,
	today time.Time,
	days int,
	samples ...focusDNASample,
) {
	t.Helper()
	for day := 1; day <= days; day++ {
		date := today.AddDate(0, 0, -day)
		for _, sample := range samples {
			start := time.Date(date.Year(), date.Month(), date.Day(), sample.hour, 0, 0, 0, loc)
			wpm := sample.wpm
			errorRate := sample.errorRate
			pause := sample.pause
			idle := sample.idle
			scroll := sample.scroll
			taskType := "deep_work"
			window := focus.FeatureWindow{
				UserID:         userID,
				WindowStart:    start.UTC(),
				WindowEnd:      start.Add(5 * time.Minute).UTC(),
				HourOfDay:      int16(sample.hour),
				TypingWPM:      &wpm,
				ErrorRate:      &errorRate,
				PauseMsMedian:  &pause,
				TabLeaveCount:  sample.tab,
				IdleRatio:      &idle,
				ScrollVelocity: &scroll,
				TaskType:       &taskType,
			}
			if err := db.Create(&window).Error; err != nil {
				t.Fatalf("insert window %s %02d: %v", date.Format("2006-01-02"), sample.hour, err)
			}
		}
	}
}

func insertFocusDNASessions(t *testing.T, db *gorm.DB, userID uuid.UUID, minutes []int32) {
	t.Helper()
	now := time.Now().UTC()
	for i, value := range minutes {
		planned := value
		started := now.Add(-time.Duration(i+1) * time.Hour)
		ended := started.Add(time.Duration(value) * time.Minute)
		endReason := focus.EndReasonCompleted
		session := focus.FocusSession{
			ID:             uuid.New(),
			UserID:         userID,
			StartedAt:      started,
			EndedAt:        &ended,
			PlannedMinutes: &planned,
			EndReason:      &endReason,
		}
		if err := db.Create(&session).Error; err != nil {
			t.Fatalf("insert focus session: %v", err)
		}
	}
}

func containsHour(values []int16, want int16) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
