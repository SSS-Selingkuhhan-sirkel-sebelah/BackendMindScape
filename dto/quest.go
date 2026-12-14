package dto

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// QuestRespondRequest adalah payload POST /v1/quests/:id/respond.
type QuestRespondRequest struct {
	Action string `json:"action"`
}

// QuestFeedbackRequest adalah payload POST /v1/feedback. `quest_log_id`
// merujuk baris quest_log yang ditampilkan hari ini.
type QuestFeedbackRequest struct {
	QuestLogID string `json:"quest_log_id"`
	Action     string `json:"action"`
}

func normalizeQuestAction(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "mulai":
		return "started"
	case "nanti":
		return "later"
	case "lewati":
		return "skipped"
	case "selesai":
		return "done"
	default:
		return strings.ToLower(strings.TrimSpace(value))
	}
}

func (r *QuestRespondRequest) Normalize() {
	r.Action = normalizeQuestAction(r.Action)
}

func (r *QuestRespondRequest) Validate() error {
	v := utils.NewValidator()
	v.OneOf("action", r.Action, "started", "later", "skipped", "done")
	return v.Err()
}

func (r *QuestFeedbackRequest) Normalize() {
	r.QuestLogID = strings.TrimSpace(r.QuestLogID)
	r.Action = normalizeQuestAction(r.Action)
}

func (r *QuestFeedbackRequest) Validate() error {
	v := utils.NewValidator()
	v.Required("quest_log_id", r.QuestLogID)
	if r.QuestLogID != "" {
		if _, err := uuid.Parse(r.QuestLogID); err != nil {
			v.Add("quest_log_id", "format UUID tidak valid")
		}
	}
	v.OneOf("action", r.Action, "started", "later", "skipped", "done")
	return v.Err()
}

// QuestItemResponse adalah satu kartu quest hari ini.
type QuestItemResponse struct {
	LogID         string          `json:"log_id"`
	QuestID       int16           `json:"quest_id"`
	Code          string          `json:"code"`
	Title         string          `json:"title"`
	Description   string          `json:"description"`
	Category      string          `json:"category"`
	DurationMin   int16           `json:"duration_min"`
	Status        string          `json:"status"`
	CoachText     string          `json:"coach_text"`
	Explanation   json.RawMessage `json:"explanation"`
	Reward        *float64        `json:"reward,omitempty"`
	RespondedAt   *time.Time      `json:"responded_at,omitempty"`
	ConditionCode *string         `json:"condition_code,omitempty"`
}

// QuestTodayResponse adalah payload GET /v1/quests/today.
type QuestTodayResponse struct {
	Date           string              `json:"date"`
	TimeBucket     string              `json:"time_bucket"`
	PausedBySafety bool                `json:"paused_by_safety"`
	Conditions     []string            `json:"conditions"`
	Quests         []QuestItemResponse `json:"quests"`
	Limit          int                 `json:"limit"`
	Disclaimer     string              `json:"disclaimer"`
}

// BanditResponse menampilkan state Thompson Sampling setelah respons.
type BanditResponse struct {
	Alpha float64 `json:"alpha"`
	Beta  float64 `json:"beta"`
	Pulls int32   `json:"pulls"`
}

// QuestRespondResponse adalah payload respons quest.
type QuestRespondResponse struct {
	LogID       string          `json:"log_id"`
	QuestID     int16           `json:"quest_id"`
	Status      string          `json:"status"`
	Reward      *float64        `json:"reward,omitempty"`
	RespondedAt *time.Time      `json:"responded_at,omitempty"`
	Bandit      *BanditResponse `json:"bandit,omitempty"`
	Disclaimer  string          `json:"disclaimer"`
}

// FromQuestToday memetakan hasil service ke response API.
func FromQuestToday(result *services.QuestTodayResult) QuestTodayResponse {
	out := QuestTodayResponse{
		Date:           result.Date.Format("2006-01-02"),
		TimeBucket:     string(result.TimeBucket),
		PausedBySafety: result.PausedBySafety,
		Conditions:     nonNilStrings(result.Conditions),
		Quests:         make([]QuestItemResponse, 0, len(result.Items)),
		Limit:          services.QuestDailyLimit,
		Disclaimer:     services.QuestDisclaimer,
	}
	for _, item := range result.Items {
		out.Quests = append(out.Quests, QuestItemResponse{
			LogID:         item.LogID.String(),
			QuestID:       item.Quest.ID,
			Code:          item.Quest.Code,
			Title:         item.Quest.Title,
			Description:   item.Quest.Description,
			Category:      string(item.Quest.Category),
			DurationMin:   item.Quest.DurationMin,
			Status:        string(item.Status),
			CoachText:     item.CoachText,
			Explanation:   item.Explanation,
			Reward:        item.Reward,
			RespondedAt:   item.RespondedAt,
			ConditionCode: item.ConditionCode,
		})
	}
	return out
}

// FromQuestRespond memetakan hasil respons quest.
func FromQuestRespond(result *services.QuestRespondResult) QuestRespondResponse {
	out := QuestRespondResponse{
		LogID:       result.Log.ID.String(),
		QuestID:     result.Log.QuestID,
		Status:      string(result.Log.Status),
		Reward:      result.Log.Reward,
		RespondedAt: result.Log.RespondedAt,
		Disclaimer:  services.QuestDisclaimer,
	}
	if result.Arm != nil {
		out.Bandit = &BanditResponse{
			Alpha: result.Arm.Alpha,
			Beta:  result.Arm.Beta,
			Pulls: result.Arm.Pulls,
		}
	}
	return out
}
