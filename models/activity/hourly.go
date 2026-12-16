package activity

import (
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// Hourly memetakan tabel "activity_hourly": agregat per tanggal lokal dan jam.
// Hanya angka agregat (detik aktif dan jumlah pindah tab), tanpa data mentah.
type Hourly struct {
	UserID         uuid.UUID `gorm:"type:uuid;primaryKey" json:"user_id"`
	ActivityDate   time.Time `gorm:"type:date;primaryKey" json:"activity_date"`
	Hour           int16     `gorm:"type:smallint;primaryKey" json:"hour"` // 0..23
	ActiveSeconds  int32     `gorm:"type:integer;not null;default:0" json:"active_seconds"`
	TabSwitchCount int32     `gorm:"type:integer;not null;default:0" json:"tab_switch_count"`
	UpdatedAt      time.Time `gorm:"not null;default:now()" json:"updated_at"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (Hourly) TableName() string { return "activity_hourly" }
