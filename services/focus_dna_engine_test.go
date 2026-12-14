package services

import (
	"math"
	"testing"
	"time"

	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/ml"
)

func TestFocusDNAKMeansSelectsK(t *testing.T) {
	points := [][]float64{
		{0.0}, {0.1}, {-0.1},
		{10.0}, {10.1}, {9.9},
		{20.0}, {20.1}, {19.9},
	}

	result := bestFocusDNAKMeans(points)
	if result == nil {
		t.Fatal("K-Means tidak menghasilkan klaster")
	}
	if result.K != 3 {
		t.Fatalf("k = %d, want 3 (tiga kelompok terpisah)", result.K)
	}
	if result.Silhouette < 0.7 {
		t.Fatalf("silhouette = %.3f, want >= 0.7", result.Silhouette)
	}
}

func TestFocusDNAKMeansDeterministic(t *testing.T) {
	points := [][]float64{
		{0.0, 1.0}, {0.2, 0.8}, {-0.1, 0.9},
		{5.0, 5.0}, {5.2, 4.8}, {4.9, 5.1},
	}

	first := bestFocusDNAKMeans(points)
	second := bestFocusDNAKMeans(points)
	if first == nil || second == nil {
		t.Fatal("K-Means tidak menghasilkan klaster")
	}
	if first.K != second.K || math.Abs(first.Silhouette-second.Silhouette) > 1e-9 {
		t.Fatalf("hasil tidak deterministik: %+v vs %+v", first, second)
	}
	for i := range first.Assignments {
		if first.Assignments[i] != second.Assignments[i] {
			t.Fatalf("assignment ke-%d berbeda: %d vs %d", i, first.Assignments[i], second.Assignments[i])
		}
	}
}

func TestFocusDNAConsentMaskExcludesFeatures(t *testing.T) {
	windows := focusDNAWindows(
		time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 4, 11, 0, 0, 0, time.UTC),
	)

	profiles, specs := extractFocusDNAProfiles(windows, consentMask{tab: false, idle: false, scroll: false})
	if len(profiles) == 0 || len(specs) == 0 {
		t.Fatal("profil tidak terbentuk")
	}
	for _, spec := range specs {
		switch spec.code {
		case "tab_leave_count", "idle_ratio", "scroll_velocity":
			t.Fatalf("fitur %s tidak boleh dipakai setelah consent dicabut", spec.code)
		}
	}
	for _, profile := range profiles {
		if profile.Present["tab_leave_count"] || profile.Present["idle_ratio"] || profile.Present["scroll_velocity"] {
			t.Fatalf("profil jam %d masih memuat fitur yang dicabut", profile.Hour)
		}
	}
}

func TestFocusDNAClustersLabelsAndHours(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}

	var windows []focus.FeatureWindow
	for day := 0; day < 6; day++ {
		date := time.Date(2026, 12, 1+day, 0, 0, 0, 0, loc)
		windows = append(windows,
			focusDNAWindow(date, 9, 64, 0.025, 220, 1, 0.06, 70),
			focusDNAWindow(date, 11, 61, 0.030, 240, 1, 0.08, 80),
			focusDNAWindow(date, 14, 49, 0.055, 330, 3, 0.15, 130),
			focusDNAWindow(date, 16, 36, 0.110, 520, 6, 0.28, 210),
		)
	}

	profiles, specs := extractFocusDNAProfiles(windows, consentMask{tab: true, idle: true, scroll: true})
	engine := computeFocusDNAEngine(profiles, specs)
	if engine == nil {
		t.Fatal("engine tidak menghasilkan klaster")
	}
	if engine.K < 2 || engine.K > 4 {
		t.Fatalf("k = %d, want 2..4", engine.K)
	}
	if engine.Silhouette < 0.3 {
		t.Fatalf("silhouette = %.3f, want >= 0.3", engine.Silhouette)
	}
	if engine.Clusters[0].Label != ml.FocusClusterJamEmas {
		t.Fatalf("klaster teratas = %s, want jam_emas", engine.Clusters[0].Label)
	}
	if engine.Clusters[len(engine.Clusters)-1].Label != ml.FocusClusterLesu {
		t.Fatalf("klaster terbawah = %s, want lesu", engine.Clusters[len(engine.Clusters)-1].Label)
	}

	var golden, sluggish []int16
	for _, cluster := range engine.Clusters {
		switch cluster.Label {
		case ml.FocusClusterJamEmas:
			golden = append(golden, cluster.Hours...)
		case ml.FocusClusterLesu:
			sluggish = append(sluggish, cluster.Hours...)
		}
	}
	if !hasHour(golden, 9) || !hasHour(golden, 11) {
		t.Fatalf("jam emas = %v, harus memuat 9 dan 11", golden)
	}
	if !hasHour(sluggish, 16) {
		t.Fatalf("jam lesu = %v, harus memuat 16", sluggish)
	}
	if engine.Clusters[0].AvgFocusScore <= engine.Clusters[len(engine.Clusters)-1].AvgFocusScore {
		t.Fatalf("skor fokus klaster tidak terurut: %+v", engine.Clusters)
	}
}

func TestFocusDNAEngineRejectsIdenticalProfiles(t *testing.T) {
	profiles := []focusDNAHourProfile{
		{Hour: 9, Features: map[string]float64{"typing_wpm": 50}, Present: map[string]bool{"typing_wpm": true}, Windows: 5},
		{Hour: 11, Features: map[string]float64{"typing_wpm": 50}, Present: map[string]bool{"typing_wpm": true}, Windows: 5},
		{Hour: 14, Features: map[string]float64{"typing_wpm": 50}, Present: map[string]bool{"typing_wpm": true}, Windows: 5},
	}
	specs := []focusDNAFeatureSpec{{code: "typing_wpm", weight: 1}}

	if engine := computeFocusDNAEngine(profiles, specs); engine != nil {
		t.Fatalf("profil identik tidak boleh menghasilkan klaster: %+v", engine)
	}
}

