package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

const ForecastDisclaimer = "Forecast ini adalah proyeksi statistik dari data perilaku agregat, bukan diagnosis medis dan bukan prediksi pasti. Gunakan sebagai bahan refleksi, bukan dasar keputusan klinis."

const (
	ForecastStatusReady        = "siap"
	ForecastStatusInsufficient = "belum_cukup_data"
	ForecastStatusNoData       = "belum_ada_data"
)

// ForecastInput adalah input GET /v1/forecast.
type ForecastInput struct {
	UserID   uuid.UUID
	Timezone string
}

// ForecastDriver menjelaskan faktor yang mendorong proyeksi. Nilainya angka
// agregat; tidak ada catatan atau teks pribadi.
type ForecastDriver struct {
	Factor    string   `json:"factor"`
	Label     string   `json:"label"`
	Direction string   `json:"direction"`
	Value     float64  `json:"value"`
	Delta     *float64 `json:"delta,omitempty"`
}

// ForecastFeedback merangkum data yang sudah tersedia saat proyeksi belum
// bisa dibuat. Tidak berisi proyeksi atau skor karangan.
type ForecastFeedback struct {
	Code          string
	Title         string
	Message       string
	AvailableDays int
	Highlights    []string
}

// ForecastSummary merangkum arah risiko 7 hari.
type ForecastSummary struct {
	AverageRisk float64   `json:"average_risk"`
	PeakRisk    float64   `json:"peak_risk"`
	PeakDate    time.Time `json:"peak_date"`
	Direction   string    `json:"direction"`
	RiskLevel   string    `json:"risk_level"`
}

// ForecastPreventionStep adalah satu langkah pencegahan berbasis driver/summary
// pada GET /v1/forecast (tanpa catatan pribadi atau skor karangan).
type ForecastPreventionStep struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

// ForecastResult adalah payload GET /v1/forecast.
type ForecastResult struct {
	Status          string
	GeneratedOn     time.Time
	Method          ml.ForecastMethod
	DataDays        int
	DaysNeeded      int
	HorizonDays     int
	WindowDays      int
	Summary         *ForecastSummary
	Feedback        *ForecastFeedback
	Drivers         []ForecastDriver
	PreventionSteps []ForecastPreventionStep
	Points          []ForecastPoint
	ResidualStd     float64
	BacktestMAE     *float64
	BacktestDays    int
	Disclaimer      string
}

// ForecastService memproyeksikan risiko burnout dari ringkasan harian.
type ForecastService struct {
	repo     *repositories.ForecastRepository
	consents *repositories.ConsentRepository
}

func NewForecastService(repo *repositories.ForecastRepository, consents *repositories.ConsentRepository) *ForecastService {
	return &ForecastService{repo: repo, consents: consents}
}

