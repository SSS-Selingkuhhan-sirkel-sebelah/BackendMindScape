package services

import (
	"context"
	"fmt"
	"time"

	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/models/quests"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

const (
	WeeklyStatusReady        = "siap"
	WeeklyStatusInsufficient = "belum_cukup_data"
	WeeklyStatusNoData       = "belum_ada_data"

	weeklyPeriodDays = 7
	weeklyMinDays    = 4

	WeeklyDisclaimer = "Laporan mingguan ini merangkum data perilaku agregat milikmu. Ini bukan diagnosis medis dan bukan penilaian klinis."
)

// WeeklyInput adalah input GET /v1/reflection/weekly.
type WeeklyInput struct {
	UserID   uuid.UUID
	Timezone string
}

// WeeklyMetric menyimpan rata-rata periode ini dan pembanding minggu lalu.
type WeeklyMetric struct {
	Average  *float64
	Previous *float64
	Delta    *float64
}

// WeeklyHighlight adalah hari dengan skor ekstrem pada minggu ini.
type WeeklyHighlight struct {
	Date  time.Time
	Score float64
}

// WeeklyCondition adalah jumlah kemunculan satu kondisi.
type WeeklyCondition struct {
	Code  string
	Label string
	Count int
}

// WeeklyQuestStats merangkum respons quest selama seminggu.
type WeeklyQuestStats struct {
	Issued        int
	Shown         int
	Started       int
	Done          int
	Later         int
	Skipped       int
	CompletionPct float64
}

// WeeklyResult adalah payload GET /v1/reflection/weekly.
type WeeklyResult struct {
	Status            string
	PeriodStart       time.Time
	PeriodEnd         time.Time
	GeneratedAt       time.Time
	DataDays          int
	BaselineReady     bool
	Stress            WeeklyMetric
	Focus             WeeklyMetric
	Sleep             WeeklyMetric
	MoodAvg           *float64
	SleepNightsBelow6 int
	CheckinDays       int
	Quests            WeeklyQuestStats
	Conditions        []WeeklyCondition
	BestDay           *WeeklyHighlight
	HardestDay        *WeeklyHighlight
	Summary           string
	Reflections       []string
	Disclaimer        string
}

// WeeklyService menyusun laporan mingguan dan pertanyaan refleksi tanpa LLM.
type WeeklyService struct {
	analysis *repositories.AnalysisRepository
	quests   *repositories.QuestRepository
	consents *repositories.ConsentRepository
}

func NewWeeklyService(
	analysis *repositories.AnalysisRepository,
	quests *repositories.QuestRepository,
	consents *repositories.ConsentRepository,
) *WeeklyService {
	return &WeeklyService{analysis: analysis, quests: quests, consents: consents}
}

// Get merangkum tujuh hari terakhir (termasuk hari ini) dan membandingkannya
// dengan tujuh hari sebelumnya. Hasil dihitung saat dibaca sehingga selalu
// mengikuti data terbaru.
func (s *WeeklyService) Get(ctx context.Context, in WeeklyInput) (*WeeklyResult, error) {
	loc := locationOrDefault(in.Timezone)
	now := time.Now().UTC().Truncate(time.Microsecond)
	today := localDate(now, loc)

	mask, err := loadConsentMask(ctx, s.consents, in.UserID)
	if err != nil {
		return nil, err
	}

	from := today.AddDate(0, 0, -(weeklyPeriodDays - 1))
	prevFrom := from.AddDate(0, 0, -weeklyPeriodDays)
	prevTo := from.AddDate(0, 0, -1)

	summaries, err := s.analysis.ListSummaries(ctx, in.UserID, from, today)
	if err != nil {
		return nil, utils.Internal(err)
	}
	previous, err := s.analysis.ListSummaries(ctx, in.UserID, prevFrom, prevTo)
	if err != nil {
		return nil, utils.Internal(err)
	}
	conditionRows, err := s.analysis.ListConditions(ctx, in.UserID, from, today)
	if err != nil {
		return nil, utils.Internal(err)
	}
	labels, err := s.analysis.ListConditionLabels(ctx)
	if err != nil {
		return nil, utils.Internal(err)
	}
	logs, err := s.quests.LogsRange(ctx, in.UserID, from, today)
	if err != nil {
		return nil, utils.Internal(err)
	}

	result := &WeeklyResult{
		Status:      WeeklyStatusNoData,
		PeriodStart: from,
		PeriodEnd:   today,
		GeneratedAt: now,
		Conditions:  []WeeklyCondition{},
		Reflections: []string{},
		Disclaimer:  WeeklyDisclaimer,
	}

	result.DataDays = countSummaryDays(summaries)
	result.Stress = buildWeeklyMetric(summaries, previous, func(row *ml.DailySummary) *float64 { return row.StressScore })
	result.Focus = buildWeeklyMetric(summaries, previous, func(row *ml.DailySummary) *float64 { return row.FocusScore })
	if mask.checkin {
		result.Sleep = buildWeeklyMetric(summaries, previous, func(row *ml.DailySummary) *float64 { return row.SleepHours })
		if mood, ok := averageMetric(summaries, func(row *ml.DailySummary) *float64 { return row.MoodAvg }); ok {
			value := roundTo(mood, 2)
			result.MoodAvg = &value
		}
	}
	result.BaselineReady = latestBaselineReady(summaries)
	result.BestDay, result.HardestDay = weeklyHighlights(summaries)
	result.Conditions = weeklyConditions(conditionRows, labels)
	result.Quests = weeklyQuestStats(logs)

	if mask.checkin {
		checkinRows, err := s.analysis.ListCheckins(ctx, in.UserID, from, today)
		if err != nil {
			return nil, utils.Internal(err)
		}
		result.CheckinDays = len(checkinRows)
		result.SleepNightsBelow6 = countShortSleepNights(checkinRows)
	}

	switch {
	case result.DataDays == 0:
		result.Status = WeeklyStatusNoData
	case result.DataDays < weeklyMinDays:
		result.Status = WeeklyStatusInsufficient
	default:
		result.Status = WeeklyStatusReady
	}

	result.Summary = weeklySummary(result)
	result.Reflections = weeklyReflections(result)
	return result, nil
}

func buildWeeklyMetric(
	rows, previous []ml.DailySummary,
	getter func(*ml.DailySummary) *float64,
) WeeklyMetric {
	metric := WeeklyMetric{}
	if value, ok := averageMetric(rows, getter); ok {
		rounded := roundTo(value, 2)
		metric.Average = &rounded
	}
	if value, ok := averageMetric(previous, getter); ok {
		rounded := roundTo(value, 2)
		metric.Previous = &rounded
	}
	if metric.Average != nil && metric.Previous != nil {
		delta := roundTo(*metric.Average-*metric.Previous, 2)
		metric.Delta = &delta
	}
	return metric
}

func countSummaryDays(rows []ml.DailySummary) int {
	count := 0
	for i := range rows {
		if rows[i].StressScore != nil || rows[i].FocusScore != nil {
			count++
		}
	}
	return count
}

func latestBaselineReady(rows []ml.DailySummary) bool {
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].BaselineReady {
			return true
		}
	}
	return false
}

