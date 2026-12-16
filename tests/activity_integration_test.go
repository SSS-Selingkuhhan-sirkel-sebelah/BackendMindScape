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
	"github.com/ehanz12/BackendMindScape/models/activity"
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TestActivityTrackingFlow menguji pelacakan waktu aktif web end-to-end:
// start/heartbeat/stop, lanjut di hari yang sama, agregat per jam, pemecahan
// lintas tengah malam, consent, isolasi user, dan penolakan field terlarang.
func TestActivityTrackingFlow(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL tidak diset; melewati integration test")
	}

	cfg := &config.Config{
		AppEnv:                     "test",
		DatabaseURL:                dsn,
		DBMaxOpenConns:             5,
		DBMaxIdleConns:             2,
		DBConnMaxLifetimeMin:       5,
		DBConnMaxIdleTimeMin:       2,
		JWTAccessSecret:            strings.Repeat("integration-activity-secret-", 2),
		JWTAccessTTL:               15 * time.Minute,
		JWTRefreshTTL:              24 * time.Hour,
		CookieSecure:               false,
		CookieSameSite:             "lax",
		BcryptCost:                 10,
		GlobalRateLimitPerMin:      10000,
		AuthRateLimitPerMin:        10000,
		DemoRateLimitPerMin:        10000,
		DemoTTL:                    24 * time.Hour,
		DemoCleanupInterval:        time.Hour,
		ActivityDailyTargetMinutes: 120,
		// Timeout 36 jam supaya langkah pengujian yang memundurkan heartbeat
		// tidak memicu rotasi; rotasi diuji terpisah (TestActivityHeartbeatRotation)
		// dengan timeout 30 detik.
		ActivityHeartbeatTimeout: 36 * time.Hour,
		ActivityResumeWindow:     10 * time.Minute,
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
	if err := db.Exec("DELETE FROM users WHERE email LIKE 'itest-activity-%@example.com'").Error; err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email LIKE 'itest-activity-%@example.com'").Error
	})

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}

	alice, aliceID := registerActivityUser(t, app, "alice")

	// 1. Start: sesi baru, 201, timer belum punya durasi.
	resp, env := alice.do(t, "POST", "/api/v1/activity/sessions/start", nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("start status = %d body=%s", resp.StatusCode, env.raw)
	}
	var started dto.ActivitySessionResponse
	env.into(t, &started)
	if started.SessionID == uuid.Nil || !started.Running {
		t.Fatalf("sesi awal tidak valid: %+v", started)
	}
	if started.Resumed {
		t.Fatal("start pertama tidak boleh resumed")
	}
	if started.Today.TargetMinutes != 120 {
		t.Fatalf("target_minutes = %d, want 120", started.Today.TargetMinutes)
	}
	if strings.Contains(env.raw, `"user_id"`) {
		t.Fatal("response activity tidak boleh memuat user_id")
	}

	// 2. Start kedua (refresh halaman) melanjutkan sesi yang sama.
	resp, env = alice.do(t, "POST", "/api/v1/activity/sessions/start", nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("start kedua status = %d body=%s", resp.StatusCode, env.raw)
	}
	var resumed dto.ActivitySessionResponse
	env.into(t, &resumed)
	if !resumed.Resumed || resumed.SessionID != started.SessionID {
		t.Fatalf("sesi harus dilanjutkan: %+v", resumed)
	}

	// 3. Mundurkan heartbeat 90 detik agar ada durasi nyata tanpa menunggu.
	backdateActivitySession(t, db, started.SessionID, 90*time.Second)
	resp, env = alice.do(t, "POST", "/api/v1/activity/sessions/heartbeat", map[string]any{
		"session_id":       started.SessionID.String(),
		"tab_switch_delta": 2,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("heartbeat status = %d body=%s", resp.StatusCode, env.raw)
	}
	var beat dto.ActivitySessionResponse
	env.into(t, &beat)
	if beat.Rotated {
		t.Fatal("heartbeat 90 detik tidak boleh merotasi sesi")
	}
	if beat.Today.ActiveSeconds < 85 || beat.Today.ActiveSeconds > 95 {
		t.Fatalf("active_seconds = %d, want sekitar 90", beat.Today.ActiveSeconds)
	}
	if beat.Today.TabSwitchCount != 2 {
		t.Fatalf("tab_switch_count = %d, want 2", beat.Today.TabSwitchCount)
	}
	if beat.Today.Sessions != 1 {
		t.Fatalf("sessions = %d, want 1", beat.Today.Sessions)
	}
	if beat.Today.ProgressPercent <= 0 || beat.Today.ProgressPercent >= 100 {
		t.Fatalf("progress_percent = %.1f, harus di antara 0 dan 100", beat.Today.ProgressPercent)
	}
	if beat.Today.RunningSessionID == nil || *beat.Today.RunningSessionID != started.SessionID {
		t.Fatal("running_session_id harus menunjuk sesi aktif")
	}
	if beat.Today.OpenSeconds < beat.Today.ActiveSeconds {
		t.Fatalf("open_seconds = %d tidak boleh lebih kecil dari active_seconds = %d",
			beat.Today.OpenSeconds, beat.Today.ActiveSeconds)
	}

	// Agregat per jam tersimpan pada tanggal & jam lokal yang benar.
	var hourly activity.Hourly
	nowLocal := time.Now().In(loc)
	if err := db.Where("user_id = ? AND activity_date = ? AND hour = ?",
		aliceID, time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, time.UTC),
		nowLocal.Hour()).First(&hourly).Error; err != nil {
		t.Fatalf("baris activity_hourly tidak ditemukan: %v", err)
	}
	if hourly.ActiveSeconds < 85 || hourly.ActiveSeconds > 95 {
		t.Fatalf("hourly active_seconds = %d, want sekitar 90", hourly.ActiveSeconds)
	}
	if hourly.TabSwitchCount != 2 {
		t.Fatalf("hourly tab_switch_count = %d, want 2", hourly.TabSwitchCount)
	}

	// 4. Heartbeat kedua menambah durasi (akumulatif, bukan overwrite).
	backdateActivitySession(t, db, started.SessionID, 60*time.Second)
	resp, env = alice.do(t, "POST", "/api/v1/activity/sessions/heartbeat", map[string]any{
		"session_id": started.SessionID.String(),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("heartbeat kedua status = %d body=%s", resp.StatusCode, env.raw)
	}
	var secondBeat dto.ActivitySessionResponse
	env.into(t, &secondBeat)
	if secondBeat.Today.ActiveSeconds < 145 {
		t.Fatalf("active_seconds = %d, heartbeat kedua harus menambah durasi", secondBeat.Today.ActiveSeconds)
	}

	// 5. Delta pindah tab di luar batas ditolak.
	resp, env = alice.do(t, "POST", "/api/v1/activity/sessions/heartbeat", map[string]any{
		"session_id":       started.SessionID.String(),
		"tab_switch_delta": -3,
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("delta negatif status = %d body=%s", resp.StatusCode, env.raw)
	}

	// 6. Field mentah ditolak parser ketat.
	resp, env = alice.do(t, "POST", "/api/v1/activity/sessions/heartbeat", map[string]any{
		"session_id": started.SessionID.String(),
		"url":        "https://rahasia.example.com",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("field url status = %d body=%s", resp.StatusCode, env.raw)
	}
	var fieldErr struct {
		Code    string            `json:"code"`
		Details map[string]string `json:"details"`
	}
	env.errorInto(t, &fieldErr)
	if fieldErr.Code != "VALIDATION_ERROR" || fieldErr.Details["field"] != "url" {
		t.Fatalf("error field tidak sesuai: %+v", fieldErr)
	}

	// 7. Sesi milik user lain tidak boleh diakses.
	bob, _ := registerActivityUser(t, app, "bob")
	resp, env = bob.do(t, "POST", "/api/v1/activity/sessions/heartbeat", map[string]any{
		"session_id": started.SessionID.String(),
	})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("sesi user lain status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = bob.do(t, "GET", "/api/v1/activity/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("today bob status = %d body=%s", resp.StatusCode, env.raw)
	}
	var bobToday dto.ActivityTodayResponse
	env.into(t, &bobToday)
	if bobToday.ActiveSeconds != 0 || bobToday.Sessions != 0 {
		t.Fatalf("data alice bocor ke bob: %+v", bobToday)
	}

	// 8. Stop menutup sesi dan menyimpan rekor sesi tanpa gangguan.
	resp, env = alice.do(t, "POST", "/api/v1/activity/sessions/stop", map[string]any{
		"session_id": started.SessionID.String(),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stop status = %d body=%s", resp.StatusCode, env.raw)
	}
	var stopped dto.ActivitySessionResponse
	env.into(t, &stopped)
	if stopped.Running {
		t.Fatal("sesi harus berhenti setelah stop")
	}
	if stopped.Today.RunningSessionID != nil {
		t.Fatal("running_session_id harus kosong setelah stop")
	}

	// Stop ulang bersifat idempoten.
	resp, env = alice.do(t, "POST", "/api/v1/activity/sessions/stop", map[string]any{
		"session_id": started.SessionID.String(),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stop ulang status = %d body=%s", resp.StatusCode, env.raw)
	}

	// Sesi dengan 2 pindah tab bukan rekor "tanpa gangguan".
	resp, env = alice.do(t, "GET", "/api/v1/activity/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("today status = %d body=%s", resp.StatusCode, env.raw)
	}
	var todayBody dto.ActivityTodayResponse
	env.into(t, &todayBody)
	if todayBody.LongestUndistractedSession != nil {
		t.Fatalf("sesi dengan pindah tab tidak boleh jadi rekor: %+v", todayBody.LongestUndistractedSession)
	}

	// 9. Ritme: 24 jam, status mengumpulkan data, window provisional.
	resp, env = alice.do(t, "GET", "/api/v1/activity/rhythm?days=7", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rhythm status = %d body=%s", resp.StatusCode, env.raw)
	}
	var rhythm dto.ActivityRhythmResponse
	env.into(t, &rhythm)
	if len(rhythm.Hours) != 24 {
		t.Fatalf("hours = %d, want 24", len(rhythm.Hours))
	}
	if rhythm.Status != "mengumpulkan_data" || !rhythm.Provisional {
		t.Fatalf("status = %q provisional=%v, want mengumpulkan_data/provisional", rhythm.Status, rhythm.Provisional)
	}
	if rhythm.DaysWithData != 1 || rhythm.DaysNeeded != 6 {
		t.Fatalf("days_with_data=%d days_needed=%d, want 1/6", rhythm.DaysWithData, rhythm.DaysNeeded)
	}
	if rhythm.ProductiveWindow == nil {
		t.Fatal("window produktif harus ada walau masih provisional")
	}
	if !rhythm.ProductiveWindow.Provisional {
		t.Fatal("window produktif pada data kurang harus provisional")
	}
	if rhythm.Disclaimer == "" || rhythm.Explainer.Note == "" {
		t.Fatal("disclaimer/explainer kosong")
	}
	if len(rhythm.Explainer.Zones) != 4 || rhythm.Explainer.Weights["durasi_aktif"] != 40 {
		t.Fatalf("explainer tidak lengkap: %+v", rhythm.Explainer)
	}
	if strings.Contains(env.raw, `"user_id"`) {
		t.Fatal("response rhythm tidak boleh memuat user_id")
	}

	// 10. Query days tidak valid ditolak.
	for _, bad := range []string{"0", "31", "abc"} {
		resp, env = alice.do(t, "GET", "/api/v1/activity/rhythm?days="+bad, nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("days=%s status = %d body=%s", bad, resp.StatusCode, env.raw)
		}
	}

	// 11. Pemecahan lintas tengah malam: sesi dimulai 23:40 kemarin.
	carol, carolID := registerActivityUser(t, app, "carol")
	midnight := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	crossStart := midnight.Add(-20 * time.Minute) // 23:40 kemarin
	crossSession := activity.Session{
		ID:          uuid.New(),
		UserID:      carolID,
		SessionDate: time.Date(crossStart.Year(), crossStart.Month(), crossStart.Day(), 0, 0, 0, 0, time.UTC),
		StartedAt:   crossStart.UTC(),
		// Belum ada heartbeat tersimpan: seluruh interval 23:40 → sekarang
		// harus dipecah di tengah malam.
		LastSeenAt: crossStart.UTC(),
		CreatedAt:  crossStart.UTC(),
		UpdatedAt:  crossStart.UTC(),
	}
	if err := db.Create(&crossSession).Error; err != nil {
		t.Fatalf("insert sesi lintas malam: %v", err)
	}
	t.Cleanup(func() { _ = db.Exec("DELETE FROM users WHERE id = ?", carolID).Error })

	resp, env = carol.do(t, "POST", "/api/v1/activity/sessions/heartbeat", map[string]any{
		"session_id": crossSession.ID.String(),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("heartbeat lintas malam status = %d body=%s", resp.StatusCode, env.raw)
	}
	var crossBeat dto.ActivitySessionResponse
	env.into(t, &crossBeat)
	if crossBeat.SessionID == crossSession.ID {
		t.Fatalf("sesi lintas malam harus menghasilkan sesi baru untuk hari ini: %+v", crossBeat)
	}
	if crossBeat.SessionDate != nowLocal.Format("2006-01-02") {
		t.Fatalf("session_date sesi baru = %q, want %q", crossBeat.SessionDate, nowLocal.Format("2006-01-02"))
	}

	yesterdayRow := activity.Hourly{}
	if err := db.Where("user_id = ? AND activity_date = ? AND hour = ?", carolID,
		time.Date(crossStart.Year(), crossStart.Month(), crossStart.Day(), 0, 0, 0, 0, time.UTC), 23).
		First(&yesterdayRow).Error; err != nil {
		t.Fatalf("baris jam 23 kemarin tidak ditemukan: %v", err)
	}
	if yesterdayRow.ActiveSeconds != 20*60 {
		t.Fatalf("kemarin jam 23 = %d detik, want 1200", yesterdayRow.ActiveSeconds)
	}

	var oldSession activity.Session
	if err := db.First(&oldSession, "id = ?", crossSession.ID).Error; err != nil {
		t.Fatalf("baca sesi lama: %v", err)
	}
	if oldSession.EndedAt == nil {
		t.Fatal("sesi lama harus ditutup saat melewati tengah malam")
	}
	if oldSession.EndReason == nil || (*oldSession.EndReason != activity.EndReasonDayChanged &&
		*oldSession.EndReason != activity.EndReasonHeartbeatTimeout) {
		t.Fatalf("end_reason sesi lama = %v", oldSession.EndReason)
	}

	// Agregat hari ini tidak boleh mencampur tanggal kemarin.
	todayRows := make([]activity.Hourly, 0, 4)
	if err := db.Where("user_id = ? AND activity_date = ?", carolID,
		time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, time.UTC)).
		Find(&todayRows).Error; err != nil {
		t.Fatalf("baca agregat hari ini: %v", err)
	}
	activeToday := int32(0)
	for _, row := range todayRows {
		activeToday += row.ActiveSeconds
	}
	if activeToday <= 0 {
		t.Fatal("sisa interval setelah tengah malam harus tercatat di hari ini")
	}

	// 12. Demo: data aktivitas sintetis ikut dibuat dan ritme langsung siap.
	demo := newTestClient(app)
	resp, env = demo.do(t, "POST", "/api/v1/demo/start", nil)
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
	if demoStart.Demo.ActivitySessions == 0 || demoStart.Demo.ActivityHourly == 0 {
		t.Fatalf("demo tidak punya data aktivitas: %+v", demoStart.Demo)
	}

	resp, env = demo.do(t, "GET", "/api/v1/activity/rhythm?days=30", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rhythm demo status = %d body=%s", resp.StatusCode, env.raw)
	}
	var demoRhythm dto.ActivityRhythmResponse
	env.into(t, &demoRhythm)
	if demoRhythm.Status != "siap" || demoRhythm.DataLabel != "demo_sintetis" {
		t.Fatalf("status demo = %q/%q", demoRhythm.Status, demoRhythm.DataLabel)
	}
	if demoRhythm.ProductiveWindow == nil || demoRhythm.DistractionWindow == nil {
		t.Fatalf("demo harus punya window produktif dan rawan: %+v", demoRhythm)
	}
	if demoRhythm.ProductiveWindow.StartHour > 11 {
		t.Fatalf("jam produktif demo = %d, want di pagi hari (9–11)", demoRhythm.ProductiveWindow.StartHour)
	}
	if demoRhythm.DistractionWindow.StartHour < 14 {
		t.Fatalf("jam rawan demo = %d, want di sore hari (>= 14)", demoRhythm.DistractionWindow.StartHour)
	}
	if demoRhythm.Confidence != "tinggi" {
		t.Fatalf("confidence demo = %q, want tinggi", demoRhythm.Confidence)
	}

	resp, env = demo.do(t, "GET", "/api/v1/activity/today", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("today demo status = %d body=%s", resp.StatusCode, env.raw)
	}
	var demoToday dto.ActivityTodayResponse
	env.into(t, &demoToday)
	if demoToday.ActiveSeconds <= 0 || demoToday.Sessions == 0 {
		t.Fatalf("timer demo kosong: %+v", demoToday)
	}

	// 13. Tanpa auth -> 401; metode salah -> 405.
	anon := newTestClient(app)
	resp, _ = anon.do(t, "GET", "/api/v1/activity/today", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa auth status = %d, want 401", resp.StatusCode)
	}
	resp, _ = anon.do(t, "POST", "/api/v1/activity/rhythm", nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("metode salah status = %d, want 405", resp.StatusCode)
	}

	// 14. Consent tab_activity dicabut -> 403 dengan details.signal.
	resp, env = alice.do(t, "PUT", "/api/v1/consents", map[string]any{
		"signals": map[string]bool{"tab_activity": false},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke tab status = %d body=%s", resp.StatusCode, env.raw)
	}
	resp, env = alice.do(t, "POST", "/api/v1/activity/sessions/start", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("start tanpa consent status = %d body=%s", resp.StatusCode, env.raw)
	}
	var consentErr struct {
		Code    string            `json:"code"`
		Details map[string]string `json:"details"`
	}
	env.errorInto(t, &consentErr)
	if consentErr.Code != "CONSENT_REQUIRED" || consentErr.Details["signal"] != "tab_activity" {
		t.Fatalf("error consent tidak sesuai: %+v", consentErr)
	}
}

// TestActivityHeartbeatRotation memastikan jeda yang melebihi heartbeat timeout
// tidak dihitung sebagai waktu aktif: sesi lama ditutup dan sesi baru dibuat.
func TestActivityHeartbeatRotation(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL tidak diset; melewati integration test")
	}

	cfg := &config.Config{
		AppEnv:                     "test",
		DatabaseURL:                dsn,
		DBMaxOpenConns:             5,
		DBMaxIdleConns:             2,
		DBConnMaxLifetimeMin:       5,
		DBConnMaxIdleTimeMin:       2,
		JWTAccessSecret:            strings.Repeat("integration-activity-rotate-", 2),
		JWTAccessTTL:               15 * time.Minute,
		JWTRefreshTTL:              24 * time.Hour,
		CookieSecure:               false,
		CookieSameSite:             "lax",
		BcryptCost:                 10,
		GlobalRateLimitPerMin:      10000,
		AuthRateLimitPerMin:        10000,
		DemoRateLimitPerMin:        10000,
		ActivityDailyTargetMinutes: 120,
		ActivityHeartbeatTimeout:   30 * time.Second,
		ActivityResumeWindow:       10 * time.Minute,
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
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM users WHERE email LIKE 'itest-activity-rotate-%@example.com'").Error
	})
	_ = db.Exec("DELETE FROM users WHERE email LIKE 'itest-activity-rotate-%@example.com'")

	app := fiber.New(fiber.Config{ErrorHandler: handlers.ErrorHandler, DisableStartupMessage: true})
	routes.SetupRoutes(app, cfg, db)

	client := newTestClient(app)
	email := fmt.Sprintf("itest-activity-rotate-%d@example.com", time.Now().UnixNano())
	resp, env := client.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        email,
		"password":     "rahasia12345",
		"display_name": "Activity Rotate",
		"timezone":     "Asia/Jakarta",
		"consents":     map[string]bool{"typing_dynamics": true, "tab_activity": true},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register status = %d body=%s", resp.StatusCode, env.raw)
	}

	resp, env = client.do(t, "POST", "/api/v1/activity/sessions/start", nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("start status = %d body=%s", resp.StatusCode, env.raw)
	}
	var started dto.ActivitySessionResponse
	env.into(t, &started)

	// Jeda 2 menit > timeout 30 detik: hanya 30 detik yang boleh tercatat.
	backdateActivitySession(t, db, started.SessionID, 2*time.Minute)
	resp, env = client.do(t, "POST", "/api/v1/activity/sessions/heartbeat", map[string]any{
		"session_id": started.SessionID.String(),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("heartbeat status = %d body=%s", resp.StatusCode, env.raw)
	}
	var rotated dto.ActivitySessionResponse
	env.into(t, &rotated)
	if !rotated.Rotated || rotated.SessionID == started.SessionID {
		t.Fatalf("sesi harus dirotasi setelah jeda melebihi timeout: %+v", rotated)
	}
	if rotated.Today.ActiveSeconds > 35 {
		t.Fatalf("active_seconds = %d, jeda tidak boleh dihitung sebagai waktu aktif", rotated.Today.ActiveSeconds)
	}
	if rotated.Today.Sessions != 2 {
		t.Fatalf("sessions = %d, want 2 (sesi lama + sesi baru)", rotated.Today.Sessions)
	}

	// Heartbeat ke sesi lama sekarang harus 409 (sudah ditutup).
	resp, env = client.do(t, "POST", "/api/v1/activity/sessions/heartbeat", map[string]any{
		"session_id": started.SessionID.String(),
	})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("heartbeat sesi lama status = %d body=%s", resp.StatusCode, env.raw)
	}

	// Start lagi setelah sesi berjalan lama tanpa stop: sesi lama ditutup rapi
	// (sisa waktunya di-cap timeout) dan sesi baru dibuat, bukan dibiarkan
	// menggantung sehingga sesi ganda bisa terbuka.
	backdateActivitySession(t, db, rotated.SessionID, 10*time.Minute)
	resp, env = client.do(t, "POST", "/api/v1/activity/sessions/start", nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("start ulang status = %d body=%s", resp.StatusCode, env.raw)
	}
	var restarted dto.ActivitySessionResponse
	env.into(t, &restarted)
	if restarted.Resumed || restarted.SessionID == rotated.SessionID {
		t.Fatalf("sesi lama di luar resume window harus diganti: %+v", restarted)
	}

	var openCount int64
	if err := db.Model(&activity.Session{}).
		Where("user_id = (SELECT user_id FROM activity_sessions WHERE id = ?) AND ended_at IS NULL", rotated.SessionID).
		Count(&openCount).Error; err != nil {
		t.Fatalf("hitung sesi terbuka: %v", err)
	}
	if openCount != 1 {
		t.Fatalf("sesi terbuka = %d, want tepat 1", openCount)
	}

	var previous activity.Session
	if err := db.First(&previous, "id = ?", rotated.SessionID).Error; err != nil {
		t.Fatalf("baca sesi sebelumnya: %v", err)
	}
	if previous.EndedAt == nil {
		t.Fatal("sesi yang ditinggalkan harus ditutup saat start berikutnya")
	}
	if previous.ActiveSeconds > int32((10*time.Minute+35*time.Second)/time.Second) {
		t.Fatalf("active_seconds sesi lama = %d, sisa waktu harus di-cap timeout", previous.ActiveSeconds)
	}
}

// registerActivityUser mendaftarkan user dengan consent yang dibutuhkan fitur.
func registerActivityUser(t *testing.T, app *fiber.App, suffix string) (*testClient, uuid.UUID) {
	t.Helper()

	client := newTestClient(app)
	email := fmt.Sprintf("itest-activity-%d-%s@example.com", time.Now().UnixNano(), suffix)
	resp, env := client.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email":        email,
		"password":     "rahasia12345",
		"display_name": "Activity " + suffix,
		"timezone":     "Asia/Jakarta",
		"consents": map[string]bool{
			"typing_dynamics": true,
			"tab_activity":    true,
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

// backdateActivitySession memundurkan started_at/last_seen_at sesi agar
// durasi aktivitas dapat diuji tanpa menunggu waktu nyata.
func backdateActivitySession(t *testing.T, db *gorm.DB, sessionID uuid.UUID, delta time.Duration) {
	t.Helper()
	var row activity.Session
	if err := db.First(&row, "id = ?", sessionID).Error; err != nil {
		t.Fatalf("baca sesi %s: %v", sessionID, err)
	}
	now := time.Now().UTC()
	newLastSeen := now.Add(-delta)
	newStarted := row.StartedAt
	if newLastSeen.Sub(newStarted) < delta {
		newStarted = newLastSeen
	}
	if err := db.Model(&activity.Session{}).Where("id = ?", sessionID).Updates(map[string]any{
		"started_at":   newStarted,
		"last_seen_at": newLastSeen,
	}).Error; err != nil {
		t.Fatalf("mundurkan sesi %s: %v", sessionID, err)
	}
}
