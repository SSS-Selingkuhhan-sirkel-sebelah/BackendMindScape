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
	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TestBaselineAnomalyFlow menguji F6 end-to-end: baseline EWMA, deteksi
// penyimpangan, kondisi harian, learning-baseline, idempotensi recompute,
// validasi tanggal, isolasi antar user, dan consent guard.
func TestBaselineAnomalyFlow(t *testing.T) {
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
		JWTAccessSecret:       strings.Repeat("integration-insight-secret-", 2),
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

	if err := db.Exec("DELETE FROM users WHERE email LIKE 'itest-insight-%@example.com'").Error; err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email LIKE 'itest-insight-%@example.com'").Error
	})

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	future := today.AddDate(0, 0, 1).Format("2006-01-02")

	alice := newTestClient(app)
	aliceEmail := fmt.Sprintf("itest-insight-%d-alice@example.com", time.Now().UnixNano())
	resp, env := alice.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        aliceEmail,
		"password":     "rahasia12345",
		"display_name": "Alice Insight",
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
		t.Fatalf("register status = %d body=%s", resp.StatusCode, env.raw)
	}
	var registerBody struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	env.into(t, &registerBody)
	aliceID, err := uuid.Parse(registerBody.User.ID)
	if err != nil {
		t.Fatalf("user id tidak valid: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email = ?", aliceEmail).Error
	})

	// 9 hari baseline stabil, lalu 2 hari penyimpangan. Data ditanam langsung
	// ke database agar test tidak bergantung pada jam saat test dijalankan.
	for i := 10; i >= 2; i-- {
		insertInsightDay(t, db, aliceID, loc, today.AddDate(0, 0, -i), insightDay{
			wpm: 55, errorRate: 0.04, pause: 300, tab: 2, idle: 0.12, scroll: 120,
			mood: 4, sleep: 7.5, stressSelf: 2,
		})
	}
	insertInsightDay(t, db, aliceID, loc, today.AddDate(0, 0, -1), insightDay{
		wpm: 38, errorRate: 0.12, pause: 600, tab: 7, idle: 0.30, scroll: 190,
		mood: 2, sleep: 5.5, stressSelf: 4,
	})
	insertInsightDay(t, db, aliceID, loc, today, insightDay{
		wpm: 34, errorRate: 0.14, pause: 680, tab: 8, idle: 0.34, scroll: 210,
		mood: 2, sleep: 5.0, stressSelf: 5,
	})

	// 1. Recompute sampai hari ini.
	resp, env = alice.do(t, "POST", "/api/v1/insights/recompute", map[string]any{
		"date": today.Format("2006-01-02"),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("recompute status = %d body=%s", resp.StatusCode, env.raw)
	}
	if strings.Contains(env.raw, `"user_id"`) {
		t.Fatal("response insight tidak boleh memuat user_id")
	}
	var result dto.InsightRecomputeResponse
	env.into(t, &result)

	if result.Date != today.Format("2006-01-02") {
		t.Fatalf("date = %q, want %q", result.Date, today.Format("2006-01-02"))
	}
	if result.DaysProcessed != 11 {
		t.Fatalf("days_processed = %d, want 11", result.DaysProcessed)
	}
	if result.Summary == nil {
		t.Fatal("summary target tidak boleh null")
	}
	summary := result.Summary
	if summary.SummaryDate != today.Format("2006-01-02") {
		t.Fatalf("summary_date = %q", summary.SummaryDate)
	}
	if !summary.BaselineReady || summary.DataDays != 11 {
		t.Fatalf("baseline harus siap setelah 11 hari: ready=%v days=%d", summary.BaselineReady, summary.DataDays)
	}
	if summary.Confidence == nil || *summary.Confidence != "rendah" {
		t.Fatalf("confidence = %v, want rendah untuk 11 hari", summary.Confidence)
	}
	if summary.StressScore == nil || *summary.StressScore < 75 {
		t.Fatalf("stress_score = %v, want >= 75 pada episode", summary.StressScore)
	}
	if summary.FocusScore == nil || *summary.FocusScore > 30 {
		t.Fatalf("focus_score = %v, want <= 30 pada episode", summary.FocusScore)
	}
	if summary.SleepHours == nil || *summary.SleepHours != 5.0 {
		t.Fatalf("sleep_hours = %v, want 5.0", summary.SleepHours)
	}
	if len(summary.TopFactors) == 0 || len(summary.TopFactors) > 3 {
		t.Fatalf("top_factors harus 1..3, dapat %d", len(summary.TopFactors))
	}
	for _, factor := range summary.TopFactors {
		if factor.Code == "" || factor.Label == "" {
			t.Fatalf("faktor tidak lengkap: %+v", factor)
		}
	}

	wantConditions := []string{"stres_tinggi", "kurang_tidur", "fokus_drop", "risiko_burnout_naik"}
	for _, want := range wantConditions {
		if !containsString(summary.Conditions, want) {
			t.Errorf("kondisi %q tidak terdeteksi; dapat %v", want, summary.Conditions)
		}
	}
	if len(result.Baselines) != 6 {
		t.Fatalf("baselines = %d, want 6", len(result.Baselines))
	}
	for _, baseline := range result.Baselines {
		if baseline.NDays != 11 {
			t.Errorf("baseline %s n_days = %d, want 11", baseline.Feature, baseline.NDays)
		}
		if baseline.NObs < 22 {
			t.Errorf("baseline %s n_obs = %d, want >= 22", baseline.Feature, baseline.NObs)
		}
	}

	// 2. Recompute kedua harus idempoten (tanpa body -> hari ini).
	resp, env = alice.do(t, "POST", "/api/v1/insights/recompute", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("recompute kedua status = %d body=%s", resp.StatusCode, env.raw)
	}
	assertCount(t, db, &ml.DailySummary{}, aliceID, 11, "daily summaries")
	assertCount(t, db, &ml.FeatureBaseline{}, aliceID, 6, "feature baselines")
	var conditionCount int64
	if err := db.Model(&ml.DailyCondition{}).Where("user_id = ?", aliceID).Count(&conditionCount).Error; err != nil {
		t.Fatalf("hitung conditions: %v", err)
	}
	if conditionCount == 0 {
		t.Fatal("daily_conditions harus terisi")
	}

	// 3. Validasi tanggal.
	resp, env = alice.do(t, "POST", "/api/v1/insights/recompute", map[string]any{"date": future})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("tanggal masa depan status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "POST", "/api/v1/insights/recompute", map[string]any{"date": "2026-13-01"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("tanggal invalid status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "POST", "/api/v1/insights/recompute", map[string]any{
		"date": today.Format("2006-01-02"), "user_id": aliceID.String(),
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("field terlarang status = %d body=%s", resp.StatusCode, env.raw)
	}

	// 4. Belum ada data -> 200 dengan summary null, bukan error.
	bob := newTestClient(app)
	bobEmail := fmt.Sprintf("itest-insight-%d-bob@example.com", time.Now().UnixNano())
	resp, env = bob.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        bobEmail,
		"password":     "rahasia12345",
		"display_name": "Bob Insight",
		"timezone":     "Asia/Jakarta",
		"consents":     map[string]bool{"typing_dynamics": true},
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

	resp, env = bob.do(t, "POST", "/api/v1/insights/recompute", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("recompute tanpa data status = %d body=%s", resp.StatusCode, env.raw)
	}
	var empty dto.InsightRecomputeResponse
	env.into(t, &empty)
	if empty.DaysProcessed != 0 || empty.Summary != nil || len(empty.Baselines) != 0 {
		t.Fatalf("user tanpa data tidak boleh melihat data user lain: %+v", empty)
	}
	assertCount(t, db, &ml.DailySummary{}, bobID, 0, "daily summaries bob")

	// 5. Tanpa autentikasi -> 401.
	anon := newTestClient(app)
	resp, _ = anon.do(t, "POST", "/api/v1/insights/recompute", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa auth status = %d, want 401", resp.StatusCode)
	}

	// 6. Cabut consent `tab_activity`: baseline turunannya harus ikut dihapus
	// agar tidak ada data turunan yang tertinggal setelah consent dicabut.
	resp, env = alice.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"tab_activity": false},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke consent tab status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "POST", "/api/v1/insights/recompute", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("recompute tanpa consent tab status = %d body=%s", resp.StatusCode, env.raw)
	}
	var afterRevoke dto.InsightRecomputeResponse
	env.into(t, &afterRevoke)
	if len(afterRevoke.Baselines) != 5 {
		t.Fatalf("baselines setelah consent tab dicabut = %d, want 5", len(afterRevoke.Baselines))
	}
	for _, baseline := range afterRevoke.Baselines {
		if baseline.Feature == "tab_leave_count" {
			t.Fatal("baseline tab_leave_count harus dihapus saat consent dicabut")
		}
	}
	var tabBaselineCount int64
	if err := db.Model(&ml.FeatureBaseline{}).
		Where("user_id = ? AND feature = ?", aliceID, "tab_leave_count").
		Count(&tabBaselineCount).Error; err != nil {
		t.Fatalf("hitung baseline tab: %v", err)
	}
	if tabBaselineCount != 0 {
		t.Fatalf("baris baseline tab masih ada: %d", tabBaselineCount)
	}
	if afterRevoke.Summary == nil || !containsString(afterRevoke.Summary.Conditions, "stres_tinggi") {
		t.Fatalf("anomali tetap harus terdeteksi tanpa sinyal tab: %+v", afterRevoke.Summary)
	}

	// 7. Cabut consent typing -> recompute ditolak 403.
	resp, env = alice.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"typing_dynamics": false},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke consent status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "POST", "/api/v1/insights/recompute", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("recompute tanpa consent status = %d body=%s", resp.StatusCode, env.raw)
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