func weeklyHighlights(rows []ml.DailySummary) (*WeeklyHighlight, *WeeklyHighlight) {
	var best *WeeklyHighlight
	var hardest *WeeklyHighlight
	for i := range rows {
		row := &rows[i]
		if row.FocusScore != nil {
			score := roundTo(*row.FocusScore, 2)
			if best == nil || score > best.Score {
				best = &WeeklyHighlight{Date: row.SummaryDate, Score: score}
			}
		}
		if row.StressScore != nil {
			score := roundTo(*row.StressScore, 2)
			if hardest == nil || score > hardest.Score {
				hardest = &WeeklyHighlight{Date: row.SummaryDate, Score: score}
			}
		}
	}
	return best, hardest
}

func weeklyConditions(rows []ml.DailyCondition, labels []ml.ConditionLabel) []WeeklyCondition {
	labelByCode := make(map[string]string, len(labels))
	for _, label := range labels {
		labelByCode[label.Code] = label.Description
	}
	counts := map[string]int{}
	for _, row := range rows {
		counts[row.ConditionCode]++
	}
	out := make([]WeeklyCondition, 0, len(counts))
	for code, count := range counts {
		label := labelByCode[code]
		if label == "" {
			label = code
		}
		out = append(out, WeeklyCondition{Code: code, Label: label, Count: count})
	}
	sortWeeklyConditions(out)
	return out
}

func weeklyQuestStats(logs []quests.QuestLog) WeeklyQuestStats {
	stats := WeeklyQuestStats{Issued: len(logs)}
	for _, log := range logs {
		switch log.Status {
		case quests.QuestLogStatusShown:
			stats.Shown++
		case quests.QuestLogStatusStarted:
			stats.Started++
		case quests.QuestLogStatusDone:
			stats.Done++
		case quests.QuestLogStatusLater:
			stats.Later++
		case quests.QuestLogStatusSkipped:
			stats.Skipped++
		}
	}
	if stats.Issued > 0 {
		stats.CompletionPct = roundTo(float64(stats.Done)/float64(stats.Issued)*100, 1)
	}
	return stats
}

