package dto

import (
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// CoachChatRequest adalah payload POST /v1/coach/chat. `thread_id` opsional:
// bila tidak diisi, server membuat thread baru.
type CoachChatRequest struct {
	Message  string `json:"message"`
	ThreadID string `json:"thread_id,omitempty"`
}

func (r *CoachChatRequest) Normalize() {
	r.Message = strings.TrimSpace(r.Message)
	r.ThreadID = strings.TrimSpace(r.ThreadID)
}

func (r *CoachChatRequest) Validate() error {
	v := utils.NewValidator()
	v.Required("message", r.Message)
	v.LenRange("message", r.Message, 1, services.CoachMaxMessageChars)
	if r.ThreadID != "" {
		if _, err := uuid.Parse(r.ThreadID); err != nil {
			v.Add("thread_id", "format UUID tidak valid")
		}
	}
	return v.Err()
}

// CoachInputSummaryResponse adalah ringkasan angka yang dikirim ke LLM. Tidak
// pernah memuat nama, email, catatan, URL, atau data mentah per window.
type CoachInputSummaryResponse struct {
	Date                string   `json:"date"`
	StressScore         *float64 `json:"stress_score,omitempty"`
	FocusScore          *float64 `json:"focus_score,omitempty"`
	MoodAvg             *float64 `json:"mood_avg,omitempty"`
	DeviationSigma      *float64 `json:"deviation_sigma,omitempty"`
	Deviation           string   `json:"deviation,omitempty"`
	TopFactors          []string `json:"top_factors"`
	Conditions          []string `json:"conditions"`
	SleepHours          *float64 `json:"sleep_hours,omitempty"`
	ForecastRisk        *float64 `json:"forecast_risk,omitempty"`
	ForecastPeakRisk    *float64 `json:"forecast_peak_risk,omitempty"`
	ForecastDirection   string   `json:"forecast_direction,omitempty"`
	ForecastRiskLevel   string   `json:"forecast_risk_level,omitempty"`
	GoldenHours         []string `json:"golden_hours,omitempty"`
	PeakDistraction     string   `json:"peak_distraction,omitempty"`
	OptimalFocusMinutes *int     `json:"optimal_focus_minutes,omitempty"`
	ActiveMinutes       *float64 `json:"active_minutes,omitempty"`
	FocusMinutes        *float64 `json:"focus_minutes,omitempty"`
	TargetMinutes       *int     `json:"target_minutes,omitempty"`
	ProgressPercent     *float64 `json:"progress_percent,omitempty"`
	TargetReached       *bool    `json:"target_reached,omitempty"`
	SessionsToday       *int     `json:"sessions_today,omitempty"`
	TabSwitchCount      *int32   `json:"tab_switch_count,omitempty"`
	LongestFocusMinutes *float64 `json:"longest_focus_minutes,omitempty"`
	QuestsDone          *int     `json:"quests_done,omitempty"`
	QuestsTotal         *int     `json:"quests_total,omitempty"`
	QuestsToday         []string `json:"quests_today,omitempty"`
	BaselineReady       bool     `json:"baseline_ready"`
	DataDays            int32    `json:"data_days"`
}

// CoachHelpResourceResponse adalah satu kanal bantuan pada layar safety.
type CoachHelpResourceResponse struct {
	Name    string `json:"name"`
	Contact string `json:"contact"`
	Note    string `json:"note"`
}

// CoachSafetyResponse adalah kartu bantuan saat pesan pengguna terdeteksi
// berisiko. LLM tidak dipanggil pada jalur ini.
type CoachSafetyResponse struct {
	Title      string                      `json:"title"`
	Message    string                      `json:"message"`
	Resources  []CoachHelpResourceResponse `json:"resources"`
	EventID    *string                     `json:"event_id,omitempty"`
	Disclaimer string                      `json:"disclaimer"`
}

// CoachInsightResponse adalah payload GET /v1/coach/insight.
type CoachInsightResponse struct {
	Insight      string                    `json:"insight"`
	Saran        []string                  `json:"saran"`
	Alasan       []string                  `json:"alasan"`
	InputSummary CoachInputSummaryResponse `json:"input_summary"`
	FallbackUsed bool                      `json:"fallback_used"`
	Model        *string                   `json:"model,omitempty"`
	LatencyMs    *int32                    `json:"latency_ms,omitempty"`
	GeneratedAt  time.Time                 `json:"generated_at"`
	Disclaimer   string                    `json:"disclaimer"`
}

// CoachTicketResponse adalah metadata tiket jawaban: jenis permintaan, domain
// data yang diizinkan, dan apakah dijawab LLM atau template deterministik.
type CoachTicketResponse struct {
	Kind      string   `json:"kind"`
	Domains   []string `json:"domains"`
	HandledBy string   `json:"handled_by"`
	Reason    string   `json:"reason,omitempty"`
}

// CoachChatResponse adalah payload POST /v1/coach/chat.
type CoachChatResponse struct {
	ThreadID     uuid.UUID                 `json:"thread_id"`
	Reply        string                    `json:"reply"`
	Saran        []string                  `json:"saran"`
	Safety       *CoachSafetyResponse      `json:"safety,omitempty"`
	Ticket       *CoachTicketResponse      `json:"ticket,omitempty"`
	InputSummary CoachInputSummaryResponse `json:"input_summary"`
	FallbackUsed bool                      `json:"fallback_used"`
	Model        *string                   `json:"model,omitempty"`
	LatencyMs    *int32                    `json:"latency_ms,omitempty"`
	CreatedAt    time.Time                 `json:"created_at"`
	Disclaimer   string                    `json:"disclaimer"`
}

// FromCoachInputSummary memetakan ringkasan input ke bentuk JSON.
func FromCoachInputSummary(summary services.CoachInputSummary) CoachInputSummaryResponse {
	topFactors := summary.TopFactors
	if topFactors == nil {
		topFactors = []string{}
	}
	conditions := summary.Conditions
	if conditions == nil {
		conditions = []string{}
	}
	return CoachInputSummaryResponse{
		Date:                summary.Date,
		StressScore:         summary.StressScore,
		FocusScore:          summary.FocusScore,
		MoodAvg:             summary.MoodAvg,
		DeviationSigma:      summary.DeviationSigma,
		Deviation:           summary.Deviation,
		TopFactors:          topFactors,
		Conditions:          conditions,
		SleepHours:          summary.SleepHours,
		ForecastRisk:        summary.ForecastRisk,
		ForecastPeakRisk:    summary.ForecastPeakRisk,
		ForecastDirection:   summary.ForecastDirection,
		ForecastRiskLevel:   summary.ForecastRiskLevel,
		GoldenHours:         summary.GoldenHours,
		PeakDistraction:     summary.PeakDistraction,
		OptimalFocusMinutes: summary.OptimalFocusMinutes,
		ActiveMinutes:       summary.ActiveMinutes,
		FocusMinutes:        summary.FocusMinutes,
		TargetMinutes:       summary.TargetMinutes,
		ProgressPercent:     summary.ProgressPercent,
		TargetReached:       summary.TargetReached,
		SessionsToday:       summary.SessionsToday,
		TabSwitchCount:      summary.TabSwitchCount,
		LongestFocusMinutes: summary.LongestFocusMinutes,
		QuestsDone:          summary.QuestsDone,
		QuestsTotal:         summary.QuestsTotal,
		QuestsToday:         summary.QuestsToday,
		BaselineReady:       summary.BaselineReady,
		DataDays:            summary.DataDays,
	}
}

// FromCoachInsight memetakan hasil service ke response API.
func FromCoachInsight(result *services.CoachInsightResult) CoachInsightResponse {
	return CoachInsightResponse{
		Insight:      result.Insight,
		Saran:        nonNilStrings(result.Saran),
		Alasan:       nonNilStrings(result.Alasan),
		InputSummary: FromCoachInputSummary(result.InputSummary),
		FallbackUsed: result.FallbackUsed,
		Model:        result.Model,
		LatencyMs:    result.LatencyMs,
		GeneratedAt:  result.GeneratedAt.UTC(),
		Disclaimer:   services.CoachDisclaimer,
	}
}

// FromCoachChat memetakan hasil chat ke response API.
func FromCoachChat(result *services.CoachChatResult) CoachChatResponse {
	out := CoachChatResponse{
		ThreadID:     result.ThreadID,
		Reply:        result.Reply,
		Saran:        nonNilStrings(result.Saran),
		InputSummary: FromCoachInputSummary(result.InputSummary),
		FallbackUsed: result.FallbackUsed,
		Model:        result.Model,
		LatencyMs:    result.LatencyMs,
		CreatedAt:    result.CreatedAt.UTC(),
		Disclaimer:   services.CoachDisclaimer,
	}
	if result.Ticket != nil {
		domains := result.Ticket.Domains
		if domains == nil {
			domains = []string{}
		}
		out.Ticket = &CoachTicketResponse{
			Kind:      result.Ticket.Kind,
			Domains:   domains,
			HandledBy: result.Ticket.HandledBy,
			Reason:    result.Ticket.Reason,
		}
	}
	if result.Safety != nil {
		resources := make([]CoachHelpResourceResponse, 0, len(result.Safety.Resources))
		for _, item := range result.Safety.Resources {
			resources = append(resources, CoachHelpResourceResponse{
				Name:    item.Name,
				Contact: item.Contact,
				Note:    item.Note,
			})
		}
		out.Safety = &CoachSafetyResponse{
			Title:      result.Safety.Title,
			Message:    result.Safety.Message,
			Resources:  resources,
			Disclaimer: result.Safety.Disclaimer,
		}
		if result.Safety.EventID != nil {
			id := result.Safety.EventID.String()
			out.Safety.EventID = &id
		}
	}
	return out
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
