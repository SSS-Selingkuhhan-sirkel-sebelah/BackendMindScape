package quests

import (
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// BanditArm memetakan tabel "bandit_arms": state Thompson Sampling.
// PK gabungan (user_id, quest_id, time_bucket).
type BanditArm struct {
	UserID     uuid.UUID       `gorm:"type:uuid;primaryKey" json:"user_id"`
	QuestID    int16           `gorm:"primaryKey" json:"quest_id"`
	TimeBucket QuestTimeBucket `gorm:"type:text;primaryKey" json:"time_bucket"`
	Alpha      float64         `gorm:"type:numeric(8,3);not null;default:1" json:"alpha"`
	Beta       float64         `gorm:"type:numeric(8,3);not null;default:1" json:"beta"`
	Pulls      int32           `gorm:"type:integer;not null;default:0" json:"pulls"`
	UpdatedAt  time.Time       `gorm:"not null;default:now()" json:"updated_at"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (BanditArm) TableName() string { return "bandit_arms" }
