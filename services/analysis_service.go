package services

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// Parameter mesin baseline. Nilainya sengaja konservatif dan dijelaskan di
// dokumentasi; ini bukan ambang klinis.
const (
	analysisMaxDays      = 366
	analysisAlpha        = 0.15
	baselineMinDays      = 7
	baselineGateSigma    = 2.0
	baselineDriftAlpha   = 0.02
	stressLogisticCenter = 0.515
	stressLogisticSlope  = 1.2
	focusPointsPerSigma  = 20.0
	stressClampSigma     = 4.0
	minSignalWeight      = 0.35
	minFocusWeight       = 0.40
	stressHighSigma      = 1.5
	focusDropSigma       = 1.0
	hourlyFocusFloor     = 5.0
	hourlyAlpha          = 0.1
	burnoutRisePoints    = 4.0
	burnoutMinScore      = 55.0
	burnoutSustainedAvg  = 60.0
	TodayTrendDays       = 14
)

// InsightDisclaimer selalu disertakan pada endpoint insight agar skor tidak
// dibaca sebagai diagnosis medis.
const InsightDisclaimer = "Bukan diagnosis medis. Insight membandingkan hari ini dengan kebiasaanmu sendiri."

// stressSignal menjelaskan satu fitur yang ikut menyusun skor stres.
// invert=true berarti nilai yang lebih rendah menandakan stres lebih tinggi.
type stressSignal struct {
	code   string
	label  string
	weight float64
	invert bool
	floor  float64
}

// focusSignal adalah fitur perilaku yang ikut menyusun skor fokus.
// invert=true berarti nilai yang lebih tinggi menandakan fokus lebih rendah.
type focusSignal struct {
	code   string
	weight float64
	floor  float64
	invert bool
}

// Urutan dan bobot awal. Total bobot stres = 1.0. Bobot ini bukan klaim
// klinis; dokumentasi menyebutnya sebagai titik awal yang dapat dikalibrasi.
var stressSignals = []stressSignal{
	{code: "typing_wpm", label: "Kecepatan mengetik turun", weight: 0.15, invert: true, floor: 1.0},
	{code: "error_rate", label: "Error rate meningkat", weight: 0.20, floor: 0.005},
	{code: "pause_ms_median", label: "Jeda mengetik lebih panjang", weight: 0.15, floor: 10.0},
	{code: "tab_leave_count", label: "Sering berpindah tab", weight: 0.12, floor: 0.5},
	{code: "idle_ratio", label: "Banyak waktu idle", weight: 0.08, floor: 0.01},
	{code: "scroll_velocity", label: "Aktivitas scroll meningkat", weight: 0.05, floor: 5.0},
	{code: "mood", label: "Suasana hati lebih rendah", weight: 0.05, invert: true, floor: 0.5},
	{code: "sleep_hours", label: "Tidur kurang", weight: 0.10, invert: true, floor: 0.5},
	{code: "stress_self", label: "Stres yang dirasakan", weight: 0.10, floor: 0.5},
}

var focusSignals = []focusSignal{
	{code: "typing_wpm", weight: 0.20, floor: 1.0},
	{code: "error_rate", weight: 0.25, floor: 0.005, invert: true},
	{code: "pause_ms_median", weight: 0.15, floor: 10.0, invert: true},
	{code: "tab_leave_count", weight: 0.20, floor: 0.5, invert: true},
	{code: "idle_ratio", weight: 0.10, floor: 0.01, invert: true},
	{code: "scroll_velocity", weight: 0.10, floor: 5.0, invert: true},
}

// RecomputeInput adalah input POST /v1/insights/recompute.
type RecomputeInput struct {
	UserID   uuid.UUID
	Timezone string
	Date     string
}

// RecomputeResult berisi ringkasan target dan baseline terbaru.
type RecomputeResult struct {
	Date          time.Time
	DaysProcessed int
	Summary       *ml.DailySummary
	Conditions    []ml.DailyCondition
	Baselines     []ml.FeatureBaseline
}

// TodayInput adalah input GET /v1/insights/today.
type TodayInput struct {
	UserID   uuid.UUID
	Timezone string
}

// TrendPoint adalah satu hari pada tren 14 hari yang ditampilkan dashboard.
type TrendPoint struct {
	Date           time.Time
	StressScore    *float64
	FocusScore     *float64
	DeviationSigma *float64
	Conditions     []string
}

// MainInsight adalah satu insight utama per layar (F5) beserta nada tampilannya.
type MainInsight struct {
	Code    string
	Title   string
	Message string
	Tone    string
}