// Get menghitung forecast 7 hari. Endpoint ini idempoten: baris forecast untuk
// tanggal hari ini diganti, bukan ditambah.
func (s *ForecastService) Get(ctx context.Context, in ForecastInput) (*ForecastResult, error) {
	loc := locationOrDefault(in.Timezone)
	today := localDate(time.Now(), loc)

	// Defense-in-depth: route sudah memasang consent typing.
	mask, err := loadConsentMask(ctx, s.consents, in.UserID)
	if err != nil {
		return nil, err
	}

	from := today.AddDate(0, 0, -(forecastWindowDays - 1))
	summaries, err := s.repo.ListSummaries(ctx, in.UserID, from, today)
	if err != nil {
		return nil, utils.Internal(err)
	}

	result := &ForecastResult{
		Status:          ForecastStatusNoData,
		GeneratedOn:     today,
		HorizonDays:     forecastHorizon,
		WindowDays:      forecastWindowDays,
		Drivers:         []ForecastDriver{},
		PreventionSteps: []ForecastPreventionStep{},
		Points:          []ForecastPoint{},
		Disclaimer:      ForecastDisclaimer,
		DaysNeeded:      forecastMinLinear,
	}

	samples := make([]forecastSample, 0, len(summaries))
	for i := range summaries {
		load, ok := dailyBurnoutLoad(&summaries[i], mask.checkin)
		if !ok {
			continue
		}
		samples = append(samples, forecastSample{Date: summaries[i].SummaryDate, Value: load})
	}
	result.DataDays = len(samples)
	result.Drivers = buildForecastDrivers(summaries, mask.checkin)
	availableDays := countAvailableSummaryDays(summaries, mask.checkin)
	if availableDays == 0 {
		result.Status = ForecastStatusNoData
		result.Feedback = buildForecastFeedback(availableDays, len(samples), summaries, mask.checkin)
		// Jangan biarkan forecast lama tetap tampil saat data sudah tidak ada.
		if err := s.repo.ReplaceDay(ctx, in.UserID, today, nil); err != nil {
			return nil, utils.Internal(err)
		}
		return result, nil
	}
	if len(samples) < forecastMinLinear {
		result.Status = ForecastStatusInsufficient
		result.DaysNeeded = forecastMinLinear - len(samples)
		result.Feedback = buildForecastFeedback(availableDays, len(samples), summaries, mask.checkin)
		result.PreventionSteps = buildForecastPreventionSteps(result.Drivers, nil)
		if err := s.repo.ReplaceDay(ctx, in.UserID, today, nil); err != nil {
			return nil, utils.Internal(err)
		}
		return result, nil
	}

	// Bila ringkasan terakhir bukan hari ini, proyeksikan melewati jeda agar
	// target tetap 7 hari ke depan dari tanggal generate.
	gap := forecastGapDays(samples[len(samples)-1].Date, today)
	computHorizon := forecastHorizon + gap
	computation, ok := computeForecastSeries(samples, computHorizon)
	if !ok {
		result.Status = ForecastStatusInsufficient
		result.DaysNeeded = forecastMinLinear - len(samples)
		result.Feedback = buildForecastFeedback(availableDays, len(samples), summaries, mask.checkin)
		result.PreventionSteps = buildForecastPreventionSteps(result.Drivers, nil)
		return result, nil
	}
	if len(computation.Points) > forecastHorizon {
		computation.Points = computation.Points[len(computation.Points)-forecastHorizon:]
	}

	// Target selalu mulai besok menurut tanggal generate.
	for i := range computation.Points {
		computation.Points[i].TargetDate = today.AddDate(0, 0, i+1)
	}

	result.Status = ForecastStatusReady
	result.Method = computation.Method
	result.Points = computation.Points
	result.ResidualStd = computation.ResidualStd
	result.BacktestMAE = computation.BacktestMAE
	result.BacktestDays = computation.BacktestDays
	result.Summary = summarizeForecast(computation.Points)
	result.PreventionSteps = buildForecastPreventionSteps(result.Drivers, result.Summary)

	rows, err := forecastRows(in.UserID, today, computation, result.Drivers)
	if err != nil {
		return nil, utils.Internal(err)
	}
	if err := s.repo.ReplaceDay(ctx, in.UserID, today, rows); err != nil {
		return nil, utils.Internal(err)
	}
	return result, nil
}

// dailyBurnoutLoad memetakan ringkasan harian menjadi beban 0–1. Bobot
// menekankan stres, lalu defisit tidur, lalu penurunan fokus. Bila komponen
// opsional tidak tersedia (consent dicabut), bobot dinormalisasi ulang.
func dailyBurnoutLoad(summary *ml.DailySummary, includeSleep bool) (float64, bool) {
	if summary == nil || summary.StressScore == nil {
		return 0, false
	}
	stress := clampFloat(*summary.StressScore/100, 0, 1)
	total := 0.72 * stress
	weight := 0.72

	if includeSleep && summary.SleepHours != nil {
		deficit := clampFloat((7.5-*summary.SleepHours)/4.5, 0, 1)
		total += 0.18 * deficit
		weight += 0.18
	}
	if summary.FocusScore != nil {
		deficit := clampFloat((60-*summary.FocusScore)/100, 0, 1)
		total += 0.10 * deficit
		weight += 0.10
	}
	if weight == 0 {
		return 0, false
	}
	return clampFloat(total/weight, 0.01, 0.99), true
}

func summaryHasForecastData(summary *ml.DailySummary, includeCheckin bool) bool {
	if summary == nil {
		return false
	}
	if summary.StressScore != nil || summary.FocusScore != nil {
		return true
	}
	if includeCheckin && (summary.SleepHours != nil || summary.MoodAvg != nil) {
		return true
	}
	// Hari perilaku sebelum baseline siap belum punya skor, tetapi datanya
	// tetap tercatat dan layak disebut sebagai early feedback.
	return summary.DataDays > 0 && !summary.BaselineReady
}

func countAvailableSummaryDays(summaries []ml.DailySummary, includeCheckin bool) int {
	count := 0
	for i := range summaries {
		if summaryHasForecastData(&summaries[i], includeCheckin) {
			count++
		}
	}
	return count
}

