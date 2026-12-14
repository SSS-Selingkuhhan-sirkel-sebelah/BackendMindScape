package checkins

import (
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// Checkin memetakan tabel "checkins": check-in harian (F3).
// Unique (user_id, checkin_date) -> mengisi ulang hari yang sama artinya upsert.
type Checkin struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:checkins_user_id_checkin_date_key,priority:1" json:"user_id"`
	CheckinDate time.Time `gorm:"type:date;not null;uniqueIndex:checkins_user_id_checkin_date_key,priority:2" json:"checkin_date"`
	Mood        int16     `gorm:"type:smallint;not null" json:"mood"`             // 1..5
	Energy      *int16    `gorm:"type:smallint" json:"energy,omitempty"`          // 1..5
	StressSelf  *int16    `gorm:"type:smallint" json:"stress_self,omitempty"`     // 1..5
	SleepHours  *float64  `gorm:"type:numeric(3,1)" json:"sleep_hours,omitempty"` // 0..24
	Note        *string   `json:"note,omitempty"`                                 // data sensitif
	CreatedAt   time.Time `gorm:"not null;default:now()" json:"created_at"`
	UpdatedAt   time.Time `gorm:"not null;default:now()" json:"updated_at"`

	Tags []ActivityTag `gorm:"many2many:checkin_tags;joinForeignKey:CheckinID;joinReferences:TagID" json:"tags,omitempty"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (Checkin) TableName() string { return "checkins" }