// TodayResult adalah data dashboard hari ini beserta tren dan penjelasnya.
type TodayResult struct {
	Date       time.Time
	Summary    *ml.DailySummary
	Conditions []ml.DailyCondition
	Trend      []TrendPoint
	Insight    MainInsight
}

// AnalysisService menghitung baseline personal dan ringkasan harian.
type AnalysisService struct {
	repo     *repositories.AnalysisRepository
	consents *repositories.ConsentRepository
}

func NewAnalysisService(repo *repositories.AnalysisRepository, consents *repositories.ConsentRepository) *AnalysisService {
	return &AnalysisService{repo: repo, consents: consents}
}

// ewmaStat menyimpan mean/varians EWMA satu fitur. Nilai harian yang masuk
// adalah agregat hari itu, sehingga satu hari hanya menambah n_days sekali.
type ewmaStat struct {
	mean     float64
	variance float64
	nObs     int32
	nDays    int32
	set      bool
}

func (s *ewmaStat) add(value float64, observations int32) {
	s.addGated(value, observations, analysisAlpha, 0)
}

// addGated memperbarui baseline, tetapi hari yang menyimpang (|z| > ambang)
// hanya menggeser mean sedikit dan tidak mengubah varians. Tanpa ini, episode
// stres yang berlangsung beberapa hari akan "diserap" baseline sehingga
// penyimpangan berhenti terdeteksi.
func (s *ewmaStat) addGated(value float64, observations int32, baseAlpha, zAbs float64) {
	if observations < 1 {
		observations = 1
	}
	if !s.set {
		s.mean = value
		s.variance = 0
		s.set = true
		s.nObs += observations
		s.nDays++
		return
	}

	alpha := baseAlpha
	updateVariance := true
	if zAbs > baselineGateSigma {
		alpha = baselineDriftAlpha
		updateVariance = false
	}

	diff := value - s.mean
	s.mean = alpha*value + (1-alpha)*s.mean
	if updateVariance {
		s.variance = alpha*diff*diff + (1-alpha)*s.variance
	}
	s.nObs += observations
	s.nDays++
}

func (s *ewmaStat) stdDev(floor float64) float64 {
	if s == nil || !s.set {
		return floor
	}
	sigma := math.Sqrt(math.Max(s.variance, 0))
	if sigma < floor {
		return floor
	}
	return sigma
}

type topFactor struct {
	Code           string  `json:"code"`
	Label          string  `json:"label"`
	Value          float64 `json:"value"`
	Baseline       float64 `json:"baseline"`
	DeviationSigma float64 `json:"deviation_sigma"`
}

type scoredSignal struct {
	code  string
	label string
	value float64
	base  float64
	z     float64
}

type analysisRun struct {
	userID    uuid.UUID
	loc       *time.Location
	mask      consentMask
	baselines map[string]*ewmaStat
	hourFocus map[int16]*ewmaStat

	prevHourDrop map[int16]bool
	pendingHours map[int16]float64

	summaries    []ml.DailySummary
	conditions   map[string][]ml.DailyCondition
	baselinesOut []ml.FeatureBaseline

	recentStress   []float64
	shortSleepDays int
	dataDays       int
}