func buildForecastHighlights(summaries []ml.DailySummary, availableDays int, includeCheckin bool) []string {
	highlights := make([]string, 0, 6)
	if availableDays > 0 {
		highlights = append(highlights, fmt.Sprintf("%d hari data sudah tercatat", availableDays))
	}
	recent := lastNSummaries(summaries, 7)
	if value, ok := averageMetric(recent, func(s *ml.DailySummary) *float64 { return s.StressScore }); ok {
		highlights = append(highlights, fmt.Sprintf("Rata-rata skor stres %s dari 100", formatMetric(value)))
	}
	if value, ok := averageMetric(recent, func(s *ml.DailySummary) *float64 { return s.FocusScore }); ok {
		highlights = append(highlights, fmt.Sprintf("Rata-rata skor fokus %s dari 100", formatMetric(value)))
	}
	if includeCheckin {
		if value, ok := averageMetric(recent, func(s *ml.DailySummary) *float64 { return s.SleepHours }); ok {
			highlights = append(highlights, fmt.Sprintf("Rata-rata tidur %s jam", formatMetric(value)))
		}
		if value, ok := averageMetric(recent, func(s *ml.DailySummary) *float64 { return s.MoodAvg }); ok {
			highlights = append(highlights, fmt.Sprintf("Rata-rata mood %s", formatMetric(value)))
		}
	}
	return highlights
}

func buildForecastFeedback(
	availableDays, sampleDays int,
	summaries []ml.DailySummary,
	includeCheckin bool,
) *ForecastFeedback {
	highlights := buildForecastHighlights(summaries, availableDays, includeCheckin)
	if availableDays == 0 {
		return &ForecastFeedback{
			Code:          ForecastStatusNoData,
			Title:         "Belum ada data untuk forecast",
			Message:       fmt.Sprintf("Belum ada data harian yang bisa dirangkum. Isi check-in atau aktifkan Focus Room minimal %d hari agar forecast burnout bisa dihitung.", forecastMinLinear),
			AvailableDays: 0,
			Highlights:    highlights,
		}
	}

	var latest *ml.DailySummary
	if len(summaries) > 0 {
		latest = &summaries[len(summaries)-1]
	}
	title := "Data forecast masih terbatas"
	message := fmt.Sprintf(
		"Forecast 7 hari membutuhkan minimal %d hari skor harian; saat ini baru tersedia %d hari. Terus isi check-in dan aktifkan Focus Room agar proyeksi bisa dihitung.",
		forecastMinLinear, sampleDays,
	)
	if sampleDays == 0 && latest != nil && !latest.BaselineReady {
		title = "Baseline masih dipelajari"
		remaining := baselineMinDays - int(latest.DataDays)
		if remaining < 1 {
			remaining = 1
		}
		message = fmt.Sprintf(
			"Kamu sudah punya %d hari data. Skor stres dan fokus masih dipelajari dan akan tersedia setelah baseline siap (sekitar %d hari lagi). Forecast 7 hari membutuhkan minimal %d hari skor harian.",
			availableDays, remaining, forecastMinLinear,
		)
	} else if sampleDays == 0 {
		message = fmt.Sprintf(
			"Kamu sudah punya %d hari data, tetapi belum ada skor harian yang bisa dipakai untuk proyeksi. Forecast 7 hari membutuhkan minimal %d hari skor harian.",
			availableDays, forecastMinLinear,
		)
	}
	return &ForecastFeedback{
		Code:          "data_terbatas",
		Title:         title,
		Message:       message,
		AvailableDays: availableDays,
		Highlights:    highlights,
	}
}

