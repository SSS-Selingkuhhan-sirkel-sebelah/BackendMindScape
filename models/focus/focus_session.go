package focus

import (
	"time"

	"github.com/ehanz12/BackendMindScape/models/tasks"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// EndReason adalah alasan sesi fokus berakhir (kolom focus_sessions.end_reason).
type EndReason string

const (
	EndReasonCompleted   EndReason = "completed"
	EndReasonInterrupted EndReason = "interrupted"
	EndReasonAbandoned   EndReason = "abandoned"
)

// FocusSession memetakan tabel "focus_sessions".
type FocusSession struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID         uuid.UUID  `gorm:"type:uuid;not null;index:idx_focus_sessions_user_time,priority:1" json:"user_id"`
	TaskID         *uuid.UUID `gorm:"type:uuid;index" json:"task_id,omitempty"`
	StartedAt      time.Time  `gorm:"not null;index:idx_focus_sessions_user_time,priority:2,sort:desc" json:"started_at"`
	EndedAt        *time.Time `json:"ended_at,omitempty"`
	PlannedMinutes *int32     `gorm:"type:integer" json:"planned_minutes,omitempty"`
	EndReason      *EndReason `gorm:"type:text" json:"end_reason,omitempty"`
	SelfRating     *int16     `gorm:"type:smallint" json:"self_rating,omitempty"` // 1..5

	Task *tasks.Task `gorm:"foreignKey:TaskID;constraint:OnDelete:SET NULL" json:"task,omitempty"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (FocusSession) TableName() string { return "focus_sessions" }