// Recompute memproses ulang seluruh data yang tersedia sampai tanggal target.
// Tanggal default adalah hari ini menurut timezone user.
func (s *AnalysisService) Recompute(ctx context.Context, in RecomputeInput) (*RecomputeResult, error) {
	loc := locationOrDefault(in.Timezone)
	today := localDate(time.Now(), loc)

	target, err := resolveTargetDate(in.Date, today)
	if err != nil {
		return nil, err
	}

	mask, err := loadConsentMask(ctx, s.consents, in.UserID)
	if err != nil {
		return nil, err
	}

	rangeStart := target.AddDate(0, 0, -(analysisMaxDays - 1))
	windowFrom := localMidnightUTC(rangeStart, loc)
	windowTo := localMidnightUTC(target.AddDate(0, 0, 1), loc)

	windows, err := s.repo.ListWindows(ctx, in.UserID, windowFrom, windowTo)
	if err != nil {
		return nil, utils.Internal(err)
	}

	var checkinRows []checkins.Checkin
	if mask.checkin {
		checkinRows, err = s.repo.ListCheckins(ctx, in.UserID, rangeStart, target)
		if err != nil {
			return nil, utils.Internal(err)
		}
	}

	windowsByDay := make(map[string][]focus.FeatureWindow)
	for _, w := range windows {
		key := localDate(w.WindowStart.In(loc), loc).Format("2006-01-02")
		windowsByDay[key] = append(windowsByDay[key], w)
	}
	checkinsByDay := make(map[string]checkins.Checkin, len(checkinRows))
	for _, c := range checkinRows {
		checkinsByDay[c.CheckinDate.Format("2006-01-02")] = c
	}

	earliest, ok := earliestDataDay(windowsByDay, checkinsByDay)
	if !ok {
		return &RecomputeResult{Date: target}, nil
	}
	if earliest.Before(rangeStart) {
		earliest = rangeStart
	}

	run := &analysisRun{
		userID:       in.UserID,
		loc:          loc,
		mask:         mask,
		baselines:    make(map[string]*ewmaStat),
		hourFocus:    make(map[int16]*ewmaStat),
		conditions:   make(map[string][]ml.DailyCondition),
		prevHourDrop: map[int16]bool{},
	}

	for day := earliest; !day.After(target); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		dayWindows := windowsByDay[key]
		checkin, hasCheckin := checkinsByDay[key]

		if len(dayWindows) == 0 && !hasCheckin {
			// Jeda data memutus aturan "dua hari berturut-turut" dan drift.
			run.prevHourDrop = map[int16]bool{}
			run.shortSleepDays = 0
			run.recentStress = nil
			continue
		}

		values, counts := run.aggregateDay(dayWindows, checkin, hasCheckin)
		if len(values) == 0 {
			continue
		}

		stressZ, stressScore, factors := run.scoreStress(values)
		focusScore := run.scoreFocus(values, stressScore)

		dropToday := run.hourlyFocusFlags(dayWindows)
		focusDrop := false
		for hour := range dropToday {
			if run.prevHourDrop[hour] {
				focusDrop = true
				break
			}
		}

		run.shortSleepDays = updateShortSleep(run.shortSleepDays, checkin, hasCheckin)
		run.dataDays++

		// Baseline diperbarui setelah skor hari ini dihitung, sehingga skor
		// tidak memakai data hari yang sedang dinilai.
		run.updateBaselines(values, counts)
		run.applyHourUpdates()
		run.prevHourDrop = dropToday

		ready := run.baselineReady()
		history := append(append([]float64{}, run.recentStress...), stressScore)
		codes := buildConditions(ready, stressZ, focusDrop, run.shortSleepDays, history)

		summary := run.buildSummary(day, values, stressScore, focusScore, stressZ, factors, ready)
		run.summaries = append(run.summaries, *summary)
		run.conditions[key] = run.conditionRows(day, codes)
		if ready {
			run.recentStress = append(run.recentStress, stressScore)
		}
	}

	run.baselinesOut = run.exportBaselines()
	if len(run.summaries) == 0 {
		return &RecomputeResult{Date: target}, nil
	}

	if err := s.repo.Save(ctx, in.UserID, run.summaries, run.baselinesOut, run.conditions); err != nil {
		return nil, utils.Internal(err)
	}

	result := &RecomputeResult{
		Date:          target,
		DaysProcessed: len(run.summaries),
		Baselines:     run.baselinesOut,
	}
	key := target.Format("2006-01-02")
	for i := range run.summaries {
		if run.summaries[i].SummaryDate.Format("2006-01-02") == key {
			summary := run.summaries[i]
			result.Summary = &summary
			result.Conditions = run.conditions[key]
			break
		}
	}
	return result, nil
}