func buildForecastDrivers(summaries []ml.DailySummary, includeSleep bool) []ForecastDriver {
	if len(summaries) == 0 {
		return []ForecastDriver{}
	}
	last7 := lastNSummaries(summaries, 7)
	prev7 := previousNSummaries(summaries, 7, 7)

	drivers := make([]ForecastDriver, 0, 4)
	if value, ok := averageMetric(last7, func(s *ml.DailySummary) *float64 { return s.StressScore }); ok {
		driver := ForecastDriver{
			Factor:    "stress_score",
			Label:     "Stres rata-rata",
			Direction: "stabil",
			Value:     roundTo(value, 2),
		}
		if previous, ok := averageMetric(prev7, func(s *ml.DailySummary) *float64 { return s.StressScore }); ok {
			delta := roundTo(value-previous, 2)
			driver.Delta = &delta
			driver.Direction = directionForDelta(delta, 2.0, -2.0)
		}
		drivers = append(drivers, driver)
	}
	if value, ok := averageMetric(last7, func(s *ml.DailySummary) *float64 { return s.SleepHours }); includeSleep && ok {
		driver := ForecastDriver{
			Factor:    "sleep_hours",
			Label:     "Tidur rata-rata",
			Direction: "stabil",
			Value:     roundTo(value, 2),
		}
		if previous, ok := averageMetric(prev7, func(s *ml.DailySummary) *float64 { return s.SleepHours }); ok {
			delta := roundTo(value-previous, 2)
			driver.Delta = &delta
			driver.Direction = directionForDelta(delta, 0.3, -0.3)
		}
		drivers = append(drivers, driver)
	}
	if value, ok := averageMetric(last7, func(s *ml.DailySummary) *float64 { return s.MoodAvg }); includeSleep && ok {
		driver := ForecastDriver{
			Factor:    "mood_avg",
			Label:     "Mood rata-rata",
			Direction: "stabil",
			Value:     roundTo(value, 2),
		}
		if previous, ok := averageMetric(prev7, func(s *ml.DailySummary) *float64 { return s.MoodAvg }); ok {
			delta := roundTo(value-previous, 2)
			driver.Delta = &delta
			driver.Direction = directionForDelta(delta, 0.2, -0.2)
		}
		drivers = append(drivers, driver)
	}
	if value, ok := averageMetric(last7, func(s *ml.DailySummary) *float64 { return s.FocusScore }); ok {
		driver := ForecastDriver{
			Factor:    "focus_score",
			Label:     "Fokus rata-rata",
			Direction: "stabil",
			Value:     roundTo(value, 2),
		}
		if previous, ok := averageMetric(prev7, func(s *ml.DailySummary) *float64 { return s.FocusScore }); ok {
			delta := roundTo(value-previous, 2)
			driver.Delta = &delta
			driver.Direction = directionForDelta(delta, 2.0, -2.0)
		}
		drivers = append(drivers, driver)
	}
	return drivers
}

// buildForecastPreventionSteps menyusun maksimal 3 langkah pencegahan konkret
// dari driver rata-rata 7 hari dan ringkasan proyeksi (tanpa LLM).
func buildForecastPreventionSteps(drivers []ForecastDriver, summary *ForecastSummary) []ForecastPreventionStep {
	if len(drivers) == 0 && summary == nil {
		return []ForecastPreventionStep{}
	}

	byFactor := make(map[string]ForecastDriver, len(drivers))
	for _, d := range drivers {
		byFactor[d.Factor] = d
	}

	raw := make([]ForecastPreventionStep, 0, 4)
	add := func(title, reason string) {
		if len(raw) >= 3 {
			return
		}
		raw = append(raw, ForecastPreventionStep{
			ID:     fmt.Sprintf("p-%d", len(raw)+1),
			Title:  title,
			Reason: reason,
		})
	}

	if sleep, ok := byFactor["sleep_hours"]; ok && sleep.Value < 7.5 {
		deficit := roundTo(7.5-sleep.Value, 1)
		if deficit >= 0.3 {
			add(
				"Matikan layar 30 menit sebelum tidur",
				fmt.Sprintf("Defisit tidur %s jam (rata-rata %s jam)", formatIndonesianDecimal(deficit), formatIndonesianDecimal(sleep.Value)),
			)
		}
	}

	if stress, ok := byFactor["stress_score"]; ok && (stress.Value >= 55 || stress.Direction == "naik") {
		reason := fmt.Sprintf("Stres rata-rata %s/100", formatIndonesianDecimal(roundTo(stress.Value, 1)))
		if stress.Delta != nil && *stress.Delta >= 2.0 {
			reason += fmt.Sprintf(" (+%s poin dari minggu sebelumnya)", formatIndonesianDecimal(roundTo(*stress.Delta, 1)))
		}
		add("Sisihkan jeda napas pelan 3 menit di sela tugas padat", reason)
	}

	if focus, ok := byFactor["focus_score"]; ok && (focus.Value < 55 || focus.Direction == "turun") {
		reason := fmt.Sprintf("Fokus rata-rata %s/100", formatIndonesianDecimal(roundTo(focus.Value, 1)))
		if focus.Delta != nil && *focus.Delta <= -2.0 {
			reason += fmt.Sprintf(" (%s poin dari minggu sebelumnya)", formatIndonesianDecimal(roundTo(*focus.Delta, 1)))
		}
		add("Tempatkan 1 tugas berat di jam emas pagi tanpa pindah tab", reason)
	}

	if mood, ok := byFactor["mood_avg"]; ok && len(raw) < 3 && (mood.Value < 3.2 || mood.Direction == "turun") {
		add(
			"Tulis 3 hal yang membebani atau hubungi 1 orang yang nyaman",
			fmt.Sprintf("Mood rata-rata %s/5 dalam 7 hari terakhir", formatIndonesianDecimal(roundTo(mood.Value, 1))),
		)
	}

	if summary != nil && len(raw) < 3 && (summary.Direction == "naik" || summary.RiskLevel == "tinggi" || summary.RiskLevel == "sedang") {
		add(
			"Kurangi 1 beban non-prioritas menjelang hari puncak risiko",
			fmt.Sprintf("Puncak proyeksi risiko level %s pada %s", summary.RiskLevel, summary.PeakDate.Format("2006-01-02")),
		)
	}

	if len(raw) == 0 {
		reason := "Tren beban harianmu saat ini terpantau stabil"
		if stress, ok := byFactor["stress_score"]; ok {
			reason = fmt.Sprintf("Stres rata-rata %s/100 dalam rentang terkendali", formatIndonesianDecimal(roundTo(stress.Value, 1)))
		}
		add("Pertahankan jam tidur dan jeda singkat antar blok fokus", reason)
	}

	return raw
}

