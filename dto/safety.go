package dto

import (
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
)

// SafetyHelpRequest adalah payload POST /v1/safety/help. Body boleh kosong;
// nilai default adalah tombol manual. `mood_streak` tetap diverifikasi ulang
// di server dan tidak pernah dipercaya dari klien.
type SafetyHelpRequest struct {
	Trigger string `json:"trigger,omitempty"`
}

func (r *SafetyHelpRequest) Normalize() {
	r.Trigger = strings.TrimSpace(r.Trigger)
	if r.Trigger == "" {
		r.Trigger = "manual_button"
	}
}

func (r *SafetyHelpRequest) Validate() error {
	v := utils.NewValidator()
	v.OneOf("trigger", r.Trigger, "manual_button", "mood_streak")
	return v.Err()
}

// SafetyEvidenceResponse menjelaskan pemicu mood_streak dengan angka dan
// tanggal. Tidak ada catatan atau teks pengguna di sini.
type SafetyEvidenceResponse struct {
	ConsecutiveLowMoodDays int      `json:"consecutive_low_mood_days"`
	MoodMax                int16    `json:"mood_max"`
	MinMoodDays            int      `json:"min_mood_days"`
	LowMoodDates           []string `json:"low_mood_dates"`
	Moods                  []int16  `json:"moods"`
	ReferenceDate          string   `json:"reference_date"`
	StressScore            *float64 `json:"stress_score,omitempty"`
	StressP90              *float64 `json:"stress_p90,omitempty"`
	StressWindowDays       int      `json:"stress_window_days"`
	StressDataDays         int      `json:"stress_data_days"`
	MinStressDays          int      `json:"min_stress_days"`
}

// SafetyHelpResponse adalah layar bantuan yang selalu tersedia.
type SafetyHelpResponse struct {
	Title      string                      `json:"title"`
	Message    string                      `json:"message"`
	Resources  []CoachHelpResourceResponse `json:"resources"`
	BypassLLM  bool                        `json:"bypass_llm"`
	Disclaimer string                      `json:"disclaimer"`
}

// SafetyStatusResponse adalah payload GET /v1/safety/status dan
// POST /v1/safety/help.
type SafetyStatusResponse struct {
	Active       bool                    `json:"active"`
	PausedQuests bool                    `json:"paused_quests"`
	Trigger      *string                 `json:"trigger,omitempty"`
	Severity     *string                 `json:"severity,omitempty"`
	EventID      *string                 `json:"event_id,omitempty"`
	Acknowledged bool                    `json:"acknowledged"`
	Help         SafetyHelpResponse      `json:"help"`
	Evidence     *SafetyEvidenceResponse `json:"evidence,omitempty"`
	GeneratedAt  time.Time               `json:"generated_at"`
	Disclaimer   string                  `json:"disclaimer"`
}

// SafetyAckResponse adalah payload acknowledge safety event.
type SafetyAckResponse struct {
	EventID        string    `json:"event_id"`
	AcknowledgedAt time.Time `json:"acknowledged_at"`
	Active         bool      `json:"active"`
	PausedQuests   bool      `json:"paused_quests"`
	Disclaimer     string    `json:"disclaimer"`
}

// FromSafetyStatus memetakan hasil service ke response API.
func FromSafetyStatus(status *services.SafetyStatus) SafetyStatusResponse {
	if status == nil {
		return SafetyStatusResponse{
			Help: SafetyHelpResponse{
				Title:      services.SafetyHelpTitleIdle,
				Message:    services.SafetyHelpMessageIdle(),
				Resources:  fromHelpResources(services.DefaultHelpResources()),
				BypassLLM:  true,
				Disclaimer: services.SafetyDisclaimer,
			},
			Disclaimer: services.SafetyDisclaimer,
		}
	}

	out := SafetyStatusResponse{
		Active:       status.Active,
		PausedQuests: status.PausedQuests,
		Trigger:      status.Trigger,
		Severity:     status.Severity,
		Acknowledged: status.Acknowledged,
		Help: SafetyHelpResponse{
			Title:      status.Help.Title,
			Message:    status.Help.Message,
			Resources:  fromHelpResources(status.Help.Resources),
			BypassLLM:  status.Help.BypassLLM,
			Disclaimer: status.Help.Disclaimer,
		},
		GeneratedAt: status.GeneratedAt.UTC(),
		Disclaimer:  status.Disclaimer,
	}
	if status.EventID != nil {
		id := status.EventID.String()
		out.EventID = &id
	}
	if status.Evidence != nil {
		out.Evidence = &SafetyEvidenceResponse{
			ConsecutiveLowMoodDays: status.Evidence.ConsecutiveLowMoodDays,
			MoodMax:                status.Evidence.MoodMax,
			MinMoodDays:            status.Evidence.MinMoodDays,
			LowMoodDates:           nonNilStrings(status.Evidence.LowMoodDates),
			Moods:                  status.Evidence.Moods,
			ReferenceDate:          status.Evidence.ReferenceDate,
			StressScore:            status.Evidence.StressScore,
			StressP90:              status.Evidence.StressP90,
			StressWindowDays:       status.Evidence.StressWindowDays,
			StressDataDays:         status.Evidence.StressDataDays,
			MinStressDays:          status.Evidence.MinStressDays,
		}
	}
	return out
}

// FromSafetyAck memetakan hasil acknowledge ke response API.
func FromSafetyAck(result *services.SafetyAckResult) SafetyAckResponse {
	return SafetyAckResponse{
		EventID:        result.EventID.String(),
		AcknowledgedAt: result.AcknowledgedAt.UTC(),
		Active:         result.Active,
		PausedQuests:   result.PausedQuests,
		Disclaimer:     services.SafetyDisclaimer,
	}
}

func fromHelpResources(resources []services.HelpResource) []CoachHelpResourceResponse {
	out := make([]CoachHelpResourceResponse, 0, len(resources))
	for _, item := range resources {
		out = append(out, CoachHelpResourceResponse{
			Name:    item.Name,
			Contact: item.Contact,
			Note:    item.Note,
		})
	}
	return out
}
