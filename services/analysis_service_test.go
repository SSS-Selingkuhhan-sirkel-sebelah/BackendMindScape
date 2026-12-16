package services

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/ml"
)

func TestEWMAStatUpdates(t *testing.T) {
	var stat ewmaStat
	stat.add(10, 4)
	stat.add(10, 2)

	if stat.nDays != 2 || stat.nObs != 6 {
		t.Fatalf("nDays/nObs = %d/%d, want 2/6", stat.nDays, stat.nObs)
	}
	if math.Abs(stat.mean-10) > 1e-9 {
		t.Fatalf("mean = %v, want 10", stat.mean)
	}
	if stat.variance != 0 {
		t.Fatalf("variance = %v, want 0", stat.variance)
	}

	stat.add(20, 1)
	wantMean := analysisAlpha*20 + (1-analysisAlpha)*10
	if math.Abs(stat.mean-wantMean) > 1e-9 {
		t.Fatalf("mean = %v, want %v", stat.mean, wantMean)
	}
	if stat.variance <= 0 {
		t.Fatalf("variance harus > 0 setelah nilai berubah, dapat %v", stat.variance)
	}
	if stat.nDays != 3 {
		t.Fatalf("nDays = %d, want 3", stat.nDays)
	}
}

func TestStressScoreMapping(t *testing.T) {
	baseline := stressScoreFromZ(0)
	if math.Abs(baseline-35.0) > 0.2 {
		t.Fatalf("skor pada baseline = %.2f, want ~35", baseline)
	}

	low := stressScoreFromZ(-2)
	mid := stressScoreFromZ(0)
	high := stressScoreFromZ(2)
	if !(low < mid && mid < high) {
		t.Fatalf("skor stres harus monoton: %.2f %.2f %.2f", low, mid, high)
	}
	if high < 80 {
		t.Fatalf("z=2 seharusnya > 80, dapat %.2f", high)
	}
	if stressScoreFromZ(-100) > 0.01 || stressScoreFromZ(100) < 99.99 {
		t.Fatal("skor stres harus di-clamp 0..100")
	}
}

func TestFocusScoreMapping(t *testing.T) {
	if math.Abs(focusScoreFromZ(0)-50) > 1e-9 {
		t.Fatalf("fokus baseline = %v, want 50", focusScoreFromZ(0))
	}
	if got := focusScoreFromZ(-1); math.Abs(got-30) > 1e-9 {
		t.Fatalf("fokus z=-1 = %v, want 30", got)
	}
	if got := focusScoreFromZ(1); math.Abs(got-70) > 1e-9 {
		t.Fatalf("fokus z=1 = %v, want 70", got)
	}
	if focusScoreFromZ(-100) != 0 || focusScoreFromZ(100) != 100 {
		t.Fatal("skor fokus harus di-clamp 0..100")
	}
}

func TestBuildConditions(t *testing.T) {
	all := buildConditions(true, 2.0, true, 2, []float64{50, 55, 60})
	for _, want := range []string{"stres_tinggi", "fokus_drop", "kurang_tidur", "risiko_burnout_naik"} {
		if !contains(all, want) {
			t.Errorf("kondisi %q tidak ada pada %v", want, all)
		}
	}

	learning := buildConditions(false, 3.0, true, 0, []float64{50, 55, 60})
	if len(learning) != 0 {
		t.Fatalf("saat belajar baseline tidak boleh ada kondisi, dapat %v", learning)
	}

	learningSleep := buildConditions(false, 3.0, true, 2, []float64{50, 55, 60})
	if len(learningSleep) != 1 || learningSleep[0] != "kurang_tidur" {
		t.Fatalf("saat belajar baseline hanya kondisi berbasis data yang boleh muncul, dapat %v", learningSleep)
	}

	good := buildConditions(true, 0.2, false, 0, []float64{50, 50, 50})
	if len(good) != 1 || good[0] != "kondisi_baik" {
		t.Fatalf("tanpa pemicu harus kondisi_baik, dapat %v", good)
	}
}

