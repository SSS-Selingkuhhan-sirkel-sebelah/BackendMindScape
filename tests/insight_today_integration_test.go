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
)

// TestInsightTodayFlow menguji F5/F14 end-to-end: dashboard hari ini, tren
// 14 hari, satu insight utama, kartu penjelas, penyegaran otomatis, learning
// baseline, user tanpa data, isolasi antar user, dan consent guard.
func TestInsightTodayFlow(t *testing.T) {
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
		JWTAccessSecret:       strings.Repeat("integration-today-secret-", 2),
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

	if err := db.Exec("DELETE FROM users WHERE email LIKE 'itest-today-%@example.com'").Error; err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email LIKE 'itest-today-%@example.com'").Error
	})

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	alice, aliceID := registerTodayUser(t, app, "alice", map[string]bool{
		"typing_dynamics": true,
		"tab_activity":    true,
		"idle_activity":   true,
		"scroll_activity": true,
		"checkin_data":    true,
		"coach_llm":       true,
	})

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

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

	// 1. GET pertama menyegarkan ringkasan secara otomatis.
	resp, env := alice.do(t, "GET", "/api/v1/insights/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("today status = %d body=%s", resp.StatusCode, env.raw)
	}
	if strings.Contains(env.raw, `"user_id"`) {
		t.Fatal("response today tidak boleh memuat user_id")
	}
	var todayResp dto.InsightTodayResponse
	env.into(t, &todayResp)

	if todayResp.Date != today.Format("2006-01-02") {
		t.Fatalf("date = %q, want %q", todayResp.Date, today.Format("2006-01-02"))
	}
	if todayResp.Summary == nil {
		t.Fatal("summary hari ini tidak boleh null")
	}
	if !todayResp.Summary.BaselineReady || todayResp.Summary.DataDays != 11 {
		t.Fatalf("baseline = ready:%v days:%d", todayResp.Summary.BaselineReady, todayResp.Summary.DataDays)
	}
	if todayResp.LearningBaseline || todayResp.DataDays != 11 {
		t.Fatalf("learning=%v data_days=%d", todayResp.LearningBaseline, todayResp.DataDays)
	}
	if todayResp.Summary.StressScore == nil || *todayResp.Summary.StressScore < 75 {
		t.Fatalf("stress_score = %v, want >= 75", todayResp.Summary.StressScore)
	}
	if todayResp.Summary.FocusScore == nil || *todayResp.Summary.FocusScore > 30 {
		t.Fatalf("focus_score = %v, want <= 30", todayResp.Summary.FocusScore)
	}
	if !containsString(todayResp.Summary.Conditions, "stres_tinggi") {
		t.Fatalf("kondisi stres_tinggi tidak terdeteksi: %v", todayResp.Summary.Conditions)
	}
	if todayResp.Insight.Code != "stres_tinggi" || todayResp.Insight.Tone != "perhatian" {
		t.Fatalf("insight utama salah: %+v", todayResp.Insight)
	}
	if !strings.Contains(todayResp.Insight.Message, "Skor stres") {
		t.Fatalf("pesan insight tidak memuat angka: %s", todayResp.Insight.Message)
	}
	if todayResp.Explainer.Question == "" || len(todayResp.Explainer.Factors) == 0 {
		t.Fatalf("explainer kosong: %+v", todayResp.Explainer)
	}
	if todayResp.Explainer.Factors[0].Code == "" || todayResp.Explainer.Factors[0].Label == "" {
		t.Fatalf("faktor penjelas tidak lengkap: %+v", todayResp.Explainer.Factors[0])
	}
	if todayResp.Disclaimer == "" {
		t.Fatal("disclaimer wajib ada")
	}
	if todayResp.TrendDays != 14 || len(todayResp.Trend) != 11 {
		t.Fatalf("trend_days=%d len=%d, want 14/11", todayResp.TrendDays, len(todayResp.Trend))
	}
	last := todayResp.Trend[len(todayResp.Trend)-1]
	if last.Date != today.Format("2006-01-02") || last.StressScore == nil {
		t.Fatalf("titik tren terakhir salah: %+v", last)
	}
	if len(last.Conditions) == 0 {
		t.Fatal("titik tren hari ini harus memuat kondisi")
	}
	firstComputed := todayResp.Summary.ComputedAt

	// 2. GET kedua tetap ringan: ringkasan tidak dihitung ulang.
	resp, env = alice.do(t, "GET", "/api/v1/insights/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("today kedua status = %d body=%s", resp.StatusCode, env.raw)
	}
	var second dto.InsightTodayResponse
	env.into(t, &second)
	if second.Summary == nil || !second.Summary.ComputedAt.Equal(firstComputed) {
		t.Fatalf("ringkasan segar tidak boleh dihitung ulang: %v -> %v", firstComputed, second.Summary)
	}
	assertCount(t, db, &ml.DailySummary{}, aliceID, 11, "daily summaries")

	// 3. Data baru setelah perhitungan memicu penyegaran.
	oldComputed := time.Now().UTC().Add(-time.Hour)
	if err := db.Model(&ml.DailySummary{}).
		Where("user_id = ? AND summary_date = ?", aliceID, today.Format("2006-01-02")).
		Update("computed_at", oldComputed).Error; err != nil {
		t.Fatalf("set computed_at lama: %v", err)
	}
	fresh := time.Now().UTC()
	wpm, errorRate, idle := 36.0, 0.15, 0.35
	pause := int32(700)
	window := focus.FeatureWindow{
		UserID:        aliceID,
		WindowStart:   fresh,
		WindowEnd:     fresh.Add(time.Minute),
		HourOfDay:     int16(fresh.In(loc).Hour()),
		TypingWPM:     &wpm,
		ErrorRate:     &errorRate,
		PauseMsMedian: &pause,
		IdleRatio:     &idle,
	}
	if err := db.Create(&window).Error; err != nil {
		t.Fatalf("insert window baru: %v", err)
	}

	resp, env = alice.do(t, "GET", "/api/v1/insights/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("today setelah data baru status = %d body=%s", resp.StatusCode, env.raw)
	}
	var refreshed dto.InsightTodayResponse
	env.into(t, &refreshed)
	if refreshed.Summary == nil || !refreshed.Summary.ComputedAt.After(oldComputed) {
		t.Fatalf("ringkasan harus disegarkan setelah data baru: %v", refreshed.Summary)
	}
	assertCount(t, db, &ml.DailySummary{}, aliceID, 11, "daily summaries setelah refresh")

	// 4. Learning baseline: 3 hari data belum cukup untuk menyebut anomali.
	bob, bobID := registerTodayUser(t, app, "bob", map[string]bool{
		"typing_dynamics": true,
		"checkin_data":    true,
	})
	for i := 2; i >= 0; i-- {
		insertInsightDay(t, db, bobID, loc, today.AddDate(0, 0, -i), insightDay{
			wpm: 50, errorRate: 0.05, pause: 320, tab: 3, idle: 0.15, scroll: 130,
			mood: 3, sleep: 7.0, stressSelf: 3,
		})
	}

	resp, env = bob.do(t, "GET", "/api/v1/insights/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("today bob status = %d body=%s", resp.StatusCode, env.raw)
	}
	var bobResp dto.InsightTodayResponse
	env.into(t, &bobResp)
	if bobResp.Summary == nil || bobResp.Summary.BaselineReady {
		t.Fatalf("bob seharusnya masih belajar baseline: %+v", bobResp.Summary)
	}
	if bobResp.Summary.StressScore != nil || bobResp.Summary.FocusScore != nil || bobResp.Summary.DeviationSigma != nil {
		t.Fatalf("skor bob sebelum baseline siap harus null: %+v", bobResp.Summary)
	}
	if len(bobResp.Summary.Conditions) != 0 {
		t.Fatalf("kondisi bob sebelum baseline siap harus kosong: %v", bobResp.Summary.Conditions)
	}
	if bobResp.Insight.Code != "belajar_baseline" || bobResp.Insight.Tone != "netral" {
		t.Fatalf("insight bob salah: %+v", bobResp.Insight)
	}
	if !bobResp.LearningBaseline || bobResp.DataDays != 3 {
		t.Fatalf("learning=%v data_days=%d, want true/3", bobResp.LearningBaseline, bobResp.DataDays)
	}
	if len(bobResp.Trend) != 3 {
		t.Fatalf("tren bob = %d, want 3 (tidak boleh melihat data Alice)", len(bobResp.Trend))
	}
	for _, point := range bobResp.Trend {
		if point.StressScore != nil || point.FocusScore != nil {
			t.Fatalf("tren sebelum baseline siap tidak boleh memuat skor: %+v", point)
		}
	}
	if bobResp.Insight.Message == "" || !strings.Contains(bobResp.Insight.Message, "hari") {
		t.Fatalf("pesan learning baseline tidak informatif: %s", bobResp.Insight.Message)
	}

	// 5. User tanpa data: 200 dengan summary null, bukan error.
	carol, carolID := registerTodayUser(t, app, "carol", map[string]bool{
		"typing_dynamics": true,
	})
	resp, env = carol.do(t, "GET", "/api/v1/insights/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("today carol status = %d body=%s", resp.StatusCode, env.raw)
	}
	var carolResp dto.InsightTodayResponse
	env.into(t, &carolResp)
	if carolResp.Summary != nil || len(carolResp.Trend) != 0 {
		t.Fatalf("carol tidak boleh punya data: %+v", carolResp)
	}
	if carolResp.Insight.Code != "belum_ada_data" {
		t.Fatalf("insight carol = %+v", carolResp.Insight)
	}
	if carolResp.LearningBaseline || carolResp.DataDays != 0 {
		t.Fatalf("carol tidak boleh mengklaim baseline: %+v", carolResp)
	}
	assertCount(t, db, &ml.DailySummary{}, carolID, 0, "daily summaries carol")

	// 6. Tanpa autentikasi -> 401; metode salah -> 405.
	anon := newTestClient(app)
	resp, _ = anon.do(t, "GET", "/api/v1/insights/today", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa auth status = %d, want 401", resp.StatusCode)
	}
	resp, _ = anon.do(t, "POST", "/api/v1/insights/today", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("metode salah status = %d, want 405", resp.StatusCode)
	}

	// 7. Consent dicabut -> ringkasan disegarkan dan baseline turunannya hilang.
	resp, env = alice.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"tab_activity": false},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke tab status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "GET", "/api/v1/insights/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("today setelah revoke status = %d body=%s", resp.StatusCode, env.raw)
	}
	var afterRevoke dto.InsightTodayResponse
	env.into(t, &afterRevoke)
	if afterRevoke.Summary == nil || afterRevoke.Summary.ComputedAt.Before(refreshed.Summary.ComputedAt) {
		t.Fatalf("consent berubah harus memicu recompute: %v", afterRevoke.Summary)
	}
	for _, factor := range afterRevoke.Explainer.Factors {
		if factor.Code == "tab_leave_count" {
			t.Fatal("faktor tab_leave_count tidak boleh tampil setelah consent dicabut")
		}
	}
	var tabBaseline int64
	if err := db.Model(&ml.FeatureBaseline{}).
		Where("user_id = ? AND feature = ?", aliceID, "tab_leave_count").
		Count(&tabBaseline).Error; err != nil {
		t.Fatalf("hitung baseline tab: %v", err)
	}
	if tabBaseline != 0 {
		t.Fatalf("baseline tab masih ada: %d", tabBaseline)
	}

	// 8. Consent typing dicabut -> 403.
	resp, env = alice.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"typing_dynamics": false},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke typing status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "GET", "/api/v1/insights/today", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("today tanpa consent status = %d body=%s", resp.StatusCode, env.raw)
	}
}

func registerTodayUser(t *testing.T, app *fiber.App, suffix string, consents map[string]bool) (*testClient, uuid.UUID) {
	t.Helper()

	client := newTestClient(app)
	email := fmt.Sprintf("itest-today-%d-%s@example.com", time.Now().UnixNano(), suffix)
	resp, env := client.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        email,
		"password":     "rahasia12345",
		"display_name": "Today " + suffix,
		"timezone":     "Asia/Jakarta",
		"consents":     consents,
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
