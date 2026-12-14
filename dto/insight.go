package dto

import (
	"encoding/json"
	"math"
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
)

// InsightRecomputeRequest adalah payload opsional POST /v1/insights/recompute.
// Bila body kosong, tanggal default adalah hari ini menurut timezone user.
type InsightRecomputeRequest struct {
	Date string `json:"date,omitempty"`
}

func (r *InsightRecomputeRequest) Normalize() {
	r.Date = strings.TrimSpace(r.Date)
}

func (r *InsightRecomputeRequest) Validate() error {
	v := utils.NewValidator()
	if r.Date != "" {
		parsed, err := time.Parse("2006-01-02", r.Date)
		if err != nil || parsed.Format("2006-01-02") != r.Date {
			v.Add("date", "format harus YYYY-MM-DD")
		}
	}
	return v.Err()
}

// TopFactorResponse adalah satu faktor penjelas skor stres.
type TopFactorResponse struct {
	Code           string  `json:"code"`
	Label          string  `json:"label"`
	Value          float64 `json:"value"`
	Baseline       float64 `json:"baseline"`
	DeviationSigma float64 `json:"deviation_sigma"`
}

// BaselineResponse merangkum baseline personal satu fitur.
type BaselineResponse struct {
	Feature   string    `json:"feature"`
	EWMAMean  float64   `json:"ewma_mean"`
	EWMAVar   float64   `json:"ewma_var"`
	StdDev    float64   `json:"std_dev"`
	NObs      int32     `json:"n_obs"`
	NDays     int32     `json:"n_days"`
	UpdatedAt time.Time `json:"updated_at"`
}

// InsightSummaryResponse adalah ringkasan harian yang aman ditampilkan.
type InsightSummaryResponse struct {
	SummaryDate    string              `json:"summary_date"`
	StressScore    *float64            `json:"stress_score,omitempty"`
	FocusScore     *float64            `json:"focus_score,omitempty"`
	SleepHours     *float64            `json:"sleep_hours,omitempty"`
	MoodAvg        *float64            `json:"mood_avg,omitempty"`
	DeviationSigma *float64            `json:"deviation_sigma,omitempty"`
	TopFactors     []TopFactorResponse `json:"top_factors"`
	Conditions     []string            `json:"conditions"`
	BaselineReady  bool                `json:"baseline_ready"`
	DataDays       int32               `json:"data_days"`
	Confidence     *string             `json:"confidence,omitempty"`
	ComputedAt     time.Time           `json:"computed_at"`
}

// InsightRecomputeResponse adalah payload hasil POST /v1/insights/recompute.
type InsightRecomputeResponse struct {
	Date          string                  `json:"date"`
	DaysProcessed int                     `json:"days_processed"`
	Summary       *InsightSummaryResponse `json:"summary"`
	Baselines     []BaselineResponse      `json:"baselines"`
}

// FromRecompute memetakan hasil service ke response API.
func FromRecompute(result *services.RecomputeResult) InsightRecomputeResponse {
	out := InsightRecomputeResponse{
		Date:          result.Date.Format("2006-01-02"),
		DaysProcessed: result.DaysProcessed,
		Baselines:     make([]BaselineResponse, 0, len(result.Baselines)),
	}
	for i := range result.Baselines {
		b := result.Baselines[i]
		out.Baselines = append(out.Baselines, BaselineResponse{
			Feature:   string(b.Feature),
			EWMAMean:  roundTo(b.EWMAMean, 4),
			EWMAVar:   roundTo(b.EWMAVar, 10),
			StdDev:    roundTo(math.Sqrt(math.Max(b.EWMAVar, 0)), 4),
			NObs:      b.NObs,
			NDays:     b.NDays,
			UpdatedAt: b.UpdatedAt.UTC(),
		})
	}

	if result.Summary == nil {
		return out
	}
	out.Summary = mapInsightSummary(result.Summary, result.Conditions)
	return out
}

// InsightCardResponse adalah satu insight utama yang tampil di dashboard (F5).
type InsightCardResponse struct {
	Code    string `json:"code"`
	Title   string `json:"title"`
	Message string `json:"message"`
	Tone    string `json:"tone"`
}

