package seeder

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
)

func demoQuestIDs() map[string]int16 {
	return map[string]int16{
		"napas_1mnt":        1,
		"jalan_5mnt":        2,
		"mata_20_20":        3,
		"tulis_3_beban":     4,
		"geser_tugas_berat": 5,
		"layar_off_30":      6,
		"chat_orang_nyaman": 7,
		"syukur_1_hal":      8,
	}
}

func TestBuildDemoData(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	now := time.Date(2026, 12, 11, 10, 30, 0, 0, loc)
	userID := uuid.New()

	data, err := buildDemoData(userID, "Asia/Jakarta", now, 2027, demoQuestIDs())
	if err != nil {
		t.Fatalf("buildDemoData: %v", err)
	}

	if data.stats.Days != DemoDays {
		t.Errorf("Days = %d, want %d", data.stats.Days, DemoDays)
	}
	if len(data.checkins) != DemoDays {
		t.Errorf("checkins = %d, want %d", len(data.checkins), DemoDays)
	}
	if len(data.summaries) != DemoDays {
		t.Errorf("summaries = %d, want %d", len(data.summaries), DemoDays)
	}
	if len(data.windows) < DemoDays*4-4 || len(data.windows) > DemoDays*4 {
		t.Errorf("windows = %d, want antara %d dan %d", len(data.windows), DemoDays*4-4, DemoDays*4)
	}
	if len(data.baselines) != 6 {
		t.Errorf("baselines = %d, want 6", len(data.baselines))
	}
	if len(data.consents) != 6 {
		t.Errorf("consents = %d, want 6", len(data.consents))
	}
	if len(data.clusters) != 3 {
		t.Errorf("clusters = %d, want 3", len(data.clusters))
	}
	if len(data.forecasts) != 7 {
		t.Errorf("forecasts = %d, want 7", len(data.forecasts))
	}
	if len(data.questLogs) == 0 || len(data.questLogs) > 21 {
		t.Errorf("questLogs = %d, want 1..21", len(data.questLogs))
	}
	if !data.stats.BaselineReady {
		t.Error("baseline harus siap pada hari terakhir demo")
	}
	if !(data.stats.LatestStressScore > 50) {
		t.Errorf("latest stress = %.2f, want > 50 untuk tren burnout", data.stats.LatestStressScore)
	}
	if len(data.stats.Episodes) != 2 {
		t.Fatalf("episodes = %d, want 2", len(data.stats.Episodes))
	}

	// Rentang nilai harus lolos CHECK constraint database.
	for i, ci := range data.checkins {
		if ci.Mood < 1 || ci.Mood > 5 {
			t.Fatalf("checkin[%d].Mood = %d", i, ci.Mood)
		}
		if ci.Energy == nil || *ci.Energy < 1 || *ci.Energy > 5 {
			t.Fatalf("checkin[%d].Energy invalid", i)
		}
		if ci.StressSelf == nil || *ci.StressSelf < 1 || *ci.StressSelf > 5 {
			t.Fatalf("checkin[%d].StressSelf invalid", i)
		}
		if ci.SleepHours == nil || *ci.SleepHours < 0 || *ci.SleepHours > 24 {
			t.Fatalf("checkin[%d].SleepHours invalid", i)
		}
	}

	seenWindow := map[time.Time]bool{}
	for i, w := range data.windows {
		if w.HourOfDay < 0 || w.HourOfDay > 23 {
			t.Fatalf("window[%d].HourOfDay = %d", i, w.HourOfDay)
		}
		if w.ErrorRate == nil || *w.ErrorRate < 0 || *w.ErrorRate > 1 {
			t.Fatalf("window[%d].ErrorRate invalid", i)
		}
		if w.IdleRatio == nil || *w.IdleRatio < 0 || *w.IdleRatio > 1 {
			t.Fatalf("window[%d].IdleRatio invalid", i)
		}
		if seenWindow[w.WindowStart] {
			t.Fatalf("window start duplikat: %s", w.WindowStart)
		}
		seenWindow[w.WindowStart] = true
	}

	for i, s := range data.summaries {
		if s.StressScore == nil || *s.StressScore < 0 || *s.StressScore > 100 {
			t.Fatalf("summary[%d].StressScore invalid", i)
		}
		if s.FocusScore == nil || *s.FocusScore < 0 || *s.FocusScore > 100 {
			t.Fatalf("summary[%d].FocusScore invalid", i)
		}
		var factors []demoFactor
		if err := json.Unmarshal(s.TopFactors, &factors); err != nil {
			t.Fatalf("summary[%d].TopFactors bukan JSON valid: %v", i, err)
		}
		if len(factors) > 3 {
			t.Fatalf("summary[%d] punya %d faktor, maksimal 3", i, len(factors))
		}
	}

	// Episode stres dan tren burnout benar-benar ditanam.
	conditions := map[string]bool{}
	for _, c := range data.conditions {
		conditions[c.ConditionCode] = true
	}
	for _, want := range []string{"stres_tinggi", "kurang_tidur", "fokus_drop", "risiko_burnout_naik"} {
		if !conditions[want] {
			t.Errorf("kondisi %q tidak muncul di data demo", want)
		}
	}

	// Data activity harus konsisten: agregat per jam = jumlah detik aktif sesi.
	if len(data.activity) == 0 {
		t.Fatal("sesi aktivitas demo kosong")
	}
	if len(data.hourly) == 0 {
		t.Fatal("agregat aktivitas per jam kosong")
	}
	if data.stats.ActivitySessions != len(data.activity) || data.stats.ActivityHourly != len(data.hourly) {
		t.Fatalf("stats activity tidak sinkron: %+v", data.stats)
	}

	sessionSeconds := map[string]int32{}
	for _, session := range data.activity {
		if session.ActiveSeconds <= 0 {
			t.Fatalf("sesi %s punya active_seconds %d", session.ID, session.ActiveSeconds)
		}
		if session.EndedAt == nil {
			t.Fatalf("sesi demo %s harus sudah ditutup", session.ID)
		}
		if session.TabSwitchCount < 0 {
			t.Fatalf("sesi %s tab_switch_count negatif", session.ID)
		}
		if session.EndedAt.Before(session.StartedAt) {
			t.Fatalf("sesi %s berakhir sebelum mulai", session.ID)
		}
		sessionSeconds[session.SessionDate.Format("2006-01-02")] += session.ActiveSeconds
	}

	hourlySeconds := map[string]int32{}
	seenHour := map[string]bool{}
	for _, row := range data.hourly {
		if row.Hour < 0 || row.Hour > 23 {
			t.Fatalf("hourly hour = %d", row.Hour)
		}
		if row.ActiveSeconds < 0 || row.TabSwitchCount < 0 {
			t.Fatalf("hourly nilai negatif: %+v", row)
		}
		key := row.ActivityDate.Format("2006-01-02") + "#" + strconv.Itoa(int(row.Hour))
		if seenHour[key] {
			t.Fatalf("baris hourly duplikat: %s (akan melanggar primary key)", key)
		}
		seenHour[key] = true
		hourlySeconds[row.ActivityDate.Format("2006-01-02")] += row.ActiveSeconds
	}
	for date, seconds := range sessionSeconds {
		if hourlySeconds[date] != seconds {
			t.Fatalf("tanggal %s: agregat jam %d detik != sesi %d detik", date, hourlySeconds[date], seconds)
		}
	}
	for date := range hourlySeconds {
		if _, ok := sessionSeconds[date]; !ok {
			t.Fatalf("agregat tanggal %s tidak punya sesi", date)
		}
	}

	// Maksimal 3 quest per hari (aturan PRD).
	perDay := map[string]int{}
	for _, q := range data.questLogs {
		perDay[q.IssuedDate.Format("2006-01-02")]++
	}
	for date, n := range perDay {
		if n > 3 {
			t.Errorf("tanggal %s punya %d quest, maksimal 3", date, n)
		}
	}
}

func TestBuildDemoDataInvalidTimezone(t *testing.T) {
	_, err := buildDemoData(uuid.New(), "Bukan/Zona", time.Now(), 2027, nil)
	if err == nil {
		t.Fatal("timezone invalid harus menghasilkan error")
	}
}

func TestBuildDemoDataDeterministic(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Jakarta")
	now := time.Date(2026, 12, 11, 10, 30, 0, 0, loc)
	userID := uuid.New()

	first, err := buildDemoData(userID, "Asia/Jakarta", now, 2027, demoQuestIDs())
	if err != nil {
		t.Fatalf("buildDemoData: %v", err)
	}
	second, err := buildDemoData(userID, "Asia/Jakarta", now, 2027, demoQuestIDs())
	if err != nil {
		t.Fatalf("buildDemoData: %v", err)
	}

	if *first.summaries[10].StressScore != *second.summaries[10].StressScore {
		t.Fatal("seed yang sama harus menghasilkan data yang sama")
	}
}