// Today membaca ringkasan hari ini dan menyegarkannya hanya bila perlu:
// belum ada ringkasan, ada data baru setelah perhitungan terakhir, atau consent
// berubah. Dengan begitu GET dashboard tidak selalu menjalankan recompute.
func (s *AnalysisService) Today(ctx context.Context, in TodayInput) (*TodayResult, error) {
	loc := locationOrDefault(in.Timezone)
	today := localDate(time.Now(), loc)

	// Defense-in-depth: route sudah memasang middleware consent, tetapi service
	// tetap memastikan sinyal typing aktif sebelum membaca ringkasan.
	if _, err := loadConsentMask(ctx, s.consents, in.UserID); err != nil {
		return nil, err
	}

	result := &TodayResult{
		Date:       today,
		Conditions: []ml.DailyCondition{},
		Trend:      []TrendPoint{},
	}

	summary, err := s.repo.GetSummary(ctx, in.UserID, today)
	if err != nil {
		return nil, utils.Internal(err)
	}

	refresh := summary == nil
	if !refresh {
		windowFrom := localMidnightUTC(today, loc)
		windowTo := localMidnightUTC(today.AddDate(0, 0, 1), loc)
		latestData, ok, err := s.repo.LatestDataAt(ctx, in.UserID, windowFrom, windowTo, today, today, time.Now().UTC())
		if err != nil {
			return nil, utils.Internal(err)
		}
		if ok && latestData.After(summary.ComputedAt) {
			refresh = true
		}
	}
	if !refresh {
		// Perubahan consent harus segera tercermin: data yang baru dicabut tidak
		// boleh tetap terlihat lewat ringkasan lama.
		consentAt, ok, err := s.repo.LatestConsentUpdate(ctx, in.UserID)
		if err != nil {
			return nil, utils.Internal(err)
		}
		if ok && consentAt.After(summary.ComputedAt) {
			refresh = true
		}
	}

	if refresh {
		recomputed, err := s.Recompute(ctx, RecomputeInput{
			UserID:   in.UserID,
			Timezone: in.Timezone,
			Date:     today.Format("2006-01-02"),
		})
		if err != nil {
			return nil, err
		}
		summary = recomputed.Summary
		result.Conditions = recomputed.Conditions
	} else {
		conditions, err := s.repo.ListConditions(ctx, in.UserID, today, today)
		if err != nil {
			return nil, utils.Internal(err)
		}
		result.Conditions = conditions
	}
	result.Summary = summary

	trendFrom := today.AddDate(0, 0, -(TodayTrendDays - 1))
	summaries, err := s.repo.ListSummaries(ctx, in.UserID, trendFrom, today)
	if err != nil {
		return nil, utils.Internal(err)
	}
	conditionRows, err := s.repo.ListConditions(ctx, in.UserID, trendFrom, today)
	if err != nil {
		return nil, utils.Internal(err)
	}
	result.Trend = buildTrend(summaries, conditionRows)
	result.Insight = buildMainInsight(summary, conditionCodes(result.Conditions), result.Trend)

	return result, nil
}

func buildTrend(summaries []ml.DailySummary, conditions []ml.DailyCondition) []TrendPoint {
	byDate := make(map[string][]string)
	for _, row := range conditions {
		key := row.SummaryDate.Format("2006-01-02")
		byDate[key] = append(byDate[key], row.ConditionCode)
	}

	points := make([]TrendPoint, 0, len(summaries))
	for _, summary := range summaries {
		key := summary.SummaryDate.Format("2006-01-02")
		codes := byDate[key]
		if codes == nil {
			codes = []string{}
		}
		points = append(points, TrendPoint{
			Date:           summary.SummaryDate,
			StressScore:    summary.StressScore,
			FocusScore:     summary.FocusScore,
			DeviationSigma: summary.DeviationSigma,
			Conditions:     codes,
		})
	}
	return points
}

func conditionCodes(rows []ml.DailyCondition) []string {
	codes := make([]string, 0, len(rows))
	for _, row := range rows {
		codes = append(codes, row.ConditionCode)
	}
	return codes
}

// buildMainInsight memilih satu pesan utama berdasarkan kondisi hari ini.
// Semua angka berasal dari ringkasan tersimpan; tidak ada klaim diagnosis.
func buildMainInsight(summary *ml.DailySummary, codes []string, trend []TrendPoint) MainInsight {
	if summary == nil {
		return MainInsight{
			Code:    "belum_ada_data",
			Title:   "Belum ada data untuk hari ini",
			Message: "Isi check-in atau aktifkan Focus Room agar Mindscape bisa membandingkan harimu dengan baseline. Insight tidak dibuat tanpa data.",
			Tone:    "netral",
		}
	}

	if !summary.BaselineReady {
		remaining := baselineMinDays - int(summary.DataDays)
		if remaining < 1 {
			remaining = 1
		}
		return MainInsight{
			Code:  "belajar_baseline",
			Title: "Masih belajar baseline",
			Message: fmt.Sprintf(
				"Butuh %d hari data lagi sebelum perbandingan baseline bisa ditampilkan. Skor saat ini belum cukup stabil untuk disebut penyimpangan.",
				remaining,
			),
			Tone: "netral",
		}
	}

	reason := factorReason(summary)
	switch {
	case containsCondition(codes, "stres_tinggi"):
		return MainInsight{
			Code:    "stres_tinggi",
			Title:   "Stres hari ini di atas kebiasaanmu",
			Message: fmt.Sprintf("Skor stres %s dari 100%s.%s", metricText(summary.StressScore), sigmaText(summary.DeviationSigma), reason),
			Tone:    "perhatian",
		}
	case containsCondition(codes, "risiko_burnout_naik"):
		return MainInsight{
			Code:    "risiko_burnout_naik",
			Title:   "Pola stres meningkat beberapa hari terakhir",
			Message: "Skor stres cenderung naik dibanding baseline beberapa hari terakhir. Ini sinyal untuk meninjau beban kerja dan istirahat, bukan diagnosis." + reason,
			Tone:    "perhatian",
		}
	case containsCondition(codes, "fokus_drop"):
		return MainInsight{
			Code:    "fokus_drop",
			Title:   "Fokus menurun dibanding biasanya",
			Message: "Pada jam yang sama, skor fokus turun lebih dari 1σ selama dua hari berturut-turut." + reason,
			Tone:    "perhatian",
		}
	case containsCondition(codes, "kurang_tidur"):
		return MainInsight{
			Code:    "kurang_tidur",
			Title:   "Tidurmu kurang dua hari berturut-turut",
			Message: "Catatan tidur berada di bawah 6 jam selama dua hari. Kurang tidur dapat memengaruhi fokus dan suasana hati.",
			Tone:    "perhatian",
		}
	default:
		return MainInsight{
			Code:    "kondisi_baik",
			Title:   "Hari ini relatif sesuai kebiasaanmu",
			Message: fmt.Sprintf("Tidak ada penyimpangan besar dari baseline. Skor stres %s dan fokus %s dari 100.", metricText(summary.StressScore), metricText(summary.FocusScore)),
			Tone:    "tenang",
		}
	}
}