func countShortSleepNights(rows []checkins.Checkin) int {
	count := 0
	for i := range rows {
		if rows[i].SleepHours != nil && *rows[i].SleepHours < 6.0 {
			count++
		}
	}
	return count
}

func weeklySummary(result *WeeklyResult) string {
	if result.DataDays == 0 {
		return "Belum ada cukup data untuk rangkuman angka minggu ini. Check-in harian dan sesi Focus Room akan mengisi laporan berikutnya."
	}

	summary := fmt.Sprintf("Minggu ini kamu punya %d hari data.", result.DataDays)
	if result.Stress.Average != nil {
		summary += fmt.Sprintf(" Rata-rata stres %.0f/100", *result.Stress.Average)
		if result.Stress.Delta != nil {
			summary += " (" + deltaPhrase(*result.Stress.Delta) + " dibanding minggu lalu)"
		}
		summary += "."
	}
	if result.Focus.Average != nil {
		summary += fmt.Sprintf(" Rata-rata fokus %.0f/100", *result.Focus.Average)
		if result.Focus.Delta != nil {
			summary += " (" + deltaPhrase(*result.Focus.Delta) + " dari minggu lalu)"
		}
		summary += "."
	}
	if result.Sleep.Average != nil {
		summary += fmt.Sprintf(" Tidur rata-rata %.1f jam.", *result.Sleep.Average)
	}
	if result.Quests.Issued > 0 {
		summary += fmt.Sprintf(" Dari %d quest, %d ditandai selesai.", result.Quests.Issued, result.Quests.Done)
	}
	return summary
}

func deltaPhrase(delta float64) string {
	switch {
	case delta > 0:
		return fmt.Sprintf("naik %.0f poin", delta)
	case delta < 0:
		return fmt.Sprintf("turun %.0f poin", -delta)
	default:
		return "stabil"
	}
}

func weeklyReflections(result *WeeklyResult) []string {
	questions := make([]string, 0, 4)

	if result.Stress.Average != nil && result.Stress.Delta != nil && *result.Stress.Delta >= 3 {
		questions = append(questions, fmt.Sprintf(
			"Stresmu naik %.0f poin dibanding minggu sebelumnya. Apa satu hal yang paling menguras energimu?",
			*result.Stress.Delta))
	}
	if result.Sleep.Average != nil && *result.Sleep.Average < 6.5 {
		questions = append(questions, fmt.Sprintf(
			"Tidurmu rata-rata %.1f jam. Apa yang bisa kamu geser 20 menit lebih awal malam ini?",
			*result.Sleep.Average))
	}
	if result.BestDay != nil {
		questions = append(questions, fmt.Sprintf(
			"Fokus tertinggimu ada di hari %s. Apa yang berbeda pada hari itu?",
			indonesianWeekday(result.BestDay.Date.Weekday())))
	}
	if result.Quests.Done > 0 {
		questions = append(questions, fmt.Sprintf(
			"Dari %d quest, %d selesai. Mana yang paling membantu dan ingin kamu ulangi?",
			result.Quests.Issued, result.Quests.Done))
	}

	defaults := []string{
		"Apa satu hal kecil yang membuat minggu ini terasa lebih ringan?",
		"Apa yang ingin kamu coba dengan cara berbeda minggu depan?",
	}
	for _, question := range defaults {
		if len(questions) >= 2 {
			break
		}
		questions = append(questions, question)
	}
	if len(questions) > 2 {
		questions = questions[:2]
	}
	return questions
}

func sortWeeklyConditions(rows []WeeklyCondition) {
	// Urutkan berdasarkan jumlah terbanyak lalu kode, tanpa dependensi tambahan.
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0; j-- {
			if rows[j].Count > rows[j-1].Count ||
				(rows[j].Count == rows[j-1].Count && rows[j].Code < rows[j-1].Code) {
				rows[j], rows[j-1] = rows[j-1], rows[j]
				continue
			}
			break
		}
	}
}

func indonesianWeekday(day time.Weekday) string {
	switch day {
	case time.Monday:
		return "Senin"
	case time.Tuesday:
		return "Selasa"
	case time.Wednesday:
		return "Rabu"
	case time.Thursday:
		return "Kamis"
	case time.Friday:
		return "Jumat"
	case time.Saturday:
		return "Sabtu"
	default:
		return "Minggu"
	}
}
