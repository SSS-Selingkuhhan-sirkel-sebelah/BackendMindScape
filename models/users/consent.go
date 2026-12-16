package users

import (
	"time"

	"github.com/google/uuid"
)

// ConsentSignal adalah sinyal yang boleh/tidak boleh dikumpulkan (consent).
type ConsentSignal string

const (
	ConsentSignalTypingDynamics ConsentSignal = "typing_dynamics"
	ConsentSignalTabActivity    ConsentSignal = "tab_activity"
	ConsentSignalIdleActivity   ConsentSignal = "idle_activity"
	ConsentSignalScrollActivity ConsentSignal = "scroll_activity"
	ConsentSignalCheckinData    ConsentSignal = "checkin_data"
	ConsentSignalCoachLLM       ConsentSignal = "coach_llm"
	ConsentSignalFocusNotes     ConsentSignal = "focus_notes"
)

// Consent memetakan tabel "consents" (PK gabungan user_id + signal).
type Consent struct {
	UserID        uuid.UUID     `gorm:"type:uuid;primaryKey" json:"user_id"`
	Signal        ConsentSignal `gorm:"type:text;primaryKey" json:"signal"`
	Granted       bool          `gorm:"not null" json:"granted"`
	PolicyVersion string        `gorm:"not null;default:v1" json:"policy_version"`
	GrantedAt     *time.Time    `json:"granted_at,omitempty"`
	RevokedAt     *time.Time    `json:"revoked_at,omitempty"`
	UpdatedAt     time.Time     `gorm:"not null;default:now()" json:"updated_at"`

	User User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (Consent) TableName() string { return "consents" }
