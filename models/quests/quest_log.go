package quests

import (
	"encoding/json"
	"time"

	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// QuestSource adalah asal quest diberikan.
type QuestSource string

const (
	QuestSourceDaily     QuestSource = "daily"
	QuestSourceInSession QuestSource = "in_session"
)

// QuestTriggerType adalah pemicu quest muncul.
type QuestTriggerType string

const (
	QuestTriggerDailyPlan    QuestTriggerType = "daily_plan"
	QuestTriggerFatigueIndex QuestTriggerType = "fatigue_index"
	QuestTriggerManual       QuestTriggerType = "manual"
)

// QuestTimeBucket adalah rentang waktu pemberian quest.
type QuestTimeBucket string

const (
	QuestTimeBucketPagi  QuestTimeBucket = "pagi"
	QuestTimeBucketSiang QuestTimeBucket = "siang"
	QuestTimeBucketMalam QuestTimeBucket = "malam"
)

// QuestLogStatus adalah status interaksi pengguna terhadap quest.
type QuestLogStatus string

const (
	QuestLogStatusShown   QuestLogStatus = "shown"
	QuestLogStatusStarted QuestLogStatus = "started"
	QuestLogStatusDone    QuestLogStatus = "done"
	QuestLogStatusLater   QuestLogStatus = "later"
	QuestLogStatusSkipped QuestLogStatus = "skipped"
)

// QuestLog memetakan tabel "quest_log": riwayat quest yang ditampilkan ke pengguna.
// Tabel "interventions" pada PRD digabung ke sini lewat kolom source.
type QuestLog struct {
	ID            uuid.UUID         `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID        uuid.UUID         `gorm:"type:uuid;not null;index:idx_quest_log_user_date,priority:1;index:idx_quest_log_user_quest,priority:1" json:"user_id"`
	QuestID       int16             `gorm:"not null;index:idx_quest_log_user_quest,priority:2" json:"quest_id"`
	ConditionCode *string           `gorm:"type:text" json:"condition_code,omitempty"`
	Source        QuestSource       `gorm:"type:text;not null;default:daily" json:"source"`
	SessionID     *uuid.UUID        `gorm:"type:uuid" json:"session_id,omitempty"`
	TriggerType   *QuestTriggerType `gorm:"type:text" json:"trigger_type,omitempty"`
	IssuedDate    time.Time         `gorm:"type:date;not null;index:idx_quest_log_user_date,priority:2" json:"issued_date"`
	TimeBucket    QuestTimeBucket   `gorm:"type:text;not null" json:"time_bucket"`
	Status        QuestLogStatus    `gorm:"type:text;not null;default:shown" json:"status"`
	ShownAt       time.Time         `gorm:"not null;default:now()" json:"shown_at"`
	RespondedAt   *time.Time        `json:"responded_at,omitempty"`
	StressBefore  *float64          `gorm:"type:numeric(5,2)" json:"stress_before,omitempty"`
	StressAfter   *float64          `gorm:"type:numeric(5,2)" json:"stress_after,omitempty"`
	Reward        *float64          `gorm:"type:numeric(4,3)" json:"reward,omitempty"` // update alpha/beta bandit
	CoachText     *string           `gorm:"type:text" json:"coach_text,omitempty"`
	Explanation   json.RawMessage   `gorm:"type:jsonb" json:"explanation,omitempty"`

	Quest     *Quest              `gorm:"foreignKey:QuestID" json:"quest,omitempty"`
	Condition *ml.ConditionLabel  `gorm:"foreignKey:ConditionCode;references:Code" json:"condition,omitempty"`
	Session   *focus.FocusSession `gorm:"foreignKey:SessionID;constraint:OnDelete:SET NULL" json:"session,omitempty"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (QuestLog) TableName() string { return "quest_log" }
