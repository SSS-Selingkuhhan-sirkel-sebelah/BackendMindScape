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
	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/models/quests"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/ehanz12/BackendMindScape/scheduler"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TestDemoStartAndCleanup menguji F2 end-to-end: pembuatan sesi demo,
// kelengkapan data sintetis, isolasi, dan pembersihan akun kedaluwarsa.
func TestDemoStartAndCleanup(t *testing.T) {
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
		JWTAccessSecret:       strings.Repeat("integration-demo-secret-", 2),
		JWTAccessTTL:          15 * time.Minute,
		JWTRefreshTTL:         24 * time.Hour,
		CookieSecure:          false,
		CookieSameSite:        "lax",
		BcryptCost:            10,
		GlobalRateLimitPerMin: 10000,
		AuthRateLimitPerMin:   10000,
		DemoRateLimitPerMin:   10000,
		DemoTTL:               24 * time.Hour,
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

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	client := newTestClient(app)
	resp, env := client.do(t, "POST", "/api/v1/demo/start", map[string]any{
		"timezone": "Asia/Jakarta",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("demo start status = %d body=%s", resp.StatusCode, env.raw)
	}
	if strings.Contains(env.raw, "password_hash") || strings.Contains(env.raw, "ms_at") {
		t.Fatal("response demo membocorkan hash/token")
	}

	var body dto.DemoStartResponse
	env.into(t, &body)
	if !body.User.IsDemo {
		t.Fatal("user demo harus is_demo=true")
	}
	if body.User.Email != "" {
		t.Fatalf("user demo tidak boleh punya email, dapat %q", body.User.Email)
	}
	if !body.Demo.Synthetic || !strings.Contains(strings.ToLower(body.Demo.Notice), "sintetis") {
		t.Fatalf("demo harus jelas menyatakan data sintetis: %+v", body.Demo)
	}
	if body.Demo.Days != 30 || body.Demo.Checkins != 30 || body.Demo.DailySummaries != 30 {
		t.Fatalf("statistik demo tidak sesuai: %+v", body.Demo)
	}
	if body.Demo.FeatureWindows < 116 || body.Demo.FeatureWindows > 120 {
		t.Fatalf("feature windows = %d, want 116..120", body.Demo.FeatureWindows)
	}
	if body.Demo.FeatureBaselines != 6 || body.Demo.FocusClusters != 3 ||
		body.Demo.Forecasts != 7 || body.Demo.QuestLogs == 0 || body.Demo.Consents != 7 {
		t.Fatalf("data ML/intervensi demo tidak lengkap: %+v", body.Demo)
	}
	if !body.Demo.BaselineReady || body.Demo.LatestStressScore <= 50 {
		t.Fatalf("baseline demo harus siap dengan tren stres: %+v", body.Demo)
	}
	if len(body.Demo.Episodes) != 2 {
		t.Fatalf("known episodes = %d, want 2", len(body.Demo.Episodes))
	}
	if client.cookies["ms_at"] == "" || client.cookies["ms_rt"] == "" {
		t.Fatal("cookie sesi demo tidak diset")
	}

	demoID, err := uuid.Parse(body.User.ID)
	if err != nil {
		t.Fatalf("user id demo tidak valid: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE id = ?", demoID).Error
	})

	// Sesi demo dapat memakai endpoint terproteksi.
	resp, env = client.do(t, "GET", "/api/v1/me", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me dengan sesi demo status = %d body=%s", resp.StatusCode, env.raw)
	}

	// Verifikasi isi database untuk user demo tersebut.
	assertCount(t, db, &checkins.Checkin{}, demoID, 30, "checkins")
	assertCount(t, db, &focus.FeatureWindow{}, demoID, int64(body.Demo.FeatureWindows), "feature windows")
	assertCount(t, db, &ml.DailySummary{}, demoID, 30, "daily summaries")
	assertCount(t, db, &ml.FeatureBaseline{}, demoID, 6, "feature baselines")
	assertCount(t, db, &ml.FocusCluster{}, demoID, 3, "focus clusters")
	assertCount(t, db, &ml.Forecast{}, demoID, 7, "forecasts")
	assertCount(t, db, &quests.QuestLog{}, demoID, int64(body.Demo.QuestLogs), "quest logs")
	assertCount(t, db, &users.Consent{}, demoID, 7, "consents")

	var latest ml.DailySummary
	if err := db.Where("user_id = ?", demoID).Order("summary_date DESC").First(&latest).Error; err != nil {
		t.Fatalf("ambil summary terakhir: %v", err)
	}
	if latest.StressScore == nil || *latest.StressScore <= 50 || !latest.BaselineReady {
		t.Fatalf("summary terakhir tidak menunjukkan baseline siap + stres tinggi: %+v", latest)
	}
	var factors []map[string]any
	if err := json.Unmarshal(latest.TopFactors, &factors); err != nil || len(factors) == 0 {
		t.Fatalf("top_factors demo tidak valid: %s", latest.TopFactors)
	}

	var conditions []string
	if err := db.Raw(`SELECT DISTINCT condition_code FROM daily_conditions WHERE user_id = ?`, demoID).
		Scan(&conditions).Error; err != nil {
		t.Fatalf("ambil daily conditions: %v", err)
	}
	condSet := map[string]bool{}
	for _, c := range conditions {
		condSet[c] = true
	}
	for _, want := range []string{"stres_tinggi", "risiko_burnout_naik"} {
		if !condSet[want] {
			t.Errorf("kondisi %q tidak tersimpan", want)
		}
	}

	var maxQuestsPerDay int
	if err := db.Raw(`
		SELECT COALESCE(MAX(c), 0)
		FROM (SELECT count(*) c FROM quest_log WHERE user_id = ? GROUP BY issued_date) x`,
		demoID).Scan(&maxQuestsPerDay).Error; err != nil {
		t.Fatalf("hitung quest per hari: %v", err)
	}
	if maxQuestsPerDay > 3 {
		t.Fatalf("maksimal quest per hari = %d, want <= 3", maxQuestsPerDay)
	}

	// Siapkan akun demo kedua (aktif) dan user asli untuk uji cleanup.
	activeClient := newTestClient(app)
	resp, env = activeClient.do(t, "POST", "/api/v1/demo/start", nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("demo start tanpa body status = %d body=%s", resp.StatusCode, env.raw)
	}
	var second dto.DemoStartResponse
	env.into(t, &second)
	activeID, _ := uuid.Parse(second.User.ID)
	t.Cleanup(func() { _ = db.Exec("DELETE FROM users WHERE id = ?", activeID).Error })

	realClient := newTestClient(app)
	realEmail := fmt.Sprintf("itest-%d-real@example.com", time.Now().UnixNano())
	resp, env = realClient.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email": realEmail, "password": "rahasia12345", "display_name": "Real User",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register user asli status = %d body=%s", resp.StatusCode, env.raw)
	}
	var realBody struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	env.into(t, &realBody)
	realID, _ := uuid.Parse(realBody.User.ID)
	t.Cleanup(func() { _ = db.Exec("DELETE FROM users WHERE id = ?", realID).Error })

	// Kedaluwarsakan demo pertama lalu jalankan cleanup.
	if err := db.Exec("UPDATE users SET demo_expires_at = ? WHERE id = ?",
		time.Now().UTC().Add(-time.Hour), demoID).Error; err != nil {
		t.Fatalf("expire demo: %v", err)
	}
	removed, err := scheduler.CleanupExpiredDemos(ctx, db)
	if err != nil {
		t.Fatalf("CleanupExpiredDemos: %v", err)
	}
	if removed < 1 {
		t.Fatalf("cleanup removed = %d, want >= 1", removed)
	}

	if userExists(t, db, demoID) {
		t.Fatal("akun demo kedaluwarsa masih ada setelah cleanup")
	}
	if !userExists(t, db, activeID) {
		t.Fatal("akun demo aktif ikut terhapus")
	}
	if !userExists(t, db, realID) {
		t.Fatal("akun user asli ikut terhapus")
	}

	// User asli tetap bisa memakai sesinya.
	resp, _ = realClient.do(t, "GET", "/api/v1/me", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me user asli setelah cleanup status = %d, want 200", resp.StatusCode)
	}
}

func assertCount(t *testing.T, db *gorm.DB, model any, userID uuid.UUID, want int64, label string) {
	t.Helper()
	var got int64
	if err := db.Model(model).Where("user_id = ?", userID).Count(&got).Error; err != nil {
		t.Fatalf("hitung %s: %v", label, err)
	}
	if got != want {
		t.Fatalf("%s = %d, want %d", label, got, want)
	}
}

func userExists(t *testing.T, db *gorm.DB, id uuid.UUID) bool {
	t.Helper()
	var count int64
	if err := db.Model(&users.User{}).Where("id = ?", id).Count(&count).Error; err != nil {
		t.Fatalf("cek user %s: %v", id, err)
	}
	return count > 0
}