func formatIndonesianDecimal(value float64) string {
	return strings.ReplaceAll(formatMetric(value), ".", ",")
}

func summarizeForecast(points []ForecastPoint) *ForecastSummary {
	if len(points) == 0 {
		return nil
	}
	var total float64
	peak := points[0]
	for _, point := range points {
		total += point.Value
		if point.Value > peak.Value {
			peak = point
		}
	}
	average := total / float64(len(points))
	direction := "stabil"
	change := points[len(points)-1].Value - points[0].Value
	switch {
	case change > 0.05:
		direction = "naik"
	case change < -0.05:
		direction = "turun"
	}
	level := "rendah"
	switch {
	case average >= forecastRiskHigh:
		level = "tinggi"
	case average >= forecastRiskLow:
		level = "sedang"
	}
	return &ForecastSummary{
		AverageRisk: roundTo(average, 3),
		PeakRisk:    roundTo(peak.Value, 3),
		PeakDate:    peak.TargetDate,
		Direction:   direction,
		RiskLevel:   level,
	}
}

func forecastRows(userID uuid.UUID, generatedOn time.Time, computation *forecastComputation, drivers []ForecastDriver) ([]ml.Forecast, error) {
	driverJSON, err := json.Marshal(drivers)
	if err != nil {
		return nil, err
	}
	rows := make([]ml.Forecast, 0, len(computation.Points))
	for _, point := range computation.Points {
		risk := point.Value
		lower := point.Lower
		upper := point.Upper
		rows = append(rows, ml.Forecast{
			ID:          uuid.New(),
			UserID:      userID,
			GeneratedOn: generatedOn,
			TargetDate:  point.TargetDate,
			BurnoutRisk: risk,
			RiskLower:   &lower,
			RiskUpper:   &upper,
			Method:      computation.Method,
			Drivers:     driverJSON,
		})
	}
	return rows, nil
}

func lastNSummaries(rows []ml.DailySummary, n int) []ml.DailySummary {
	if n <= 0 || len(rows) == 0 {
		return nil
	}
	if len(rows) <= n {
		return rows
	}
	return rows[len(rows)-n:]
}

func previousNSummaries(rows []ml.DailySummary, n, offset int) []ml.DailySummary {
	end := len(rows) - offset
	if end <= 0 {
		return nil
	}
	start := end - n
	if start < 0 {
		start = 0
	}
	return rows[start:end]
}

func averageMetric(rows []ml.DailySummary, getter func(*ml.DailySummary) *float64) (float64, bool) {
	var values []float64
	for i := range rows {
		if value := getter(&rows[i]); value != nil {
			values = append(values, *value)
		}
	}
	if len(values) == 0 {
		return 0, false
	}
	return meanFloat(values), true
}

func directionForDelta(delta, up, down float64) string {
	switch {
	case delta >= up:
		return "naik"
	case delta <= down:
		return "turun"
	default:
		return "stabil"
	}
}

// forecastGapDays membatasi jeda agar horizon tidak tumbuh tanpa batas.
func forecastGapDays(lastDate, today time.Time) int {
	gap := int(today.Sub(lastDate).Hours() / 24)
	if gap < 0 {
		return 0
	}
	if gap > 14 {
		return 14
	}
	return gap
}
