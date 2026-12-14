package ml

import (
	"encoding/json"
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// Confidence adalah tingkat keyakinan hasil (dipakai beberapa tabel ML).
type Confidence string

const (
	ConfidenceRendah Confidence = "rendah"
	ConfidenceSedang Confidence = "sedang"
	ConfidenceTinggi Confidence = "tinggi"
)

// DailySummary memetakan tabel "daily_summary": ringkasan harian hasil ML.
type DailySummary struct {
	ID             uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID         uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:daily_summary_user_id_summary_date_key,priority:1" json:"user_id"`
	SummaryDate    time.Time       `gorm:"type:date;not null;uniqueIndex:daily_summary_user_id_summary_date_key,priority:2" json:"summary_date"`
	StressScore    *float64        `gorm:"type:numeric(5,2)" json:"stress_score,omitempty"`
	FocusScore     *float64        `gorm:"type:numeric(5,2)" json:"focus_score,omitempty"`
	SleepHours     *float64        `gorm:"type:numeric(3,1)" json:"sleep_hours,omitempty"`
	MoodAvg        *float64        `gorm:"type:numeric(3,2)" json:"mood_avg,omitempty"`
	DeviationSigma *float64        `gorm:"type:numeric(5,2)" json:"deviation_sigma,omitempty"`
	TopFactors     json.RawMessage `gorm:"type:jsonb;not null;default:'[]'" json:"top_factors"`
	BaselineReady  bool            `gorm:"not null;default:false" json:"baseline_ready"`
	DataDays       int32           `gorm:"type:integer;not null;default:0" json:"data_days"`
	Confidence     *Confidence     `gorm:"type:text" json:"confidence,omitempty"`
	ComputedAt     time.Time       `gorm:"not null;default:now()" json:"computed_at"`

	// FK komposit (user_id, summary_date) -> daily_conditions(user_id, summary_date)
	Conditions []DailyCondition `gorm:"foreignKey:UserID,SummaryDate;references:UserID,SummaryDate;constraint:OnDelete:CASCADE" json:"conditions,omitempty"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (DailySummary) TableName() string { return "daily_summary" }