func factorReason(summary *ml.DailySummary) string {
	if summary == nil || len(summary.TopFactors) == 0 {
		return ""
	}
	var factors []topFactor
	if err := json.Unmarshal(summary.TopFactors, &factors); err != nil || len(factors) == 0 {
		return ""
	}
	top := factors[0]
	return fmt.Sprintf(
		" Faktor terbesar: %s (%s vs baseline %s).",
		top.Label, formatMetric(top.Value), formatMetric(top.Baseline),
	)
}

func containsCondition(codes []string, want string) bool {
	for _, code := range codes {
		if code == want {
			return true
		}
	}
	return false
}

func sigmaText(sigma *float64) string {
	if sigma == nil {
		return ""
	}
	return fmt.Sprintf(", sekitar %sσ di atas baseline pribadi", formatMetric(math.Abs(*sigma)))
}

func metricText(value *float64) string {
	if value == nil {
		return "belum tersedia"
	}
	return formatMetric(*value)
}

func formatMetric(value float64) string {
	switch {
	case math.Abs(value) >= 100:
		return strconv.FormatFloat(roundTo(value, 0), 'f', 0, 64)
	case math.Abs(value) >= 10:
		return strconv.FormatFloat(roundTo(value, 1), 'f', -1, 64)
	default:
		return strconv.FormatFloat(roundTo(value, 2), 'f', -1, 64)
	}
}

func (r *analysisRun) aggregateDay(
	windows []focus.FeatureWindow,
	checkin checkins.Checkin,
	hasCheckin bool,
) (map[string]float64, map[string]int32) {
	sums := make(map[string]float64)
	counts := make(map[string]int32)

	add := func(code string, value float64) {
		sums[code] += value
		counts[code]++
	}

	for _, w := range windows {
		if w.TypingWPM != nil {
			add("typing_wpm", *w.TypingWPM)
		}
		if w.ErrorRate != nil {
			add("error_rate", *w.ErrorRate)
		}
		if w.PauseMsMedian != nil {
			add("pause_ms_median", float64(*w.PauseMsMedian))
		}
		if r.mask.tab {
			add("tab_leave_count", float64(w.TabLeaveCount))
		}
		if r.mask.idle && w.IdleRatio != nil {
			add("idle_ratio", *w.IdleRatio)
		}
		if r.mask.scroll && w.ScrollVelocity != nil {
			add("scroll_velocity", *w.ScrollVelocity)
		}
	}

	if hasCheckin {
		add("mood", float64(checkin.Mood))
		if checkin.SleepHours != nil {
			add("sleep_hours", *checkin.SleepHours)
		}
		if checkin.StressSelf != nil {
			add("stress_self", float64(*checkin.StressSelf))
		}
	}

	values := make(map[string]float64, len(sums))
	for code, sum := range sums {
		if counts[code] > 0 {
			values[code] = sum / float64(counts[code])
		}
	}
	return values, counts
}