func TestIsBurnoutDrift(t *testing.T) {
	cases := []struct {
		name    string
		history []float64
		want    bool
	}{
		{"naik tiga hari", []float64{50, 56, 61}, true},
		{"naik lalu mendatar", []float64{50, 60, 60}, true},
		{"stres tinggi bertahan", []float64{35, 98, 81}, true},
		{"naik tapi skor rendah", []float64{30, 34, 38}, false},
		{"naik terlalu kecil", []float64{50, 51, 53}, false},
		{"tidak monoton", []float64{50, 58, 57}, false},
		{"data kurang", []float64{50, 60}, false},
	}
	for _, tc := range cases {
		if got := isBurnoutDrift(tc.history); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSelectTopFactors(t *testing.T) {
	signals := []scoredSignal{
		{code: "a", label: "A", z: 1.0},
		{code: "b", label: "B", z: 3.0},
		{code: "c", label: "C", z: 2.0},
		{code: "d", label: "D", z: 0.1},
	}
	got := selectTopFactors(signals, 3)
	if len(got) != 3 || got[0].Code != "b" || got[1].Code != "c" || got[2].Code != "a" {
		t.Fatalf("urutan faktor salah: %+v", got)
	}

	negative := []scoredSignal{
		{code: "x", label: "X", z: -0.5},
		{code: "y", label: "Y", z: -2.0},
	}
	got = selectTopFactors(negative, 2)
	if len(got) != 2 || got[0].Code != "y" {
		t.Fatalf("fallback faktor harus memakai deviasi absolut terbesar: %+v", got)
	}
}

func TestUpdateShortSleep(t *testing.T) {
	sleep := func(v float64) *float64 { return &v }
	cases := []struct {
		current int
		checkin checkins.Checkin
		has     bool
		want    int
	}{
		{0, checkins.Checkin{SleepHours: sleep(5.5)}, true, 1},
		{1, checkins.Checkin{SleepHours: sleep(5.0)}, true, 2},
		{2, checkins.Checkin{SleepHours: sleep(7.0)}, true, 0},
		{2, checkins.Checkin{}, false, 0},
	}
	for _, tc := range cases {
		if got := updateShortSleep(tc.current, tc.checkin, tc.has); got != tc.want {
			t.Errorf("current=%d has=%v: got %d, want %d", tc.current, tc.has, got, tc.want)
		}
	}
}

func TestBehaviorFocusZDirection(t *testing.T) {
	run := &analysisRun{baselines: map[string]*ewmaStat{}}
	for _, spec := range focusSignals {
		run.baselines[spec.code] = &ewmaStat{set: true, nDays: 3}
	}
	setMeans(run.baselines, "typing_wpm", 55)
	setMeans(run.baselines, "error_rate", 0.04)
	setMeans(run.baselines, "pause_ms_median", 300)
	setMeans(run.baselines, "tab_leave_count", 2)
	setMeans(run.baselines, "idle_ratio", 0.12)
	setMeans(run.baselines, "scroll_velocity", 120)

	focused := map[string]float64{
		"typing_wpm": 65, "error_rate": 0.02, "pause_ms_median": 250,
		"tab_leave_count": 1, "idle_ratio": 0.08, "scroll_velocity": 100,
	}
	distracted := map[string]float64{
		"typing_wpm": 45, "error_rate": 0.10, "pause_ms_median": 500,
		"tab_leave_count": 8, "idle_ratio": 0.30, "scroll_velocity": 220,
	}

	zFocused, ok := run.behaviorFocusZ(func(code string) (float64, bool) {
		v, exists := focused[code]
		return v, exists
	})
	if !ok || zFocused <= 0 {
		t.Fatalf("kondisi fokus harus z positif, dapat %v ok=%v", zFocused, ok)
	}
	zDistracted, ok := run.behaviorFocusZ(func(code string) (float64, bool) {
		v, exists := distracted[code]
		return v, exists
	})
	if !ok || zDistracted >= 0 {
		t.Fatalf("kondisi terdistraksi harus z negatif, dapat %v ok=%v", zDistracted, ok)
	}
}

func TestAggregateDayRespectsConsentMask(t *testing.T) {
	wpm, errRate, pause := 55.0, 0.04, int32(300)
	idle, scroll := 0.12, 120.0
	window := focus.FeatureWindow{
		TypingWPM:      &wpm,
		ErrorRate:      &errRate,
		PauseMsMedian:  &pause,
		TabLeaveCount:  3,
		IdleRatio:      &idle,
		ScrollVelocity: &scroll,
	}
	run := &analysisRun{mask: consentMask{checkin: false, tab: false, idle: false, scroll: false}}
	values, _ := run.aggregateDay([]focus.FeatureWindow{window}, checkins.Checkin{}, false)

	for _, code := range []string{"typing_wpm", "error_rate", "pause_ms_median"} {
		if _, ok := values[code]; !ok {
			t.Errorf("fitur %q harus ada", code)
		}
	}
	for _, code := range []string{"tab_leave_count", "idle_ratio", "scroll_velocity", "mood"} {
		if _, ok := values[code]; ok {
			t.Errorf("fitur %q tidak boleh dipakai tanpa consent", code)
		}
	}
}

func TestResolveTargetDate(t *testing.T) {
	today := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

	got, err := resolveTargetDate("", today)
	if err != nil || !got.Equal(today) {
		t.Fatalf("tanggal default salah: %v err=%v", got, err)
	}
	got, err = resolveTargetDate("2026-12-01", today)
	if err != nil || got.Format("2006-01-02") != "2026-12-01" {
		t.Fatalf("tanggal valid gagal: %v err=%v", got, err)
	}
	if _, err := resolveTargetDate("2026-12-12", today); err == nil {
		t.Fatal("tanggal masa depan harus ditolak")
	}
	if _, err := resolveTargetDate("12-12-2026", today); err == nil {
		t.Fatal("format salah harus ditolak")
	}
}

func setMeans(stats map[string]*ewmaStat, code string, mean float64) {
	stat := stats[code]
	stat.mean = mean
	stat.variance = 0
	stat.set = true
	stat.nDays = 3
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func TestEWMAGatedIgnoresOutlierInVariance(t *testing.T) {
	var stat ewmaStat
	for i := 0; i < 10; i++ {
		stat.add(55, 4)
	}
	meanBefore := stat.mean
	varBefore := stat.variance

	// Hari menyimpang: z jauh di atas ambang gate.
	stat.addGated(34, 2, analysisAlpha, 8.0)
	if stat.variance != varBefore {
		t.Fatalf("outlier tidak boleh mengubah varians: %v -> %v", varBefore, stat.variance)
	}
	if drift := meanBefore - stat.mean; drift <= 0 || drift > 1.0 {
		t.Fatalf("mean hanya boleh bergeser sedikit, bergeser %v", drift)
	}

	// Hari normal tetap memperbarui varians.
	stat.add(56, 4)
	if stat.variance == varBefore {
		t.Fatal("nilai normal harus memperbarui varians")
	}
}

func TestBuildMainInsight(t *testing.T) {
	if got := buildMainInsight(nil, nil, nil); got.Code != "belum_ada_data" || got.Tone != "netral" {
		t.Fatalf("tanpa data = %+v", got)
	}

	learning := &ml.DailySummary{BaselineReady: false, DataDays: 5}
	got := buildMainInsight(learning, []string{"kondisi_baik"}, nil)
	if got.Code != "belajar_baseline" || !strings.Contains(got.Message, "2 hari") {
		t.Fatalf("learning = %+v", got)
	}

	stress := 96.14
	focus := 10.0
	sigma := 3.19
	summary := &ml.DailySummary{
		StressScore:    &stress,
		FocusScore:     &focus,
		DeviationSigma: &sigma,
		BaselineReady:  true,
		DataDays:       30,
		TopFactors:     json.RawMessage(`[{"code":"error_rate","label":"Error rate meningkat","value":0.11,"baseline":0.06,"deviation_sigma":4}]`),
	}
	got = buildMainInsight(summary, []string{"stres_tinggi"}, nil)
	if got.Code != "stres_tinggi" || got.Tone != "perhatian" {
		t.Fatalf("stres = %+v", got)
	}
	for _, want := range []string{"96.1", "3.19σ", "Error rate meningkat", "0.11", "0.06"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("pesan stres tidak memuat %q: %s", want, got.Message)
		}
	}

	got = buildMainInsight(summary, []string{"fokus_drop", "risiko_burnout_naik"}, nil)
	if got.Code != "risiko_burnout_naik" {
		t.Fatalf("prioritas burnout salah: %+v", got)
	}

	got = buildMainInsight(summary, []string{"kondisi_baik"}, nil)
	if got.Code != "kondisi_baik" || got.Tone != "tenang" {
		t.Fatalf("kondisi baik = %+v", got)
	}
}

func TestBuildSummaryHidesScoresBeforeBaselineReady(t *testing.T) {
	day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	sleep := 7.0
	run := &analysisRun{dataDays: 3}
	factors := []topFactor{{Code: "typing_wpm", Label: "Kecepatan mengetik turun", Value: 50, Baseline: 50, DeviationSigma: 0}}

	learning := run.buildSummary(day, map[string]float64{"sleep_hours": sleep, "mood": 3}, 35.02, 71.98, 0, factors, false)
	if learning.StressScore != nil || learning.FocusScore != nil || learning.DeviationSigma != nil {
		t.Fatalf("skor sebelum baseline siap harus null: stress=%v focus=%v sigma=%v",
			learning.StressScore, learning.FocusScore, learning.DeviationSigma)
	}
	if learning.BaselineReady || learning.DataDays != 3 {
		t.Fatalf("status baseline salah: ready=%v days=%d", learning.BaselineReady, learning.DataDays)
	}
	if string(learning.TopFactors) != "[]" {
		t.Fatalf("top_factors sebelum siap harus kosong: %s", learning.TopFactors)
	}
	if learning.SleepHours == nil || *learning.SleepHours != 7.0 || learning.MoodAvg == nil || *learning.MoodAvg != 3 {
		t.Fatalf("metrik nyata tetap harus tersimpan: sleep=%v mood=%v", learning.SleepHours, learning.MoodAvg)
	}

	ready := run.buildSummary(day, map[string]float64{"sleep_hours": sleep, "mood": 3}, 64.2, 48.6, 1.24, factors, true)
	if ready.StressScore == nil || *ready.StressScore != 64.2 || ready.FocusScore == nil || *ready.FocusScore != 48.6 {
		t.Fatalf("skor setelah baseline siap harus terisi: stress=%v focus=%v", ready.StressScore, ready.FocusScore)
	}
	if ready.DeviationSigma == nil || *ready.DeviationSigma != 1.24 || string(ready.TopFactors) == "[]" {
		t.Fatalf("deviasi/faktor setelah siap harus terisi: sigma=%v factors=%s", ready.DeviationSigma, ready.TopFactors)
	}
}

func TestBuildTrendMapsConditions(t *testing.T) {
	day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	stress := 74.2
	focus := 51.5
	points := buildTrend(
		[]ml.DailySummary{{SummaryDate: day, StressScore: &stress, FocusScore: &focus}},
		[]ml.DailyCondition{{SummaryDate: day, ConditionCode: "kondisi_baik"}},
	)
	if len(points) != 1 || points[0].Date.Format("2006-01-02") != "2026-12-11" {
		t.Fatalf("trend = %+v", points)
	}
	if len(points[0].Conditions) != 1 || points[0].Conditions[0] != "kondisi_baik" {
		t.Fatalf("kondisi trend = %+v", points[0].Conditions)
	}
	if points[0].StressScore == nil || *points[0].StressScore != stress {
		t.Fatalf("skor stres trend = %v", points[0].StressScore)
	}
}

func TestFormatMetric(t *testing.T) {
	cases := map[float64]string{
		0.0645:  "0.06",
		96.14:   "96.1",
		43.2629: "43.3",
		432.855: "433",
		130:     "130",
	}
	for input, want := range cases {
		if got := formatMetric(input); got != want {
			t.Errorf("formatMetric(%v) = %q, want %q", input, got, want)
		}
	}
}
