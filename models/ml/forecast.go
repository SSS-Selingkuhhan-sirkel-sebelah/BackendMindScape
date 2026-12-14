package ml

import (
	"encoding/json"
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// ForecastMethod adalah metode forecast burnout.
type ForecastMethod string

const (
	ForecastMethodHoltWinters ForecastMethod = "holt_winters"
	ForecastMethodLinear      ForecastMethod = "linear"
)

// Forecast memetakan tabel "forecasts": prediksi burnout 7 hari.
type Forecast struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:forecasts_user_id_generated_on_target_date_key,priority:1" json:"user_id"`
	GeneratedOn time.Time       `gorm:"type:date;not null;uniqueIndex:forecasts_user_id_generated_on_target_date_key,priority:2" json:"generated_on"`
	TargetDate  time.Time       `gorm:"type:date;not null;uniqueIndex:forecasts_user_id_generated_on_target_date_key,priority:3" json:"target_date"`
	BurnoutRisk float64         `gorm:"type:numeric(4,3);not null" json:"burnout_risk"`
	RiskLower   *float64        `gorm:"type:numeric(4,3)" json:"risk_lower,omitempty"`
	RiskUpper   *float64        `gorm:"type:numeric(4,3)" json:"risk_upper,omitempty"`
	Method      ForecastMethod  `gorm:"type:text;not null" json:"method"`
	Drivers     json.RawMessage `gorm:"type:jsonb;not null;default:'[]'" json:"drivers"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (Forecast) TableName() string { return "forecasts" }
