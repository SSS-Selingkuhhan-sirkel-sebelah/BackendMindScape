package dto

import (
	"time"

	"github.com/ehanz12/BackendMindScape/services"
)

// WeeklyMetricResponse adalah rata-rata periode ini dan pembandingnya.
type WeeklyMetricResponse struct {
	Average  *float64 `json:"average,omitempty"`
	Previous *float64 `json:"previous,omitempty"`
	Delta    *float64 `json:"delta,omitempty"`
}

// WeeklyHighlightResponse adalah hari dengan skor ekstrem.
type WeeklyHighlightResponse struct {
	Date  string  `json:"date"`
	Score float64 `json:"score"`
}

// WeeklyConditionResponse adalah jumlah kemunculan satu kondisi.
type WeeklyConditionResponse struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// WeeklyQuestStatsResponse merangkum respons quest seminggu.
type WeeklyQuestStatsResponse struct {
	Issued        int     `json:"issued"`
	Shown         int     `json:"shown"`
	Started       int     `json:"started"`
	Done          int     `json:"done"`
	Later         int     `json:"later"`
	Skipped       int     `json:"skipped"`
	CompletionPct float64 `json:"completion_pct"`
}

// WeeklyReflectionResponse adalah payload GET /v1/reflection/weekly (F12/X7).
type WeeklyReflectionResponse struct {
	Status            string                    `json:"status"`
	PeriodStart       string                    `json:"period_start"`
	PeriodEnd         string                    `json:"period_end"`
	GeneratedAt       time.Time                 `json:"generated_at"`
	DataDays          int                       `json:"data_days"`
	BaselineReady     bool                      `json:"baseline_ready"`
	Stress            WeeklyMetricResponse      `json:"stress"`
	Focus             WeeklyMetricResponse      `json:"focus"`
	Sleep             WeeklyMetricResponse      `json:"sleep"`
	MoodAverage       *float64                  `json:"mood_average,omitempty"`
	SleepNightsBelow6 int                       `json:"sleep_nights_below_6"`
	CheckinDays       int                       `json:"checkin_days"`
	Quests            WeeklyQuestStatsResponse  `json:"quests"`
	Conditions        []WeeklyConditionResponse `json:"conditions"`
	BestDay           *WeeklyHighlightResponse  `json:"best_day,omitempty"`
	HardestDay        *WeeklyHighlightResponse  `json:"hardest_day,omitempty"`
	Summary           string                    `json:"summary"`
	Reflections       []string                  `json:"reflections"`
	Disclaimer        string                    `json:"disclaimer"`
}

// FromWeekly memetakan hasil service ke response API.
func FromWeekly(result *services.WeeklyResult) WeeklyReflectionResponse {
	out := WeeklyReflectionResponse{
		Status:            result.Status,
		PeriodStart:       result.PeriodStart.Format("2006-01-02"),
		PeriodEnd:         result.PeriodEnd.Format("2006-01-02"),
		GeneratedAt:       result.GeneratedAt.UTC(),
		DataDays:          result.DataDays,
		BaselineReady:     result.BaselineReady,
		Stress:            fromWeeklyMetric(result.Stress),
		Focus:             fromWeeklyMetric(result.Focus),
		Sleep:             fromWeeklyMetric(result.Sleep),
		MoodAverage:       result.MoodAvg,
		SleepNightsBelow6: result.SleepNightsBelow6,
		CheckinDays:       result.CheckinDays,
		Quests: WeeklyQuestStatsResponse{
			Issued:        result.Quests.Issued,
			Shown:         result.Quests.Shown,
			Started:       result.Quests.Started,
			Done:          result.Quests.Done,
			Later:         result.Quests.Later,
			Skipped:       result.Quests.Skipped,
			CompletionPct: result.Quests.CompletionPct,
		},
		Conditions:  make([]WeeklyConditionResponse, 0, len(result.Conditions)),
		Reflections: nonNilStrings(result.Reflections),
		Summary:     result.Summary,
		Disclaimer:  result.Disclaimer,
	}
	for _, condition := range result.Conditions {
		out.Conditions = append(out.Conditions, WeeklyConditionResponse{
			Code:  condition.Code,
			Label: condition.Label,
			Count: condition.Count,
		})
	}
	if result.BestDay != nil {
		out.BestDay = &WeeklyHighlightResponse{
			Date:  result.BestDay.Date.Format("2006-01-02"),
			Score: result.BestDay.Score,
		}
	}
	if result.HardestDay != nil {
		out.HardestDay = &WeeklyHighlightResponse{
			Date:  result.HardestDay.Date.Format("2006-01-02"),
			Score: result.HardestDay.Score,
		}
	}
	return out
}

func fromWeeklyMetric(metric services.WeeklyMetric) WeeklyMetricResponse {
	return WeeklyMetricResponse{
		Average:  metric.Average,
		Previous: metric.Previous,
		Delta:    metric.Delta,
	}
}
