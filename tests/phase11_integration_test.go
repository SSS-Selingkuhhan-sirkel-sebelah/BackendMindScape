package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	database "github.com/ehanz12/BackendMindScape/databases"
	"github.com/ehanz12/BackendMindScape/handlers"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TestPhase11ForecastQuestWeekly menguji F10 (forecast), F11 (quest +
// Thompson Sampling), F12/X7 (laporan mingguan), safety pause, consent, dan
// isolasi user.
func TestPhase11ForecastQuestWeekly(t *testing.T) {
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
		JWTAccessSecret:       strings.Repeat("integration-phase11-secret-", 2),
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
	const emailPattern = "itest-phase11-%@example.com"
	if err := db.Exec("DELETE FROM users WHERE email LIKE ?", emailPattern).Error; err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	t.Cleanup(func() { _ = db.Exec("DELETE FROM users WHERE email LIKE ?", emailPattern).Error })

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	user, userID := registerPhase11User(t, app, "utama")
	seedPhase11Summaries(t, db, userID, 21)

	// F10: forecast 7 hari.
	resp, env := user.do(t, "GET", "/api/v1/forecast", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("forecast = %d body=%s", resp.StatusCode, env.raw)
	}
	var forecast struct {
		Status   string `json:"status"`
		Method   string `json:"method"`
		DataDays int    `json:"data_days"`
		Horizon  int    `json:"horizon_days"`
		Forecast []struct {
			TargetDate  string  `json:"target_date"`
			BurnoutRisk float64 `json:"burnout_risk"`
			RiskLower   float64 `json:"risk_lower"`
			RiskUpper   float64 `json:"risk_upper"`
		} `json:"forecast"`
		Drivers []struct {
			Factor string `json:"factor"`
		} `json:"drivers"`
		BacktestMAE *float64 `json:"backtest_mae"`
		Disclaimer  string   `json:"disclaimer"`
	}
	env.into(t, &forecast)
	if forecast.Status != "siap" || forecast.Method != "holt_winters" || forecast.DataDays != 21 {
		t.Fatalf("forecast metadata tidak sesuai: %+v", forecast)
	}
	if len(forecast.Forecast) != 7 || forecast.Horizon != 7 {
		t.Fatalf("forecast points = %d horizon=%d", len(forecast.Forecast), forecast.Horizon)
	}
	for _, point := range forecast.Forecast {
		if point.RiskLower > point.BurnoutRisk || point.BurnoutRisk > point.RiskUpper {
			t.Fatalf("rentang forecast tidak valid: %+v", point)
		}
	}
	if len(forecast.Drivers) == 0 || forecast.BacktestMAE == nil || forecast.Disclaimer == "" {
		t.Fatalf("forecast tidak lengkap: %+v", forecast)
	}
	if strings.Contains(env.raw, `"user_id"`) {
		t.Fatalf("forecast membocorkan user_id: %s", env.raw)
	}
	assertCount(t, db, &ml.Forecast{}, userID, 7, "forecast tersimpan")

	// GET ulang harus idempoten (tetap 7 baris).
	resp, env = user.do(t, "GET", "/api/v1/forecast", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("forecast ulang = %d body=%s", resp.StatusCode, env.raw)
	}
	assertCount(t, db, &ml.Forecast{}, userID, 7, "forecast setelah GET ulang")

	// Early feedback: data 3 hari, skor belum ada (baseline belum siap).
	early, earlyID := registerPhase11User(t, app, "early")
	seedPhase11EarlySummaries(t, db, earlyID, 3)
	resp, env = early.do(t, "GET", "/api/v1/forecast", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("forecast early = %d body=%s", resp.StatusCode, env.raw)
	}
	var earlyForecast struct {
		Status     string `json:"status"`
		DataDays   int    `json:"data_days"`
		DaysNeeded int    `json:"days_needed"`
		Forecast   []any  `json:"forecast"`
		Feedback   *struct {
			Code          string   `json:"code"`
			Title         string   `json:"title"`
			Message       string   `json:"message"`
			AvailableDays int      `json:"available_days"`
			Highlights    []string `json:"highlights"`
		} `json:"feedback"`
		Drivers []struct {
			Factor string `json:"factor"`
		} `json:"drivers"`
	}
	env.into(t, &earlyForecast)
	if earlyForecast.Status != "belum_cukup_data" || len(earlyForecast.Forecast) != 0 {
		t.Fatalf("forecast early tidak boleh memproyeksikan: %+v", earlyForecast)
	}
	if earlyForecast.Feedback == nil || earlyForecast.Feedback.Code != "data_terbatas" ||
		earlyForecast.Feedback.AvailableDays != 3 || earlyForecast.Feedback.Message == "" {
		t.Fatalf("feedback early tidak lengkap: %+v", earlyForecast.Feedback)
	}
	highlights := strings.Join(earlyForecast.Feedback.Highlights, "|")
	if !strings.Contains(highlights, "3 hari data") || !strings.Contains(highlights, "tidur") {
		t.Fatalf("highlights early tidak informatif: %s", highlights)
	}
	driverFactors := make([]string, 0, len(earlyForecast.Drivers))
	for _, driver := range earlyForecast.Drivers {
		driverFactors = append(driverFactors, driver.Factor)
		if driver.Factor == "stress_score" || driver.Factor == "focus_score" {
			t.Fatalf("driver skor tidak boleh ada sebelum baseline siap: %+v", earlyForecast.Drivers)
		}
	}
	if !strings.Contains(strings.Join(driverFactors, ","), "sleep_hours") {
		t.Fatalf("driver tidur harus tersedia di early feedback: %v", driverFactors)
	}
	assertCount(t, db, &ml.Forecast{}, earlyID, 0, "forecast early tidak boleh dipersist")

	// F12/X7: laporan mingguan.
	resp, env = user.do(t, "GET", "/api/v1/reflection/weekly", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("weekly = %d body=%s", resp.StatusCode, env.raw)
	}
	var weekly struct {
		Status      string   `json:"status"`
		DataDays    int      `json:"data_days"`
		Reflections []string `json:"reflections"`
		Summary     string   `json:"summary"`
		Stress      struct {
			Average *float64 `json:"average"`
		} `json:"stress"`
		Quests struct {
			Issued int `json:"issued"`
		} `json:"quests"`
	}
	env.into(t, &weekly)
	if weekly.Status != "siap" || weekly.DataDays != 7 {
		t.Fatalf("weekly metadata tidak sesuai: %+v", weekly)
	}
	if len(weekly.Reflections) != 2 || weekly.Summary == "" || weekly.Stress.Average == nil {
		t.Fatalf("weekly tidak lengkap: %+v", weekly)
	}
	if strings.Contains(env.raw, `"user_id"`) {
		t.Fatalf("weekly membocorkan user_id: %s", env.raw)
	}

	// F11: quest hari ini.
	resp, env = user.do(t, "GET", "/api/v1/quests/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("quests today = %d body=%s", resp.StatusCode, env.raw)
	}
	var today struct {
		Paused     bool     `json:"paused_by_safety"`
		Conditions []string `json:"conditions"`
		Quests     []struct {
			LogID       string          `json:"log_id"`
			Status      string          `json:"status"`
			CoachText   string          `json:"coach_text"`
			Explanation json.RawMessage `json:"explanation"`
		} `json:"quests"`
		Limit int `json:"limit"`
	}
	env.into(t, &today)
	if today.Paused || len(today.Quests) == 0 || len(today.Quests) > 3 || today.Limit != 3 {
		t.Fatalf("quest today tidak sesuai: %+v", today)
	}
	if today.Quests[0].CoachText == "" || len(today.Quests[0].Explanation) == 0 {
		t.Fatalf("quest tidak punya penjelasan: %+v", today.Quests[0])
	}
	logID := today.Quests[0].LogID

	// Feedback lewat endpoint PRD (POST /v1/feedback).
	resp, env = user.do(t, "POST", "/api/v1/feedback", map[string]any{
		"quest_log_id": logID,
		"action":       "nanti",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("feedback later = %d body=%s", resp.StatusCode, env.raw)
	}
	var responded struct {
		Status string `json:"status"`
		Bandit struct {
			Pulls int `json:"pulls"`
		} `json:"bandit"`
	}
	env.into(t, &responded)
	if responded.Status != "later" || responded.Bandit.Pulls != 1 {
		t.Fatalf("feedback later tidak sesuai: %+v", responded)
	}

	// Mulai lalu selesai lewat endpoint quest.
	resp, env = user.do(t, "POST", "/api/v1/quests/"+logID+"/respond", map[string]any{"action": "mulai"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("respond started = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = user.do(t, "POST", "/api/v1/quests/"+logID+"/respond", map[string]any{"action": "selesai"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("respond done = %d body=%s", resp.StatusCode, env.raw)
	}
	env.into(t, &responded)
	if responded.Status != "done" || responded.Bandit.Pulls != 3 {
		t.Fatalf("respond done tidak sesuai: %+v", responded)
	}

	// Done bersifat terminal: selesai ulang ditolak 409, bukan reset ke offered.
	resp, env = user.do(t, "POST", "/api/v1/quests/"+logID+"/respond", map[string]any{"action": "selesai"})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("respond done ulang = %d body=%s, want 409", resp.StatusCode, env.raw)
	}
	var doneErr struct {
		Code string `json:"code"`
	}
	env.errorInto(t, &doneErr)
	if doneErr.Code != "QUEST_COMPLETED" {
		t.Fatalf("kode done ulang = %q, want QUEST_COMPLETED (body=%s)", doneErr.Code, env.raw)
	}

	// GET setelah done harus mengembalikan status done yang sama.
	resp, env = user.do(t, "GET", "/api/v1/quests/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("quests today setelah done = %d body=%s", resp.StatusCode, env.raw)
	}
	env.into(t, &today)
	foundDone := false
	for _, quest := range today.Quests {
		if quest.LogID == logID {
			foundDone = quest.Status == "done"
			break
		}
	}
	if !foundDone {
		t.Fatalf("GET quests/today tidak mempertahankan status done: %+v", today.Quests)
	}

	// Status done tidak bisa kembali ke skipped.
	resp, env = user.do(t, "POST", "/api/v1/quests/"+logID+"/respond", map[string]any{"action": "lewati"})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("done lalu skipped = %d body=%s", resp.StatusCode, env.raw)
	}

	// Safety aktif menjeda quest dan menolak respons.
	resp, env = user.do(t, "POST", "/api/v1/safety/help", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("safety help = %d body=%s", resp.StatusCode, env.raw)
	}
	var safety struct {
		EventID string `json:"event_id"`
	}
	env.into(t, &safety)
	if safety.EventID == "" {
		t.Fatal("event safety tidak dibuat")
	}

	resp, env = user.do(t, "GET", "/api/v1/quests/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("quests saat safety = %d body=%s", resp.StatusCode, env.raw)
	}
	env.into(t, &today)
	if !today.Paused || len(today.Quests) != 0 {
		t.Fatalf("quest seharusnya dijeda: %+v", today)
	}
	resp, env = user.do(t, "POST", "/api/v1/quests/"+logID+"/respond", map[string]any{"action": "selesai"})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("respond saat safety = %d body=%s", resp.StatusCode, env.raw)
	}

	// Acknowledge mengembalikan quest.
	resp, env = user.do(t, "POST", "/api/v1/safety/events/"+safety.EventID+"/acknowledge", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ack safety = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = user.do(t, "GET", "/api/v1/quests/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("quests setelah ack = %d body=%s", resp.StatusCode, env.raw)
	}
	env.into(t, &today)
	if today.Paused || len(today.Quests) == 0 {
		t.Fatalf("quest tidak kembali setelah ack: %+v", today)
	}

	// Validasi & metode.
	resp, env = user.do(t, "POST", "/api/v1/quests/"+logID+"/respond", map[string]any{"action": "hapus"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("action invalid = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = user.do(t, "GET", "/api/v1/quests/"+logID+"/respond", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET respond = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = user.do(t, "POST", "/api/v1/quests/bukan-uuid/respond", map[string]any{"action": "selesai"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("id invalid = %d body=%s", resp.StatusCode, env.raw)
	}

	// Isolasi user lain.
	other, _ := registerPhase11User(t, app, "lain")
	resp, env = other.do(t, "POST", "/api/v1/quests/"+logID+"/respond", map[string]any{"action": "selesai"})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("respond log user lain = %d body=%s", resp.StatusCode, env.raw)
	}

	// Consent typing dicabut memblokir ketiga fitur.
	resp, env = user.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"typing_dynamics": false},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke consent = %d body=%s", resp.StatusCode, env.raw)
	}
	for _, path := range []string{"/api/v1/forecast", "/api/v1/quests/today", "/api/v1/reflection/weekly"} {
		resp, env = user.do(t, "GET", path, nil)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s tanpa consent = %d body=%s", path, resp.StatusCode, env.raw)
		}
	}
}

