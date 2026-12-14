package ml

import (
	"time"

	"github.com/google/uuid"
)

// DailyCondition memetakan tabel "daily_conditions": label kondisi yang terpicu per hari.
// PK gabungan (user_id, summary_date, condition_code) sekaligus FK komposit ke daily_summary
// (lihat DailySummary.Conditions).
type DailyCondition struct {
	UserID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"user_id"`
	SummaryDate   time.Time `gorm:"type:date;primaryKey" json:"summary_date"`
	ConditionCode string    `gorm:"type:text;primaryKey" json:"condition_code"`

	Condition *ConditionLabel `gorm:"foreignKey:ConditionCode;references:Code" json:"condition,omitempty"`
}

func (DailyCondition) TableName() string { return "daily_conditions" }
