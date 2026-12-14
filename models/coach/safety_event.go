package coach

import (
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// SafetyTriggerType adalah pemicu safety event.
type SafetyTriggerType string

const (
	SafetyTriggerMoodStreak   SafetyTriggerType = "mood_streak"
	SafetyTriggerKeyword      SafetyTriggerType = "keyword"
	SafetyTriggerManualButton SafetyTriggerType = "manual_button"
)

// SafetySeverity adalah tingkat keparahan safety event.
type SafetySeverity string

const (
	SafetySeverityWaspada SafetySeverity = "waspada"
	SafetySeverityTinggi  SafetySeverity = "tinggi"
)

// SafetyEvent memetakan tabel "safety_events" (safety net F8).
type SafetyEvent struct {
	ID             uuid.UUID         `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID         uuid.UUID         `gorm:"type:uuid;not null;index:idx_safety_events_user,priority:1" json:"user_id"`
	TriggerType    SafetyTriggerType `gorm:"type:text;not null" json:"trigger_type"`
	MatchedRule    *string           `gorm:"type:text" json:"matched_rule,omitempty"` // nama aturan, BUKAN teks pengguna
	Severity       SafetySeverity    `gorm:"type:text;not null" json:"severity"`
	HelpShownAt    time.Time         `gorm:"not null;default:now();index:idx_safety_events_user,priority:2,sort:desc" json:"help_shown_at"`
	AcknowledgedAt *time.Time        `json:"acknowledged_at,omitempty"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (SafetyEvent) TableName() string { return "safety_events" }