func TestFocusDNAScheduleHeavyMorning(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	now := time.Date(2026, 12, 12, 7, 0, 0, 0, loc)
	clusters := []focusDNACluster{
		{Label: ml.FocusClusterJamEmas, Hours: []int16{9, 11}, AvgFocusScore: 70},
		{Label: ml.FocusClusterStabil, Hours: []int16{14}, AvgFocusScore: 50},
		{Label: ml.FocusClusterLesu, Hours: []int16{16}, AvgFocusScore: 30},
	}

	schedule := buildFocusDNASchedule(clusters, 50, now, loc)
	if schedule == nil {
		t.Fatal("jadwal tidak terbentuk")
	}
	if schedule.ForDate.Format("2006-01-02") != now.Format("2006-01-02") {
		t.Fatalf("for_date = %s, want hari ini", schedule.ForDate.Format("2006-01-02"))
	}
	if len(schedule.Blocks) < 3 {
		t.Fatalf("blok jadwal = %d, want >= 3", len(schedule.Blocks))
	}

	heavy := schedule.Blocks[0]
	if heavy.Start != "09:00" || heavy.Difficulty != "berat" || heavy.TaskType != "deep_work" {
		t.Fatalf("blok berat salah: %+v", heavy)
	}
	if schedule.Blocks[1].Difficulty != "sedang" || schedule.Blocks[1].Start != "11:00" {
		t.Fatalf("blok sedang salah: %+v", schedule.Blocks[1])
	}
	if schedule.Blocks[2].ClusterLabel != ml.FocusClusterStabil || schedule.Blocks[2].Difficulty != "ringan" {
		t.Fatalf("blok ringan siang salah: %+v", schedule.Blocks[2])
	}
	if schedule.Rule != focusDNAScheduleRuleText {
		t.Fatalf("rule = %q", schedule.Rule)
	}
}

func TestFocusDNAScheduleRollsToTomorrow(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, loc)
	clusters := []focusDNACluster{
		{Label: ml.FocusClusterJamEmas, Hours: []int16{9, 11}, AvgFocusScore: 70},
		{Label: ml.FocusClusterStabil, Hours: []int16{14}, AvgFocusScore: 50},
		{Label: ml.FocusClusterLesu, Hours: []int16{16}, AvgFocusScore: 30},
	}

	schedule := buildFocusDNASchedule(clusters, 50, now, loc)
	if schedule == nil {
		t.Fatal("jadwal tidak terbentuk")
	}
	wantDate := now.AddDate(0, 0, 1).Format("2006-01-02")
	if schedule.ForDate.Format("2006-01-02") != wantDate {
		t.Fatalf("for_date = %s, want %s", schedule.ForDate.Format("2006-01-02"), wantDate)
	}
	if schedule.Note == "" {
		t.Fatal("catatan rollover wajib ada")
	}
	if schedule.Blocks[0].Start != "09:00" || schedule.Blocks[0].Difficulty != "berat" {
		t.Fatalf("blok berat besok salah: %+v", schedule.Blocks[0])
	}
}

func TestFocusDNAMedianSessionDuration(t *testing.T) {
	if got, ok := medianSessionDuration([]int32{60, 45, 50}); !ok || got != 50 {
		t.Fatalf("median = %d/%v, want 50/true", got, ok)
	}
	if got, ok := medianSessionDuration([]int32{10, 200}); !ok || got != 105 {
		t.Fatalf("median clamp = %d/%v, want 105/true", got, ok)
	}
	if _, ok := medianSessionDuration(nil); ok {
		t.Fatal("sesi kosong tidak boleh menghasilkan durasi")
	}
}

func TestFocusDNACountActiveDays(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	windows := focusDNAWindows(
		time.Date(2026, 12, 1, 9, 0, 0, 0, loc),
		time.Date(2026, 12, 1, 11, 0, 0, 0, loc),
		time.Date(2026, 12, 2, 9, 0, 0, 0, loc),
		time.Date(2026, 12, 4, 9, 0, 0, 0, loc),
	)
	if got := countActiveDays(windows, loc); got != 3 {
		t.Fatalf("active days = %d, want 3", got)
	}
	if got := countDistinctHours(windows); got != 2 {
		t.Fatalf("distinct hours = %d, want 2", got)
	}
}

func focusDNAWindows(starts ...time.Time) []focus.FeatureWindow {
	windows := make([]focus.FeatureWindow, 0, len(starts))
	for _, start := range starts {
		windows = append(windows, focusDNAWindow(start, start.Hour(), 50, 0.05, 300, 2, 0.12, 120))
	}
	return windows
}

func focusDNAWindow(
	date time.Time,
	hour int,
	wpm, errorRate float64,
	pause int32,
	tab int32,
	idle, scroll float64,
) focus.FeatureWindow {
	start := time.Date(date.Year(), date.Month(), date.Day(), hour, 0, 0, 0, date.Location())
	taskType := "deep_work"
	return focus.FeatureWindow{
		WindowStart:    start.UTC(),
		WindowEnd:      start.Add(5 * time.Minute).UTC(),
		HourOfDay:      int16(hour),
		TypingWPM:      &wpm,
		ErrorRate:      &errorRate,
		PauseMsMedian:  &pause,
		TabLeaveCount:  tab,
		IdleRatio:      &idle,
		ScrollVelocity: &scroll,
		TaskType:       &taskType,
	}
}

func hasHour(values []int16, want int16) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
