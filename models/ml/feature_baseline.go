package ml

import (
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// BaselineFeature adalah nama fitur yang punya baseline personal (EWMA).
type BaselineFeature string

const (
	BaselineTypingWPM      BaselineFeature = "typing_wpm"
	BaselineErrorRate      BaselineFeature = "error_rate"
	BaselinePauseMsMedian  BaselineFeature = "pause_ms_median"
	BaselineTabLeaveCount  BaselineFeature = "tab_leave_count"
	BaselineIdleRatio      BaselineFeature = "idle_ratio"
	BaselineScrollVelocity BaselineFeature = "scroll_velocity"
)

// FeatureBaseline memetakan tabel "feature_baselines" (PK gabungan user_id + feature).
type FeatureBaseline struct {
	UserID    uuid.UUID       `gorm:"type:uuid;primaryKey" json:"user_id"`
	Feature   BaselineFeature `gorm:"type:text;primaryKey" json:"feature"`
	EWMAMean  float64         `gorm:"column:ewma_mean;type:double precision;not null" json:"ewma_mean"`
	EWMAVar   float64         `gorm:"column:ewma_var;type:double precision;not null" json:"ewma_var"`
	NObs      int32           `gorm:"column:n_obs;type:integer;not null;default:0" json:"n_obs"`
	NDays     int32           `gorm:"column:n_days;type:integer;not null;default:0" json:"n_days"`
	UpdatedAt time.Time       `gorm:"not null;default:now()" json:"updated_at"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (FeatureBaseline) TableName() string { return "feature_baselines" }