func registerPhase11User(t *testing.T, app *fiber.App, suffix string) (*testClient, uuid.UUID) {
	t.Helper()

	client := newTestClient(app)
	email := fmt.Sprintf("itest-phase11-%d-%s@example.com", time.Now().UnixNano(), suffix)
	resp, env := client.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        email,
		"password":     "rahasia12345",
		"display_name": "Phase11 " + suffix,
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

func seedPhase11EarlySummaries(t *testing.T, db *gorm.DB, userID uuid.UUID, days int) {
	t.Helper()

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	computedAt := time.Now().UTC()
	for offset := days - 1; offset >= 0; offset-- {
		day := today.AddDate(0, 0, -offset)
		index := days - offset
		sleep := 6.2 + float64(index)*0.2
		mood := 3.2 + float64(index)*0.1
		summary := ml.DailySummary{
			ID:            uuid.New(),
			UserID:        userID,
			SummaryDate:   day,
			SleepHours:    &sleep,
			MoodAvg:       &mood,
			TopFactors:    json.RawMessage(`[]`),
			BaselineReady: false,
			DataDays:      int32(index),
			ComputedAt:    computedAt,
		}
		if err := db.Create(&summary).Error; err != nil {
			t.Fatalf("seed early summary %s: %v", day.Format("2006-01-02"), err)
		}
	}
}

func seedPhase11Summaries(t *testing.T, db *gorm.DB, userID uuid.UUID, days int) {
	t.Helper()

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	computedAt := time.Now().UTC()
	confidence := ml.ConfidenceTinggi

	for offset := days - 1; offset >= 0; offset-- {
		day := today.AddDate(0, 0, -offset)
		index := days - offset
		stress := float64(38+index) + float64(offset%3)*2
		focus := float64(72-index/3) - float64(offset%2)
		sleep := 7.2 - float64(index)/20
		mood := 4.2 - float64(index)/30
		if stress > 95 {
			stress = 95
		}
		if focus < 20 {
			focus = 20
		}
		summary := ml.DailySummary{
			ID:            uuid.New(),
			UserID:        userID,
			SummaryDate:   day,
			StressScore:   &stress,
			FocusScore:    &focus,
			SleepHours:    &sleep,
			MoodAvg:       &mood,
			TopFactors:    json.RawMessage(`[]`),
			BaselineReady: true,
			DataDays:      int32(index),
			Confidence:    &confidence,
			ComputedAt:    computedAt,
		}
		if err := db.Create(&summary).Error; err != nil {
			t.Fatalf("seed summary %s: %v", day.Format("2006-01-02"), err)
		}
		condition := ml.DailyCondition{
			UserID:        userID,
			SummaryDate:   day,
			ConditionCode: "kondisi_baik",
		}
		if err := db.Create(&condition).Error; err != nil {
			t.Fatalf("seed condition %s: %v", day.Format("2006-01-02"), err)
		}
	}
}
