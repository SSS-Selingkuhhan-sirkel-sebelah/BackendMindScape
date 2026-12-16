// Package activity menyimpan model pelacakan waktu aktif web.
package activity

import (
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// EndReason adalah alasan sesi aktivitas ditutup.
type EndReason string

const (
	EndReasonTabClosed        EndReason = "tab_closed"
	EndReasonHeartbeatTimeout EndReason = "heartbeat_timeout"
	EndReasonDayChanged       EndReason = "day_changed"
	EndReasonManual           EndReason = "manual"
)

// Session memetakan tabel "activity_sessions": satu rentang buka web dari
// login/start sampai tab ditutup. Sesi yang melewati tengah malam dipecah
// menjadi dua baris agar agregasi per tanggal lokal tetap benar.
type Session struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID         uuid.UUID  `gorm:"type:uuid;not null" json:"user_id"`
	SessionDate    time.Time  `gorm:"type:date;not null" json:"session_date"`
	StartedAt      time.Time  `gorm:"not null" json:"started_at"`
	LastSeenAt     time.Time  `gorm:"not null" json:"last_seen_at"`
	EndedAt        *time.Time `json:"ended_at,omitempty"`
	ActiveSeconds  int32      `gorm:"type:integer;not null;default:0" json:"active_seconds"`
	TabSwitchCount int32      `gorm:"type:integer;not null;default:0" json:"tab_switch_count"`
	EndReason      *EndReason `gorm:"type:text" json:"end_reason,omitempty"`
	CreatedAt      time.Time  `gorm:"not null;default:now()" json:"created_at"`
	UpdatedAt      time.Time  `gorm:"not null;default:now()" json:"updated_at"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (Session) TableName() string { return "activity_sessions" }
