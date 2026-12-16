package insights

import (
	"encoding/json"
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// ScheduleStatus adalah status respons pengguna terhadap jadwal saran.
type ScheduleStatus string

const (
	ScheduleStatusSuggested ScheduleStatus = "suggested"
	ScheduleStatusAccepted  ScheduleStatus = "accepted"
	ScheduleStatusModified  ScheduleStatus = "modified"
	ScheduleStatusDismissed ScheduleStatus = "dismissed"
)

// ScheduleSuggestion memetakan tabel "schedule_suggestions" (X5).
// Unique (user_id, for_date) -> regenerasi artinya upsert.
type ScheduleSuggestion struct {
	ID            uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID        uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:schedule_suggestions_user_id_for_date_key,priority:1" json:"user_id"`
	ForDate       time.Time       `gorm:"type:date;not null;uniqueIndex:schedule_suggestions_user_id_for_date_key,priority:2" json:"for_date"`
	Status        ScheduleStatus  `gorm:"type:text;not null;default:suggested" json:"status"`
	AcceptedSlots json.RawMessage `gorm:"column:accepted_slots;type:jsonb;not null;default:'[]'" json:"accepted_slots,omitempty"`
	GeneratedAt   time.Time       `gorm:"not null;default:now()" json:"generated_at"`
	RespondedAt   *time.Time      `json:"responded_at,omitempty"`
	UpdatedAt     time.Time       `gorm:"not null;default:now()" json:"updated_at"`

	Items []ScheduleItem `gorm:"foreignKey:SuggestionID;constraint:OnDelete:CASCADE" json:"items,omitempty"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (ScheduleSuggestion) TableName() string { return "schedule_suggestions" }