// TrendPointResponse adalah satu titik pada tren 14 hari.
type TrendPointResponse struct {
	Date           string   `json:"date"`
	StressScore    *float64 `json:"stress_score,omitempty"`
	FocusScore     *float64 `json:"focus_score,omitempty"`
	DeviationSigma *float64 `json:"deviation_sigma,omitempty"`
	Conditions     []string `json:"conditions"`
}

// InsightExplainerResponse adalah kartu "Kenapa saya bilang ini?" (F14).
type InsightExplainerResponse struct {
	Question string              `json:"question"`
	Factors  []TopFactorResponse `json:"factors"`
}

// InsightTodayResponse adalah payload GET /v1/insights/today.
type InsightTodayResponse struct {
	Date             string                   `json:"date"`
	Summary          *InsightSummaryResponse  `json:"summary"`
	Trend            []TrendPointResponse     `json:"trend"`
	TrendDays        int                      `json:"trend_days"`
	Insight          InsightCardResponse      `json:"insight"`
	Explainer        InsightExplainerResponse `json:"explainer"`
	LearningBaseline bool                     `json:"learning_baseline"`
	DataDays         int32                    `json:"data_days"`
	Disclaimer       string                   `json:"disclaimer"`
}

// FromToday memetakan hasil service dashboard ke response API.
func FromToday(result *services.TodayResult) InsightTodayResponse {
	out := InsightTodayResponse{
		Date:      result.Date.Format("2006-01-02"),
		Trend:     make([]TrendPointResponse, 0, len(result.Trend)),
		TrendDays: services.TodayTrendDays,
		Insight: InsightCardResponse{
			Code:    result.Insight.Code,
			Title:   result.Insight.Title,
			Message: result.Insight.Message,
			Tone:    result.Insight.Tone,
		},
		Explainer: InsightExplainerResponse{
			Question: "Kenapa saya bilang ini?",
			Factors:  []TopFactorResponse{},
		},
		Disclaimer: services.InsightDisclaimer,
	}

	for _, point := range result.Trend {
		conditions := point.Conditions
		if conditions == nil {
			conditions = []string{}
		}
		out.Trend = append(out.Trend, TrendPointResponse{
			Date:           point.Date.Format("2006-01-02"),
			StressScore:    point.StressScore,
			FocusScore:     point.FocusScore,
			DeviationSigma: point.DeviationSigma,
			Conditions:     conditions,
		})
	}

	out.Summary = mapInsightSummary(result.Summary, result.Conditions)
	if result.Summary != nil {
		out.DataDays = result.Summary.DataDays
		out.LearningBaseline = !result.Summary.BaselineReady
	}
	if out.Summary != nil && len(out.Summary.TopFactors) > 0 {
		out.Explainer.Factors = out.Summary.TopFactors
	}
	return out
}

// mapInsightSummary memetakan ringkasan tersimpan ke bentuk JSON yang aman.
func mapInsightSummary(summary *ml.DailySummary, conditions []ml.DailyCondition) *InsightSummaryResponse {
	if summary == nil {
		return nil
	}

	codes := make([]string, 0, len(conditions))
	for _, c := range conditions {
		codes = append(codes, c.ConditionCode)
	}

	factors := make([]TopFactorResponse, 0)
	if len(summary.TopFactors) > 0 {
		_ = json.Unmarshal(summary.TopFactors, &factors)
	}

	var confidence *string
	if summary.Confidence != nil {
		value := string(*summary.Confidence)
		confidence = &value
	}

	return &InsightSummaryResponse{
		SummaryDate:    summary.SummaryDate.Format("2006-01-02"),
		StressScore:    summary.StressScore,
		FocusScore:     summary.FocusScore,
		SleepHours:     summary.SleepHours,
		MoodAvg:        summary.MoodAvg,
		DeviationSigma: summary.DeviationSigma,
		TopFactors:     factors,
		Conditions:     codes,
		BaselineReady:  summary.BaselineReady,
		DataDays:       summary.DataDays,
		Confidence:     confidence,
		ComputedAt:     summary.ComputedAt.UTC(),
	}
}
