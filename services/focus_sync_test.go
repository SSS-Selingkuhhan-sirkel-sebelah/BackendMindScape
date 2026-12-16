package services

import (
	"strings"
	"testing"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/models/activity"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/google/uuid"
)

func TestFocusNoteEncryptionAtRestWithAAD(t *testing.T) {
	svc := NewFocusSyncService(&config.Config{
		JWTAccessSecret: strings.Repeat("kunci-rahasia-catatan-fokus-32b-", 2),
	}, nil, nil)

	userA := uuid.New()
	userB := uuid.New()
	day1 := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	plaintext := "Catatan sensitif: bab 4 sulit di bagian persamaan diferensial."

	cipher1, err := svc.encryptNote(userA, day1, plaintext)
	if err != nil {
		t.Fatalf("encryptNote: %v", err)
	}
	cipher2, err := svc.encryptNote(userA, day1, plaintext)
	if err != nil {
		t.Fatalf("encryptNote kedua: %v", err)
	}
	if cipher1 == cipher2 {
		t.Fatal("nonce acak AES-GCM harus menghasilkan ciphertext berbeda tiap penulisan")
	}
	if strings.Contains(cipher1, "diferensial") || strings.Contains(cipher1, "Catatan") {
		t.Fatalf("ciphertext tidak boleh memuat plaintext: %s", cipher1)
	}

	got, err := svc.decryptNote(userA, day1, cipher1)
	if err != nil || got != plaintext {
		t.Fatalf("decryptNote = %q, err=%v, want %q", got, err, plaintext)
	}

	// Ciphertext terikat AAD (userID + tanggal): tidak bisa ditukar ke user/tanggal lain.
	if _, err := svc.decryptNote(userB, day1, cipher1); err == nil {
		t.Fatal("decrypt dengan user berbeda harus ditolak AAD")
	}
	if _, err := svc.decryptNote(userA, day2, cipher1); err == nil {
		t.Fatal("decrypt dengan tanggal berbeda harus ditolak AAD")
	}
}

func TestMandatoryEndpointsAlwaysPopulateRequiredFields(t *testing.T) {
	loc := jakartaLocation(t)

	// 1. Focus DNA: schedule.note & schedule.blocks wajib terisi baik pagi (sebelum jam emas lewat)
	// maupun malam (setelah jam emas lewat).
	clusters := []focusDNACluster{
		{Label: ml.FocusClusterJamEmas, Hours: []int16{9, 10}, AvgFocusScore: 82, AvgFocusMinutes: 40},
		{Label: ml.FocusClusterStabil, Hours: []int16{13}, AvgFocusScore: 55, AvgFocusMinutes: 25},
		{Label: ml.FocusClusterLesu, Hours: []int16{15}, AvgFocusScore: 30, AvgFocusMinutes: 15},
	}
	morning := time.Date(2026, 12, 16, 8, 0, 0, 0, loc)
	evening := time.Date(2026, 12, 16, 21, 0, 0, 0, loc)
	for _, now := range []time.Time{morning, evening} {
		sched := buildFocusDNASchedule(clusters, 40, now, loc)
		if sched == nil || len(sched.Blocks) == 0 || strings.TrimSpace(sched.Note) == "" {
			t.Fatalf("Focus DNA schedule pada %v tidak lengkap: %+v", now, sched)
		}
	}

	// 2. Activity Rhythm: productive_window DAN distraction_window wajib terisi saat ada data aktivitas,
	// bahkan bila durasi singkat atau pindah tab 0.
	today := dateOnlyUTC(time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC))
	uid := uuid.New()
	rhythm := buildActivityRhythm(ActivityRhythmInput{
		FromDate: today.AddDate(0, 0, -6),
		ToDate:   today,
		Days:     7,
		Today:    today,
		Now:      evening,
		Hourly: []activity.Hourly{
			{UserID: uid, ActivityDate: today, Hour: 9, ActiveSeconds: 900, TabSwitchCount: 0},
			{UserID: uid, ActivityDate: today, Hour: 14, ActiveSeconds: 300, TabSwitchCount: 1},
		},
	}, loc)
	if rhythm.ProductiveWindow == nil || rhythm.DistractionWindow == nil {
		t.Fatalf("activity rhythm wajib punya productive_window & distraction_window: prod=%+v dist=%+v",
			rhythm.ProductiveWindow, rhythm.DistractionWindow)
	}
	if rhythm.DistractionWindow.StartHour != 14 {
		t.Fatalf("distraction_window = %d, want jam 14", rhythm.DistractionWindow.StartHour)
	}

	// 3. Forecast: prevention_steps[] wajib terisi dari drivers & summary.
	delta := 4.5
	drivers := []ForecastDriver{
		{Factor: "stress_score", Label: "Stres rata-rata", Direction: "naik", Value: 64, Delta: &delta},
		{Factor: "sleep_hours", Label: "Tidur rata-rata", Direction: "turun", Value: 6.0},
	}
	fcSummary := &ForecastSummary{
		AverageRisk: 0.52,
		PeakRisk:    0.65,
		PeakDate:    today.AddDate(0, 0, 3),
		Direction:   "naik",
		RiskLevel:   "sedang",
	}
	steps := buildForecastPreventionSteps(drivers, fcSummary)
	if len(steps) < 2 || steps[0].ID != "p-1" || steps[0].Title == "" || !strings.Contains(steps[0].Reason, "1,5") {
		t.Fatalf("prevention_steps tidak sesuai: %+v", steps)
	}

	// 4. Quests: action "selesai" wajib dipetakan ke status "done".
	status, ok := questStatusForAction("selesai")
	if !ok || string(status) != "done" {
		t.Fatalf("questStatusForAction(\"selesai\") = (%q, %v), want (\"done\", true)", status, ok)
	}
}