func (r *analysisRun) scoreStress(values map[string]float64) (float64, float64, []topFactor) {
	signals := make([]scoredSignal, 0, len(stressSignals))
	totalWeight := 0.0
	weighted := 0.0

	for _, spec := range stressSignals {
		value, ok := values[spec.code]
		if !ok {
			continue
		}
		stat := r.baselines[spec.code]
		if stat == nil || !stat.set || stat.nDays == 0 {
			continue
		}
		z := (value - stat.mean) / stat.stdDev(spec.floor)
		if spec.invert {
			z = -z
		}
		z = clampFloat(z, -stressClampSigma, stressClampSigma)

		weighted += z * spec.weight
		totalWeight += spec.weight
		signals = append(signals, scoredSignal{
			code:  spec.code,
			label: spec.label,
			value: value,
			base:  stat.mean,
			z:     z,
		})
	}

	stressZ := 0.0
	if totalWeight >= minSignalWeight {
		stressZ = weighted / totalWeight
	}
	return stressZ, stressScoreFromZ(stressZ), selectTopFactors(signals, 3)
}

func (r *analysisRun) scoreFocus(values map[string]float64, stressScore float64) float64 {
	z, ok := r.behaviorFocusZ(func(code string) (float64, bool) {
		v, exists := values[code]
		return v, exists
	})
	if !ok {
		return clampFloat(100-0.8*stressScore, 0, 100)
	}
	return focusScoreFromZ(z)
}

func (r *analysisRun) behaviorFocusZ(valueOf func(code string) (float64, bool)) (float64, bool) {
	weighted := 0.0
	totalWeight := 0.0
	for _, spec := range focusSignals {
		value, ok := valueOf(spec.code)
		if !ok {
			continue
		}
		stat := r.baselines[spec.code]
		if stat == nil || !stat.set || stat.nDays == 0 {
			continue
		}
		z := (value - stat.mean) / stat.stdDev(spec.floor)
		if spec.invert {
			z = -z
		}
		z = clampFloat(z, -2, 2)
		weighted += z * spec.weight
		totalWeight += spec.weight
	}
	if totalWeight < minFocusWeight {
		return 0, false
	}
	return weighted / totalWeight, true
}

// hourlyFocusFlags menghitung jam yang fokusnya turun >1 sigma dibanding
// baseline jam yang sama. Flag baru dipakai bila jam yang sama juga turun
// pada hari sebelumnya.
func (r *analysisRun) hourlyFocusFlags(windows []focus.FeatureWindow) map[int16]bool {
	scoresByHour := make(map[int16][]float64)
	for _, w := range windows {
		if w.TypingWPM == nil && w.ErrorRate == nil && w.PauseMsMedian == nil &&
			w.IdleRatio == nil && w.ScrollVelocity == nil && !r.mask.tab {
			continue
		}
		z, ok := r.windowFocusZ(w)
		if !ok {
			continue
		}
		hour := int16(w.WindowStart.In(r.loc).Hour())
		scoresByHour[hour] = append(scoresByHour[hour], focusScoreFromZ(z))
	}

	flags := make(map[int16]bool)
	updates := make(map[int16]float64, len(scoresByHour))
	for hour, scores := range scoresByHour {
		avg := meanFloat(scores)
		updates[hour] = avg

		stat := r.hourFocus[hour]
		if stat == nil || !stat.set || stat.nDays < 2 {
			continue
		}
		z := (avg - stat.mean) / stat.stdDev(hourlyFocusFloor)
		if z < -focusDropSigma {
			flags[hour] = true
		}
	}
	r.pendingHours = updates
	return flags
}

func (r *analysisRun) windowFocusZ(w focus.FeatureWindow) (float64, bool) {
	return r.behaviorFocusZ(func(code string) (float64, bool) {
		switch code {
		case "typing_wpm":
			if w.TypingWPM != nil {
				return *w.TypingWPM, true
			}
		case "error_rate":
			if w.ErrorRate != nil {
				return *w.ErrorRate, true
			}
		case "pause_ms_median":
			if w.PauseMsMedian != nil {
				return float64(*w.PauseMsMedian), true
			}
		case "tab_leave_count":
			if r.mask.tab {
				return float64(w.TabLeaveCount), true
			}
		case "idle_ratio":
			if r.mask.idle && w.IdleRatio != nil {
				return *w.IdleRatio, true
			}
		case "scroll_velocity":
			if r.mask.scroll && w.ScrollVelocity != nil {
				return *w.ScrollVelocity, true
			}
		}
		return 0, false
	})
}

func (r *analysisRun) applyHourUpdates() {
	for hour, score := range r.pendingHours {
		stat := r.hourFocus[hour]
		if stat == nil {
			stat = &ewmaStat{}
			r.hourFocus[hour] = stat
		}
		zAbs := 0.0
		if stat.set {
			zAbs = math.Abs((score - stat.mean) / stat.stdDev(hourlyFocusFloor))
		}
		stat.addGated(score, 1, hourlyAlpha, zAbs)
	}
	r.pendingHours = nil
}

