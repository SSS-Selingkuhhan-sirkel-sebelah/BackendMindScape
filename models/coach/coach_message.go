package coach

import (
	"encoding/json"
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// CoachMessageKind adalah jenis pesan coach.
type CoachMessageKind string

const (
	CoachMessageDailyInsight     CoachMessageKind = "daily_insight"
	CoachMessageChat             CoachMessageKind = "chat"
	CoachMessageWeeklyReflection CoachMessageKind = "weekly_reflection"
	CoachMessageQuestText        CoachMessageKind = "quest_text"
)

// CoachMessageRole adalah peran pengirim pesan.
type CoachMessageRole string

const (
	CoachMessageRoleUser      CoachMessageRole = "user"
	CoachMessageRoleAssistant CoachMessageRole = "assistant"
)

// CoachMessage memetakan tabel "coach_messages" (AI Coach F7).
type CoachMessage struct {
	ID           uuid.UUID        `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID       uuid.UUID        `gorm:"type:uuid;not null;index:idx_coach_messages_user_time,priority:1" json:"user_id"`
	ThreadID     uuid.UUID        `gorm:"type:uuid;not null;default:gen_random_uuid()" json:"thread_id"`
	Kind         CoachMessageKind `gorm:"type:text;not null" json:"kind"`
	Role         CoachMessageRole `gorm:"type:text;not null" json:"role"`
	Content      string           `gorm:"not null" json:"content"`
	InputSummary json.RawMessage  `gorm:"type:jsonb" json:"input_summary,omitempty"`
	Model        *string          `gorm:"type:text" json:"model,omitempty"`
	LatencyMs    *int32           `gorm:"column:latency_ms;type:integer" json:"latency_ms,omitempty"`
	FallbackUsed bool             `gorm:"not null;default:false" json:"fallback_used"`
	CreatedAt    time.Time        `gorm:"not null;default:now();index:idx_coach_messages_user_time,priority:2,sort:desc" json:"created_at"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (CoachMessage) TableName() string { return "coach_messages" }
