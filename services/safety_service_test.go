package services

import (
	"testing"
	"time"

	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/ehanz12/BackendMindScape/models/coach"
	"github.com/google/uuid"
)

func TestFindLowMoodStreak(t *testing.T) {
	today := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	mk := func(day int, mood int16) checkins.Checkin {
		return checkins.Checkin{CheckinDate: today.AddDate(0, 0, day), Mood: mood}
	}

	t.Run("tiga hari berakhir hari ini", func(t *testing.T) {
		rows := []checkins.Checkin{
			mk(-4, 2), mk(-3, 2), mk(-2, 1), mk(-1, 2), mk(0, 1),
		}
		dates, moods, end, ok := findLowMoodStreak(rows, today)
		if !ok {
			t.Fatal("streak seharusnya terdeteksi")
		}
		if len(dates) != 5 || len(moods) != 5 {
			t.Fatalf("panjang streak = %d/%d, want 5", len(dates), len(moods))
		}
		if !end.Equal(today) {
			t.Fatalf("end = %v, want %v", end, today)
		}
		if !dates[0].Equal(today.AddDate(0, 0, -4)) || !dates[4].Equal(today) {
			t.Fatalf("tanggal tidak kronologis: %v", dates)
		}
		if moods[0] != 2 || moods[4] != 1 {
			t.Fatalf("mood tidak sesuai: %v", moods)
		}
	})

	t.Run("berakhir kemarin", func(t *testing.T) {
		rows := []checkins.Checkin{mk(-3, 2), mk(-2, 1), mk(-1, 2)}
		dates, _, end, ok := findLowMoodStreak(rows, today)
		if !ok || len(dates) != 3 {
			t.Fatalf("streak kemarin tidak terdeteksi: ok=%v len=%d", ok, len(dates))
		}
		if !end.Equal(today.AddDate(0, 0, -1)) {
			t.Fatalf("end = %v, want kemarin", end)
		}
	})

	t.Run("mood normal memutus streak", func(t *testing.T) {
		rows := []checkins.Checkin{mk(-2, 2), mk(-1, 3), mk(0, 1)}
		if _, _, _, ok := findLowMoodStreak(rows, today); ok {
			t.Fatal("streak dengan mood 3 tidak boleh terdeteksi")
		}
	})

	t.Run("kurang dari tiga hari", func(t *testing.T) {
		rows := []checkins.Checkin{mk(-1, 2), mk(0, 1)}
		if _, _, _, ok := findLowMoodStreak(rows, today); ok {
			t.Fatal("dua hari tidak boleh memicu streak")
		}
	})
}

func TestPercentileNearestRank(t *testing.T) {
	values := []float64{70, 10, 40, 20, 60, 30, 50}
	got, ok := percentileNearestRank(values, 90)
	if !ok || got != 70 {
		t.Fatalf("p90 = %v (ok=%v), want 70", got, ok)
	}

	got, ok = percentileNearestRank([]float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, 90)
	if !ok || got != 9 {
		t.Fatalf("p90 1..10 = %v (ok=%v), want 9", got, ok)
	}

	got, ok = percentileNearestRank([]float64{5}, 90)
	if !ok || got != 5 {
		t.Fatalf("p90 satu nilai = %v (ok=%v), want 5", got, ok)
	}

	if _, ok := percentileNearestRank(nil, 90); ok {
		t.Fatal("nilai kosong harus menghasilkan ok=false")
	}
}

func TestBuildSafetyStatus(t *testing.T) {
	id := uuid.New()
	rule := safetyMoodRuleName
	event := &coach.SafetyEvent{
		ID:          id,
		TriggerType: coach.SafetyTriggerMoodStreak,
		MatchedRule: &rule,
		Severity:    coach.SafetySeverityWaspada,
		HelpShownAt: time.Now().UTC(),
	}
	evidence := &SafetyEvidence{Active: true, ConsecutiveLowMoodDays: 3}
	status := buildSafetyStatus(event, evidence, time.Now().UTC())
	if !status.Active || !status.PausedQuests {
		t.Fatal("event aktif harus menghentikan quests")
	}
	if status.EventID == nil || *status.EventID != id {
		t.Fatalf("event id tidak terbawa: %+v", status.EventID)
	}
	if status.Evidence == nil || status.Help.BypassLLM != true {
		t.Fatalf("status safety tidak lengkap: %+v", status)
	}

	idle := buildSafetyStatus(nil, nil, time.Now().UTC())
	if idle.Active || idle.PausedQuests {
		t.Fatal("tanpa event status harus tidak aktif")
	}
	if len(idle.Help.Resources) == 0 || idle.Help.Title == "" {
		t.Fatal("tombol bantuan harus selalu punya resource")
	}
}