type insightDay struct {
	wpm        float64
	errorRate  float64
	pause      int32
	tab        int32
	idle       float64
	scroll     float64
	mood       int16
	sleep      float64
	stressSelf int16
}

func insertInsightDay(t *testing.T, db *gorm.DB, userID uuid.UUID, loc *time.Location, day time.Time, in insightDay) {
	t.Helper()

	created := time.Now().UTC()
	sleep := in.sleep
	stressSelf := in.stressSelf
	checkin := checkins.Checkin{
		ID:          uuid.New(),
		UserID:      userID,
		CheckinDate: day,
		Mood:        in.mood,
		SleepHours:  &sleep,
		StressSelf:  &stressSelf,
		CreatedAt:   created,
		UpdatedAt:   created,
	}
	if err := db.Create(&checkin).Error; err != nil {
		t.Fatalf("insert checkin %s: %v", day.Format("2006-01-02"), err)
	}

	for _, hour := range []int{9, 11} {
		start := time.Date(day.Year(), day.Month(), day.Day(), hour, 0, 0, 0, loc)
		wpm := in.wpm
		errorRate := in.errorRate
		pause := in.pause
		idle := in.idle
		scroll := in.scroll
		taskType := "deep_work"
		window := focus.FeatureWindow{
			UserID:         userID,
			WindowStart:    start.UTC(),
			WindowEnd:      start.Add(5 * time.Minute).UTC(),
			HourOfDay:      int16(hour),
			TypingWPM:      &wpm,
			ErrorRate:      &errorRate,
			PauseMsMedian:  &pause,
			TabLeaveCount:  in.tab,
			IdleRatio:      &idle,
			ScrollVelocity: &scroll,
			TaskType:       &taskType,
		}
		if err := db.Create(&window).Error; err != nil {
			t.Fatalf("insert window %s %02d:00: %v", day.Format("2006-01-02"), hour, err)
		}
	}
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
