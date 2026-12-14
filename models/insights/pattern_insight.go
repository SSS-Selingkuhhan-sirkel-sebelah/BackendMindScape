package insights

import (
	"encoding/json"
	"time"

	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// PatternOutcome adalah variabel hasil pada pattern insight.
type PatternOutcome string

const (
	PatternOutcomeFocusNextDay PatternOutcome = "focus_next_day"
	PatternOutcomeMoodNextDay  PatternOutcome = "mood_next_day"
)

// PatternMethod adalah metode statistik yang dipakai.
type PatternMethod string

const (
	PatternMethodSpearman         PatternMethod = "spearman"
	PatternMethodLinearRegression PatternMethod = "linear_regression"
)

// PatternInsight memetakan tabel "pattern_insights" (X4). Minimal 8 pasang data.
type PatternInsight struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID       `gorm:"type:uuid;not null;index:idx_pattern_insights_current" json:"user_id"`
	Factor      string          `gorm:"not null" json:"factor"` // mis. 'sleep_hours', 'tag:olahraga_ringan'
	Outcome     PatternOutcome  `gorm:"type:text;not null" json:"outcome"`
	Method      PatternMethod   `gorm:"type:text;not null" json:"method"`
	Coefficient *float64        `gorm:"type:numeric(6,3)" json:"coefficient,omitempty"`
	EffectSize  *float64        `gorm:"type:numeric(8,3)" json:"effect_size,omitempty"`
	NPairs      int32           `gorm:"column:n_pairs;type:integer;not null" json:"n_pairs"`
	Confidence  *ml.Confidence  `gorm:"type:text" json:"confidence,omitempty"`
	Summary     json.RawMessage `gorm:"type:jsonb" json:"summary,omitempty"`
	IsCurrent   bool            `gorm:"not null;default:true" json:"is_current"`
	ComputedAt  time.Time       `gorm:"not null;default:now()" json:"computed_at"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (PatternInsight) TableName() string { return "pattern_insights" }
