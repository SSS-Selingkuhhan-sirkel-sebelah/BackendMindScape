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
	"github.com/ehanz12/BackendMindScape/models/insights"
	"github.com/ehanz12/BackendMindScape/models/tasks"
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// TestFrontendContractAndSyncEndpoints memverifikasi seluruh kontrak yang
// diminta frontend: kelengkapan field wajib pada endpoint existing, Focus Tasks,
// Focus Notes terenkripsi + consent focus_notes, Accepted Schedule Focus DNA,
// prevention_steps pada Forecast, serta cascade delete pada /me/data.
func TestFrontendContractAndSyncEndpoints(t *testing.T) {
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
		JWTAccessSecret:       strings.Repeat("integration-fe-sync-secret-32b-", 2),
		JWTAccessTTL:          15 * time.Minute,
		JWTRefreshTTL:         24 * time.Hour,
		CookieSecure:          false,
		CookieSameSite:        "lax",
		BcryptCost:            10,
		GlobalRateLimitPerMin: 10000,
		AuthRateLimitPerMin:   10000,
		DemoRateLimitPerMin:   10000,
		CoachRateLimitPerMin:  100,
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

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	// 1. Verifikasi endpoint existing pada akun demo (status siap).
	demo := newTestClient(app)
	resp, env := demo.do(t, "POST", "/api/v1/demo/start", map[string]any{"timezone": "Asia/Jakarta"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("demo start = %d body=%s", resp.StatusCode, env.raw)
	}
	var demoResp dto.DemoStartResponse
	env.into(t, &demoResp)
	demoID, _ := uuid.Parse(demoResp.User.ID)
	t.Cleanup(func() { _ = db.Exec("DELETE FROM users WHERE id = ?", demoID).Error })

	resp, env = demo.do(t, "GET", "/api/v1/focus-dna", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("focus-dna = %d body=%s", resp.StatusCode, env.raw)
	}
	var dna dto.FocusDNAResponse
	env.into(t, &dna)
	if dna.Status != "siap" || dna.Schedule == nil || len(dna.Schedule.Blocks) == 0 ||
		strings.TrimSpace(dna.Schedule.Note) == "" || len(dna.GoldenHours) == 0 || len(dna.SluggishHours) == 0 {
		t.Fatalf("focus-dna siap belum mengisi field wajib: %+v schedule=%+v", dna, dna.Schedule)
	}

	resp, env = demo.do(t, "GET", "/api/v1/activity/rhythm?days=7", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("activity/rhythm = %d body=%s", resp.StatusCode, env.raw)
	}
	var rhythm dto.ActivityRhythmResponse
	env.into(t, &rhythm)
	if rhythm.ProductiveWindow == nil || rhythm.DistractionWindow == nil {
		t.Fatalf("activity/rhythm belum mengisi productive_window/distraction_window: %+v", rhythm)
	}

	resp, env = demo.do(t, "GET", "/api/v1/forecast", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("forecast = %d body=%s", resp.StatusCode, env.raw)
	}
	var fc dto.ForecastResponse
	env.into(t, &fc)
	if len(fc.Drivers) == 0 || fc.Summary == nil || len(fc.PreventionSteps) == 0 {
		t.Fatalf("forecast belum mengisi drivers/summary/prevention_steps: %+v", fc)
	}

	resp, env = demo.do(t, "GET", "/api/v1/quests/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("quests/today = %d body=%s", resp.StatusCode, env.raw)
	}
	var qt dto.QuestTodayResponse
	env.into(t, &qt)
	if len(qt.Quests) != 3 || qt.Quests[0].LogID == "" {
		t.Fatalf("quests/today wajib mengisi 3 quest + log_id: %+v", qt)
	}

	// Data demo sudah berisi quest `done` hari ini; pilih quest non-done untuk
	// menguji transisi pertama ke done.
	targetQuest := qt.Quests[0]
	for _, quest := range qt.Quests {
		if quest.Status != "done" {
			targetQuest = quest
			break
		}
	}
	resp, env = demo.do(t, "POST", "/api/v1/quests/"+targetQuest.LogID+"/respond", map[string]any{
		"action": "selesai",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("quests respond selesai = %d body=%s", resp.StatusCode, env.raw)
	}
	var qr dto.QuestRespondResponse
	env.into(t, &qr)
	if qr.Status != "done" {
		t.Fatalf("status quest = %q, want done", qr.Status)
	}

	// Selesai ulang harus ditolak 409 dan state tetap done di GET today.
	resp, env = demo.do(t, "POST", "/api/v1/quests/"+targetQuest.LogID+"/respond", map[string]any{
		"action": "selesai",
	})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("quests respond selesai ulang = %d body=%s, want 409", resp.StatusCode, env.raw)
	}
	var completedErr struct {
		Code string `json:"code"`
	}
	env.errorInto(t, &completedErr)
	if completedErr.Code != "QUEST_COMPLETED" {
		t.Fatalf("kode selesai ulang = %q, want QUEST_COMPLETED", completedErr.Code)
	}
	resp, env = demo.do(t, "GET", "/api/v1/quests/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("quests/today setelah selesai = %d body=%s", resp.StatusCode, env.raw)
	}
	var qtDone dto.QuestTodayResponse
	env.into(t, &qtDone)
	foundDone := false
	for _, quest := range qtDone.Quests {
		if quest.LogID == targetQuest.LogID {
			foundDone = quest.Status == "done"
			break
		}
	}
	if !foundDone {
		t.Fatalf("status quest tidak dipertahankan done: %+v", qtDone.Quests)
	}

	// 2. Akun reguler untuk uji Tasks, Notes (consent + enkripsi), Schedule, dan /me/data.
	email := fmt.Sprintf("itest-fesync-%d@example.com", time.Now().UnixNano())
	userClient := newTestClient(app)
	resp, env = userClient.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        email,
		"password":     "rahasia12345",
		"display_name": "FE Sync",
		"timezone":     "Asia/Jakarta",
		"consents": map[string]bool{
			"typing_dynamics": true,
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register = %d body=%s", resp.StatusCode, env.raw)
	}
	var reg dto.AuthResponse
	env.into(t, &reg)
	uid, _ := uuid.Parse(reg.User.ID)
	t.Cleanup(func() { _ = db.Exec("DELETE FROM users WHERE id = ?", uid).Error })

	// Focus tasks full replace per tanggal.
	resp, env = userClient.do(t, "PUT", "/api/v1/focus/tasks", map[string]any{
		"date": "2026-12-16",
		"tasks": []map[string]any{
			{"id": "uuid-client-1", "title": "Rangkum bab 4", "category": "berat", "done": false, "position": 0},
			{"id": "uuid-client-2", "title": "Review catatan", "category": "ringan", "done": true, "position": 1},
		},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put tasks = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = userClient.do(t, "GET", "/api/v1/focus/tasks?date=2026-12-16", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get tasks = %d body=%s", resp.StatusCode, env.raw)
	}
	var tasksBody dto.FocusTasksResponse
	env.into(t, &tasksBody)
	if len(tasksBody.Tasks) != 2 || tasksBody.Tasks[0].ID != "uuid-client-1" || !tasksBody.Tasks[1].Done {
		t.Fatalf("tasks tidak sesuai: %+v", tasksBody)
	}

	// Focus notes ditolak 403 sebelum consent focus_notes diaktifkan.
	resp, _ = userClient.do(t, "PUT", "/api/v1/focus/notes", map[string]any{
		"date":       "2026-12-16",
		"note":       "Catatan rahasia",
		"session_id": nil,
	})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("notes tanpa consent status = %d, want 403", resp.StatusCode)
	}

	// Aktifkan consent focus_notes lalu simpan catatan terenkripsi.
	resp, env = userClient.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"focus_notes": true},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("grant focus_notes = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = userClient.do(t, "PUT", "/api/v1/focus/notes", map[string]any{
		"date":       "2026-12-16",
		"note":       "Catatan rahasia terenkripsi",
		"session_id": nil,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put notes = %d body=%s", resp.StatusCode, env.raw)
	}
	var storedNote focus.FocusNote
	if err := db.Where("user_id = ?", uid).First(&storedNote).Error; err != nil {
		t.Fatalf("baca focus_notes db: %v", err)
	}
	if strings.Contains(storedNote.NoteCipher, "Catatan rahasia") {
		t.Fatalf("note_cipher di DB tidak boleh berupa plaintext: %s", storedNote.NoteCipher)
	}
	resp, env = userClient.do(t, "GET", "/api/v1/focus/notes?date=2026-12-16", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get notes = %d body=%s", resp.StatusCode, env.raw)
	}
	var gotNote dto.FocusNoteResponse
	env.into(t, &gotNote)
	if gotNote.Note != "Catatan rahasia terenkripsi" || gotNote.SessionID != nil {
		t.Fatalf("note hasil dekripsi salah: %+v", gotNote)
	}

	// Accepted schedule Focus DNA.
	resp, env = userClient.do(t, "PUT", "/api/v1/focus-dna/schedule", map[string]any{
		"date":           "2026-12-16",
		"accepted_slots": []string{"09:00–11:30", "14:00–15:30"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put schedule = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = userClient.do(t, "GET", "/api/v1/focus-dna/schedule?date=2026-12-16", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get schedule = %d body=%s", resp.StatusCode, env.raw)
	}
	var sched dto.FocusDNAAcceptedScheduleResponse
	env.into(t, &sched)
	if len(sched.AcceptedSlots) != 2 || sched.AcceptedSlots[0] != "09:00–11:30" {
		t.Fatalf("accepted schedule salah: %+v", sched)
	}

	// Cascade delete lewat DELETE /api/v1/me/data membersihkan tasks, notes, & schedule.
	resp, env = userClient.do(t, "DELETE", "/api/v1/me/data", map[string]any{"confirm": "HAPUS"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete data = %d body=%s", resp.StatusCode, env.raw)
	}
	assertCount(t, db, &tasks.Task{}, uid, 0, "tasks setelah hapus")
	assertCount(t, db, &focus.FocusNote{}, uid, 0, "focus_notes setelah hapus")
	assertCount(t, db, &insights.ScheduleSuggestion{}, uid, 0, "schedule_suggestions setelah hapus")
}