func (r *analysisRun) updateBaselines(values map[string]float64, counts map[string]int32) {
	for _, spec := range stressSignals {
		value, ok := values[spec.code]
		if !ok {
			continue
		}
		stat := r.baselines[spec.code]
		if stat == nil {
			stat = &ewmaStat{}
			r.baselines[spec.code] = stat
		}
		zAbs := 0.0
		if stat.set {
			zAbs = math.Abs((value - stat.mean) / stat.stdDev(spec.floor))
		}
		stat.addGated(value, counts[spec.code], analysisAlpha, zAbs)
	}
}

func (r *analysisRun) baselineReady() bool {
	if r.dataDays < baselineMinDays {
		return false
	}
	for _, feature := range behavioralFeatures() {
		stat := r.baselines[string(feature)]
		if stat != nil && stat.nDays >= baselineMinDays {
			return true
		}
	}
	return false
}

func (r *analysisRun) buildSummary(
	day time.Time,
	values map[string]float64,
	stressScore, focusScore, deviation float64,
	factors []topFactor,
	ready bool,
) *ml.DailySummary {
	summary := &ml.DailySummary{
		UserID:        r.userID,
		SummaryDate:   day,
		SleepHours:    optionalRounded(values, "sleep_hours", 1),
		MoodAvg:       optionalRounded(values, "mood", 2),
		TopFactors:    []byte("[]"),
		BaselineReady: ready,
		DataDays:      int32(r.dataDays),
		Confidence:    confidenceForDays(r.dataDays),
		ComputedAt:    time.Now().UTC().Truncate(time.Microsecond),
	}
	// Sebelum baseline siap, skor tidak ditampilkan sama sekali: tidak ada
	// angka pengganti (mis. 35.02) yang bisa disalahartikan sebagai hasil.
	if !ready {
		return summary
	}
	factorsJSON, err := json.Marshal(factors)
	if err != nil || len(factorsJSON) == 0 {
		factorsJSON = []byte("[]")
	}
	summary.StressScore = floatPtr(roundTo(stressScore, 2))
	summary.FocusScore = floatPtr(roundTo(focusScore, 2))
	summary.DeviationSigma = floatPtr(roundTo(deviation, 2))
	summary.TopFactors = factorsJSON
	return summary
}

func optionalRounded(values map[string]float64, code string, decimals int) *float64 {
	value, ok := values[code]
	if !ok {
		return nil
	}
	return floatPtr(roundTo(value, decimals))
}

func (r *analysisRun) conditionRows(day time.Time, codes []string) []ml.DailyCondition {
	rows := make([]ml.DailyCondition, 0, len(codes))
	for _, code := range codes {
		rows = append(rows, ml.DailyCondition{
			UserID:        r.userID,
			SummaryDate:   day,
			ConditionCode: code,
		})
	}
	return rows
}

func (r *analysisRun) exportBaselines() []ml.FeatureBaseline {
	features := behavioralFeatures()
	out := make([]ml.FeatureBaseline, 0, len(features))
	now := time.Now().UTC().Truncate(time.Microsecond)
	for _, feature := range features {
		stat := r.baselines[string(feature)]
		if stat == nil || !stat.set || stat.nDays == 0 {
			continue
		}
		out = append(out, ml.FeatureBaseline{
			UserID:    r.userID,
			Feature:   feature,
			EWMAMean:  stat.mean,
			EWMAVar:   math.Max(stat.variance, 0),
			NObs:      stat.nObs,
			NDays:     stat.nDays,
			UpdatedAt: now,
		})
	}
	return out
}

func behavioralFeatures() []ml.BaselineFeature {
	return []ml.BaselineFeature{
		ml.BaselineTypingWPM,
		ml.BaselineErrorRate,
		ml.BaselinePauseMsMedian,
		ml.BaselineTabLeaveCount,
		ml.BaselineIdleRatio,
		ml.BaselineScrollVelocity,
	}
}

func buildConditions(ready bool, stressZ float64, focusDrop bool, shortSleepDays int, history []float64) []string {
	set := make(map[string]bool)
	if ready && stressZ > stressHighSigma {
		set["stres_tinggi"] = true
	}
	if focusDrop && ready {
		set["fokus_drop"] = true
	}
	if shortSleepDays >= 2 {
		set["kurang_tidur"] = true
	}
	if ready && isBurnoutDrift(history) {
		set["risiko_burnout_naik"] = true
	}
	if len(set) == 0 && ready {
		set["kondisi_baik"] = true
	}

	order := []string{
		"stres_tinggi", "fokus_drop", "kurang_tidur",
		"beban_tinggi", "risiko_burnout_naik", "kondisi_baik",
	}
	out := make([]string, 0, len(set))
	for _, code := range order {
		if set[code] {
			out = append(out, code)
		}
	}
	return out
}

