package focus

import (
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// FeatureWindow memetakan tabel "feature_windows": agregat sinyal per jendela waktu.
// Isi ketikan, URL, dan nama situs TIDAK pernah disimpan.
type FeatureWindow struct {
	ID             int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID         uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:feature_windows_user_id_window_start_key,priority:1" json:"user_id"`
	SessionID      *uuid.UUID `gorm:"type:uuid;index" json:"session_id,omitempty"`
	WindowStart    time.Time  `gorm:"not null;uniqueIndex:feature_windows_user_id_window_start_key,priority:2" json:"window_start"`
	WindowEnd      time.Time  `gorm:"not null" json:"window_end"`
	HourOfDay      int16      `gorm:"type:smallint;not null" json:"hour_of_day"` // jam lokal pengguna 0..23
	TypingWPM      *float64   `gorm:"type:numeric(6,2)" json:"typing_wpm,omitempty"`
	ErrorRate      *float64   `gorm:"type:numeric(5,4)" json:"error_rate,omitempty"`
	PauseMsMedian  *int32     `gorm:"type:integer" json:"pause_ms_median,omitempty"`
	TabLeaveCount  int32      `gorm:"type:integer;not null;default:0" json:"tab_leave_count"`
	IdleRatio      *float64   `gorm:"type:numeric(5,4)" json:"idle_ratio,omitempty"`
	ScrollVelocity *float64   `gorm:"type:numeric(8,2)" json:"scroll_velocity,omitempty"`
	TaskType       *string    `gorm:"type:text" json:"task_type,omitempty"`

	Session *FocusSession `gorm:"foreignKey:SessionID;constraint:OnDelete:SET NULL" json:"session,omitempty"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (FeatureWindow) TableName() string { return "feature_windows" }
