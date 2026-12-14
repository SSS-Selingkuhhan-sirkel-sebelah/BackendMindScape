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
	"github.com/ehanz12/BackendMindScape/models/coach"
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// TestCoachFlow menguji F7 end-to-end: insight harian dengan fallback template,
// cache per hari, chat dengan thread yang tersimpan, safety deterministik tanpa
// LLM, validasi input, isolasi thread, consent, dan status HTTP.
func TestCoachFlow(t *testing.T) {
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
		JWTAccessSecret:       strings.Repeat("integration-coach-secret-", 2),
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
		LLMProvider:           "gemini",
		LLMAPIKey:             "", // sengaja kosong: fallback deterministik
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
	if err := db.Exec("DELETE FROM users WHERE email LIKE 'itest-coach-%@example.com'").Error; err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email LIKE 'itest-coach-%@example.com'").Error
	})

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	// Demo user punya seluruh consent dan data sintetis yang siap dipakai.
	client := newTestClient(app)
	resp, env := client.do(t, "POST", "/api/v1/demo/start", map[string]any{
		"timezone": "Asia/Jakarta",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("demo start status = %d body=%s", resp.StatusCode, env.raw)
	}
	var demo dto.DemoStartResponse
	env.into(t, &demo)
	userID, err := uuid.Parse(demo.User.ID)
	if err != nil {
		t.Fatalf("user id demo tidak valid: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE id = ?", userID).Error
	})

	// 1. Insight harian memakai template deterministik saat LLM tidak tersedia.
	resp, env = client.do(t, "GET", "/api/v1/coach/insight", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("coach insight status = %d body=%s", resp.StatusCode, env.raw)
	}
	if strings.Contains(env.raw, `"user_id"`) || strings.Contains(env.raw, "password") {
		t.Fatalf("response coach membocorkan data internal: %s", env.raw)
	}
	var insight dto.CoachInsightResponse
	env.into(t, &insight)
	if insight.Insight == "" || len(insight.Saran) == 0 || len(insight.Alasan) == 0 {
		t.Fatalf("insight tidak lengkap: %+v", insight)
	}
	if !insight.FallbackUsed {
		t.Fatal("fallback_used harus true saat LLM tidak dikonfigurasi")
	}
	if insight.InputSummary.Date == "" || len(insight.InputSummary.TopFactors) > 3 {
		t.Fatalf("input_summary tidak masuk akal: %+v", insight.InputSummary)
	}
	if insight.Disclaimer == "" {
		t.Fatal("disclaimer wajib ada")
	}
	firstGenerated := insight.GeneratedAt

	// 2. GET kedua memakai cache harian, bukan baris baru.
	resp, env = client.do(t, "GET", "/api/v1/coach/insight", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("coach insight kedua status = %d body=%s", resp.StatusCode, env.raw)
	}
	var cached dto.CoachInsightResponse
	env.into(t, &cached)
	if !cached.GeneratedAt.Equal(firstGenerated) {
		t.Fatalf("insight harus dipakai ulang: %v -> %v", firstGenerated, cached.GeneratedAt)
	}
	assertCount(t, db, &coach.CoachMessage{}, userID, 1, "daily insight cache")

	// 3. Chat membuat thread baru dan menyimpan dua pesan.
	resp, env = client.do(t, "POST", "/api/v1/coach/chat", map[string]any{
		"message": "Aku merasa fokusku menurun akhir-akhir ini.",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("coach chat status = %d body=%s", resp.StatusCode, env.raw)
	}
	if strings.Contains(env.raw, `"user_id"`) {
		t.Fatalf("response chat membocorkan user_id: %s", env.raw)
	}
	var chat dto.CoachChatResponse
	env.into(t, &chat)
	if chat.ThreadID == uuid.Nil || chat.Reply == "" || len(chat.Saran) == 0 {
		t.Fatalf("chat tidak lengkap: %+v", chat)
	}
	if !chat.FallbackUsed || chat.Safety != nil {
		t.Fatalf("chat normal harus fallback tanpa safety: %+v", chat)
	}
	assertCount(t, db, &coach.CoachMessage{}, userID, 3, "insight + sepasang chat")

	// 4. Thread yang sama dipakai ulang, riwayat bertambah.
	resp, env = client.do(t, "POST", "/api/v1/coach/chat", map[string]any{
		"message":   "Langkah kecil apa yang bisa aku coba?",
		"thread_id": chat.ThreadID.String(),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chat lanjutan status = %d body=%s", resp.StatusCode, env.raw)
	}
	var followUp dto.CoachChatResponse
	env.into(t, &followUp)
	if followUp.ThreadID != chat.ThreadID {
		t.Fatalf("thread berubah: %v -> %v", chat.ThreadID, followUp.ThreadID)
	}
	assertCount(t, db, &coach.CoachMessage{}, userID, 5, "dua pasang chat")

	// 5. Pesan krisis tidak dikirim ke LLM; server mengembalikan bantuan.
	resp, env = client.do(t, "POST", "/api/v1/coach/chat", map[string]any{
		"message": "Aku sudah tidak ingin hidup lagi.",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chat krisis status = %d body=%s", resp.StatusCode, env.raw)
	}
	var crisis dto.CoachChatResponse
	env.into(t, &crisis)
	if crisis.Safety == nil || len(crisis.Safety.Resources) == 0 {
		t.Fatalf("pesan krisis harus memicu kartu bantuan: %+v", crisis)
	}
	if !strings.Contains(crisis.Reply, "119") {
		t.Fatalf("balasan krisis harus memuat kanal bantuan: %s", crisis.Reply)
	}
	if crisis.InputSummary.Date != "" || len(crisis.InputSummary.Conditions) != 0 {
		t.Fatalf("jalur krisis tidak boleh memuat ringkasan data: %+v", crisis.InputSummary)
	}
	// Teks krisis tidak boleh tersimpan sebagai riwayat chat, agar tidak
	// terkirim ke LLM pada pesan berikutnya di thread mana pun.
	assertCount(t, db, &coach.CoachMessage{}, userID, 5, "krisis tidak menambah riwayat chat")

	// 6. Validasi input.
	resp, env = client.do(t, "POST", "/api/v1/coach/chat", map[string]any{"message": ""})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("pesan kosong status = %d body=%s", resp.StatusCode, env.raw)
	}
	long := strings.Repeat("a", 1001)
	resp, env = client.do(t, "POST", "/api/v1/coach/chat", map[string]any{"message": long})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("pesan panjang status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = client.do(t, "POST", "/api/v1/coach/chat", map[string]any{
		"message":   "halo",
		"thread_id": "bukan-uuid",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("thread_id invalid status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = client.do(t, "POST", "/api/v1/coach/chat", map[string]any{
		"message": "halo",
		"user_id": userID.String(),
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("field terlarang harus ditolak: status = %d body=%s", resp.StatusCode, env.raw)
	}

	// 7. Thread milik user lain tidak bisa diakses.
	other, _ := registerCoachUser(t, app, "lain", map[string]bool{
		"typing_dynamics": true,
		"coach_llm":       true,
	})
	resp, env = other.do(t, "POST", "/api/v1/coach/chat", map[string]any{
		"message":   "Coba akses thread orang lain",
		"thread_id": chat.ThreadID.String(),
	})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("thread asing status = %d body=%s", resp.StatusCode, env.raw)
	}

	// 8. Consent coach_llm dicabut -> 403 pada kedua endpoint.
	resp, env = client.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"coach_llm": false},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke coach status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = client.do(t, "GET", "/api/v1/coach/insight", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("insight tanpa consent status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = client.do(t, "POST", "/api/v1/coach/chat", map[string]any{"message": "halo"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("chat tanpa consent status = %d body=%s", resp.StatusCode, env.raw)
	}

	// 9. Tanpa autentikasi dan metode yang salah.
	anonymous := newTestClient(app)
	resp, env = anonymous.do(t, "GET", "/api/v1/coach/insight", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa auth status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = client.do(t, "DELETE", "/api/v1/coach/insight", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("metode salah status = %d body=%s", resp.StatusCode, env.raw)
	}
}

func registerCoachUser(t *testing.T, app *fiber.App, suffix string, consents map[string]bool) (*testClient, uuid.UUID) {
	t.Helper()

	client := newTestClient(app)
	email := fmt.Sprintf("itest-coach-%d-%s@example.com", time.Now().UnixNano(), suffix)
	resp, env := client.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        email,
		"password":     "rahasia12345",
		"display_name": "Coach " + suffix,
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