func updateShortSleep(current int, checkin checkins.Checkin, hasCheckin bool) int {
	if !hasCheckin || checkin.SleepHours == nil {
		return 0
	}
	if *checkin.SleepHours < 6.0 {
		return current + 1
	}
	return 0
}

func isBurnoutDrift(history []float64) bool {
	if len(history) < 3 {
		return false
	}
	last := history[len(history)-3:]
	rising := last[2] >= last[1] && last[1] >= last[0] &&
		last[2]-last[0] >= burnoutRisePoints && last[2] >= burnoutMinScore

	// Drift juga terdeteksi bila stres tinggi bertahan minimal dua hari,
	// meskipun baseline EWMA mulai beradaptasi dan skor tidak lagi naik.
	sustained := last[1] >= burnoutMinScore && last[2] >= burnoutMinScore &&
		(last[1]+last[2])/2 >= burnoutSustainedAvg

	return rising || sustained
}

func selectTopFactors(signals []scoredSignal, limit int) []topFactor {
	if len(signals) == 0 {
		return []topFactor{}
	}

	positive := make([]scoredSignal, 0, len(signals))
	for _, s := range signals {
		if s.z > 0.3 {
			positive = append(positive, s)
		}
	}
	if len(positive) == 0 {
		positive = append(positive, signals...)
		sort.SliceStable(positive, func(i, j int) bool {
			return math.Abs(positive[i].z) > math.Abs(positive[j].z)
		})
	} else {
		sort.SliceStable(positive, func(i, j int) bool {
			return positive[i].z > positive[j].z
		})
	}
	if len(positive) > limit {
		positive = positive[:limit]
	}

	out := make([]topFactor, 0, len(positive))
	for _, s := range positive {
		out = append(out, topFactor{
			Code:           s.code,
			Label:          s.label,
			Value:          roundTo(s.value, 2),
			Baseline:       roundTo(s.base, 2),
			DeviationSigma: roundTo(s.z, 2),
		})
	}
	return out
}

func stressScoreFromZ(z float64) float64 {
	return clampFloat(100/(1+math.Exp(-stressLogisticSlope*(z-stressLogisticCenter))), 0, 100)
}

// focusScoreFromZ memetakan z fokus perilaku ke 0..100 secara linear
// (50 = sesuai baseline, +1σ = 70, -1σ = 30). Z dibatasi ±2 saat agregasi
// sehingga skor tidak menempel di 0/100 saat penyimpangan ekstrem.
func focusScoreFromZ(z float64) float64 {
	return clampFloat(50+focusPointsPerSigma*z, 0, 100)
}

func confidenceForDays(days int) *ml.Confidence {
	var c ml.Confidence
	switch {
	case days >= 21:
		c = ml.ConfidenceTinggi
	case days >= 14:
		c = ml.ConfidenceSedang
	default:
		c = ml.ConfidenceRendah
	}
	return &c
}

func earliestDataDay(windows map[string][]focus.FeatureWindow, checkins map[string]checkins.Checkin) (time.Time, bool) {
	var earliest time.Time
	found := false
	consider := func(key string) {
		parsed, err := time.Parse("2006-01-02", key)
		if err != nil {
			return
		}
		if !found || parsed.Before(earliest) {
			earliest = parsed
			found = true
		}
	}
	for key := range windows {
		consider(key)
	}
	for key := range checkins {
		consider(key)
	}
	return earliest, found
}

func resolveTargetDate(raw string, today time.Time) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return today, nil
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil || parsed.Format("2006-01-02") != raw {
		return time.Time{}, utils.BadRequest(utils.CodeValidation,
			"Format tanggal harus YYYY-MM-DD")
	}
	if parsed.After(today) {
		return time.Time{}, utils.BadRequest(utils.CodeValidation,
			"Tanggal analisis tidak boleh di masa depan")
	}
	return parsed, nil
}

func localMidnightUTC(day time.Time, loc *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc).UTC()
}

func meanFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func clampFloat(v, min, max float64) float64 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func roundTo(v float64, decimals int) float64 {
	factor := math.Pow(10, float64(decimals))
	return math.Round(v*factor) / factor
}

func floatPtr(v float64) *float64 { return &v }
