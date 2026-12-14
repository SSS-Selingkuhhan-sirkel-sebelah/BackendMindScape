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
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/handlers"
	"github.com/ehanz12/BackendMindScape/models/coach"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TestSafetyFlow menguji F8 end-to-end: tombol bantuan manual, pemicu mood
// streak + p90 personal, kata kunci pada check-in dan chat, acknowledge,
// isolasi event, ketersediaan tanpa consent, serta status HTTP.
func TestSafetyFlow(t *testing.T) {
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
		JWTAccessSecret:       strings.Repeat("integration-safety-secret-", 2),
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
	if err := db.Exec("DELETE FROM users WHERE email LIKE 'itest-safety-%@example.com'").Error; err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email LIKE 'itest-safety-%@example.com'").Error
	})

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	// User utama punya consent check-in, typing, dan coach.
	main, mainID := registerSafetyUser(t, app, "main", map[string]bool{
		"checkin_data":    true,
		"typing_dynamics": true,
		"coach_llm":       true,
	})

	// 1. Tanpa data: status tidak aktif, tetapi layar bantuan selalu tersedia.
	resp, env := main.do(t, "GET", "/api/v1/safety/status", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("safety status awal = %d body=%s", resp.StatusCode, env.raw)
	}
	if strings.Contains(env.raw, `"user_id"`) || strings.Contains(env.raw, `"matched_rule"`) {
		t.Fatalf("response safety membocorkan data internal: %s", env.raw)
	}
	var status dto.SafetyStatusResponse
	env.into(t, &status)
	if status.Active || status.PausedQuests {
		t.Fatalf("status awal tidak boleh aktif: %+v", status)
	}
	if len(status.Help.Resources) == 0 || !status.Help.BypassLLM {
		t.Fatalf("layar bantuan wajib tersedia dan melewati LLM: %+v", status.Help)
	}
	if status.Disclaimer == "" {
		t.Fatal("disclaimer wajib ada")
	}

	// Klien tidak bisa memaksa pemicu mood_streak tanpa data yang mendukung.
	resp, env = main.do(t, "POST", "/api/v1/safety/help", map[string]any{"trigger": "mood_streak"})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("mood_streak tanpa data = %d body=%s", resp.StatusCode, env.raw)
	}

	// 2. Tombol "Saya butuh bantuan" membuat event manual sekali.
	resp, env = main.do(t, "POST", "/api/v1/safety/help", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("manual help status = %d body=%s", resp.StatusCode, env.raw)
	}
	var manual dto.SafetyStatusResponse
	env.into(t, &manual)
	if !manual.Active || !manual.PausedQuests || manual.Trigger == nil || *manual.Trigger != "manual_button" {
		t.Fatalf("manual help tidak mengaktifkan safety: %+v", manual)
	}
	if manual.EventID == nil {
		t.Fatal("manual help harus mengembalikan event_id")
	}
	if n := countSafetyEvents(t, db, mainID, coach.SafetyTriggerManualButton); n != 1 {
		t.Fatalf("manual event = %d, want 1", n)
	}
	manualEventID := *manual.EventID

	// 3. Acknowledge menghentikan pause quests.
	resp, env = main.do(t, "POST", "/api/v1/safety/events/"+manualEventID+"/acknowledge", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ack status = %d body=%s", resp.StatusCode, env.raw)
	}
	var ack dto.SafetyAckResponse
	env.into(t, &ack)
	if ack.EventID != manualEventID || ack.Active || ack.PausedQuests || ack.AcknowledgedAt.IsZero() {
		t.Fatalf("ack tidak sesuai: %+v", ack)
	}

	resp, env = main.do(t, "GET", "/api/v1/safety/status", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status setelah ack = %d body=%s", resp.StatusCode, env.raw)
	}
	env.into(t, &status)
	if status.Active {
		t.Fatalf("status harus tidak aktif setelah ack: %+v", status)
	}

	// 4. Mood rendah 3 hari + stres di atas p90 personal.
	insertSafetySummaries(t, db, mainID)
	today := safetyLocalToday(t)
	for i := 3; i >= 0; i-- {
		mood := int16(2)
		if i == 0 {
			mood = 1
		}
		date := today.AddDate(0, 0, -i)
		resp, env = main.do(t, "POST", "/api/v1/checkins", map[string]any{
			"checkin_date": date.Format("2006-01-02"),
			"mood":         mood,
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("checkin mood hari -%d = %d body=%s", i, resp.StatusCode, env.raw)
		}
		if i == 0 {
			var checkin dto.CheckinResponse
			env.into(t, &checkin)
			if checkin.Safety == nil || !checkin.Safety.Active || checkin.Safety.Trigger == nil ||
				*checkin.Safety.Trigger != "mood_streak" {
				t.Fatalf("check-in ketiga harus memicu mood_streak: %+v", checkin.Safety)
			}
			if checkin.Safety.Evidence == nil || checkin.Safety.Evidence.ConsecutiveLowMoodDays < 3 ||
				checkin.Safety.Evidence.StressP90 == nil || checkin.Safety.Evidence.StressScore == nil {
				t.Fatalf("evidence mood streak tidak lengkap: %+v", checkin.Safety.Evidence)
			}
			if !checkin.Safety.PausedQuests {
				t.Fatal("safety aktif harus menghentikan quests")
			}
			manualEventID = *checkin.Safety.EventID
		}
	}
	if n := countSafetyEvents(t, db, mainID, coach.SafetyTriggerMoodStreak); n != 1 {
		t.Fatalf("mood_streak event = %d, want 1", n)
	}

	// Dedupe: GET berulang tidak membuat event baru.
	for i := 0; i < 2; i++ {
		resp, env = main.do(t, "GET", "/api/v1/safety/status", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status mood = %d body=%s", resp.StatusCode, env.raw)
		}
		env.into(t, &status)
		if !status.Active || status.Trigger == nil || *status.Trigger != "mood_streak" {
			t.Fatalf("status mood harus aktif: %+v", status)
		}
	}
	if n := countSafetyEvents(t, db, mainID, coach.SafetyTriggerMoodStreak); n != 1 {
		t.Fatalf("mood_streak event setelah GET berulang = %d, want 1", n)
	}

	resp, env = main.do(t, "POST", "/api/v1/safety/events/"+manualEventID+"/acknowledge", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ack mood status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = main.do(t, "GET", "/api/v1/safety/status", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status setelah ack mood = %d body=%s", resp.StatusCode, env.raw)
	}
	env.into(t, &status)
	if status.Active {
		t.Fatalf("mood event yang sudah diakui tidak boleh membuat event baru di hari yang sama: %+v", status)
	}

	// 5. Catatan check-in berisi kata kunci krisis -> event keyword tinggi,
	// tanpa teks asli di matched_rule.
	note := "Aku sudah tidak ingin hidup lagi."
	resp, env = main.do(t, "POST", "/api/v1/checkins", map[string]any{
		"mood": 4,
		"note": note,
	})
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		t.Fatalf("checkin note status = %d body=%s", resp.StatusCode, env.raw)
	}
	var noted dto.CheckinResponse
	env.into(t, &noted)
	if noted.Safety == nil || !noted.Safety.Active || noted.Safety.Trigger == nil ||
		*noted.Safety.Trigger != "keyword" || noted.Safety.Severity == nil ||
		*noted.Safety.Severity != "tinggi" {
		t.Fatalf("catatan krisis harus memicu keyword tinggi: %+v", noted.Safety)
	}
	assertSafetyEventRule(t, db, mainID, "bunuh_diri")

	// 6. Chat krisis mencatat event keyword tanpa menyimpan teks sebagai chat.
	resp, env = main.do(t, "POST", "/api/v1/coach/chat", map[string]any{
		"message": "Aku capek hidup dan tidak ada harapan.",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("coach crisis status = %d body=%s", resp.StatusCode, env.raw)
	}
	var chat dto.CoachChatResponse
	env.into(t, &chat)
	if chat.Safety == nil || chat.Safety.EventID == nil {
		t.Fatalf("chat krisis harus mengembalikan safety event_id: %+v", chat.Safety)
	}
	if n := countSafetyEvents(t, db, mainID, coach.SafetyTriggerKeyword); n < 2 {
		t.Fatalf("keyword event = %d, want >= 2", n)
	}

	// 7. User lain tidak bisa mengakui event milik main.
	other, _ := registerSafetyUser(t, app, "other", map[string]bool{})
	resp, env = other.do(t, "POST", "/api/v1/safety/events/"+*chat.Safety.EventID+"/acknowledge", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("ack event asing = %d body=%s", resp.StatusCode, env.raw)
	}

	// 8. Endpoint safety tetap tersedia tanpa consent apa pun.
	resp, env = other.do(t, "GET", "/api/v1/safety/status", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status tanpa consent = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = other.do(t, "POST", "/api/v1/safety/help", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("help tanpa consent = %d body=%s", resp.StatusCode, env.raw)
	}

	// 9. Validasi & status HTTP.
	resp, env = main.do(t, "POST", "/api/v1/safety/help", map[string]any{"trigger": "lain"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("trigger invalid = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = main.do(t, "POST", "/api/v1/safety/help", map[string]any{
		"trigger": "manual_button",
		"note":    "data terlarang",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("field asing harus ditolak = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = main.do(t, "POST", "/api/v1/safety/events/bukan-uuid/acknowledge", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("ack id invalid = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = main.do(t, "DELETE", "/api/v1/safety/status", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("metode salah = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = main.do(t, "GET", "/api/v1/safety/events/"+uuid.NewString()+"/acknowledge", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("metode salah path dinamis = %d body=%s", resp.StatusCode, env.raw)
	}
	anonymous := newTestClient(app)
	resp, env = anonymous.do(t, "GET", "/api/v1/safety/status", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa auth = %d body=%s", resp.StatusCode, env.raw)
	}
}

func registerSafetyUser(t *testing.T, app *fiber.App, suffix string, consents map[string]bool) (*testClient, uuid.UUID) {
	t.Helper()

	client := newTestClient(app)
	email := fmt.Sprintf("itest-safety-%d-%s@example.com", time.Now().UnixNano(), suffix)
	resp, env := client.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        email,
		"password":     "rahasia12345",
		"display_name": "Safety " + suffix,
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

func countSafetyEvents(t *testing.T, db *gorm.DB, userID uuid.UUID, trigger coach.SafetyTriggerType) int64 {
	t.Helper()
	var count int64
	if err := db.Model(&coach.SafetyEvent{}).
		Where("user_id = ? AND trigger_type = ?", userID, trigger).
		Count(&count).Error; err != nil {
		t.Fatalf("hitung safety event: %v", err)
	}
	return count
}

func assertSafetyEventRule(t *testing.T, db *gorm.DB, userID uuid.UUID, want string) {
	t.Helper()
	var event coach.SafetyEvent
	if err := db.Where("user_id = ? AND trigger_type = ?", userID, coach.SafetyTriggerKeyword).
		Order("help_shown_at DESC").
		First(&event).Error; err != nil {
		t.Fatalf("ambil safety event keyword: %v", err)
	}
	if event.MatchedRule == nil || *event.MatchedRule != want {
		t.Fatalf("matched_rule = %v, want %q", event.MatchedRule, want)
	}
}

func insertSafetySummaries(t *testing.T, db *gorm.DB, userID uuid.UUID) {
	t.Helper()
	today := safetyLocalToday(t)
	for i := 0; i < 30; i++ {
		stress := 20 + float64(i%5)
		if i == 0 {
			stress = 95
		}
		row := &ml.DailySummary{
			UserID:        userID,
			SummaryDate:   today.AddDate(0, 0, -i),
			StressScore:   &stress,
			BaselineReady: true,
			DataDays:      30,
			TopFactors:    json.RawMessage("[]"),
		}
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("insert summary hari -%d: %v", i, err)
		}
	}
}

func safetyLocalToday(t *testing.T) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load timezone: %v", err)
	}
	local := time.Now().In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}
