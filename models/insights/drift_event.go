package insights

import (
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// DriftMetric adalah metrik yang dipantau untuk drift.
type DriftMetric string

const (
	DriftMetricStress DriftMetric = "stress"
	DriftMetricFocus  DriftMetric = "focus"
)

// DriftDirection adalah arah perubahan metrik.
type DriftDirection string

const (
	DriftDirectionMemburuk DriftDirection = "memburuk"
	DriftDirectionMembaik  DriftDirection = "membaik"
)

// DriftSeverity adalah tingkat keparahan drift.
type DriftSeverity string

const (
	DriftSeverityRingan DriftSeverity = "ringan"
	DriftSeveritySedang DriftSeverity = "sedang"
	DriftSeverityTinggi DriftSeverity = "tinggi"
)

// DriftEvent memetakan tabel "drift_events" (X3).
type DriftEvent struct {
	ID             uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID         uuid.UUID      `gorm:"type:uuid;not null;uniqueIndex:drift_events_user_id_metric_started_on_key,priority:1" json:"user_id"`
	Metric         DriftMetric    `gorm:"type:text;not null;uniqueIndex:drift_events_user_id_metric_started_on_key,priority:2" json:"metric"`
	Direction      DriftDirection `gorm:"type:text;not null" json:"direction"`
	StartedOn      time.Time      `gorm:"type:date;not null;uniqueIndex:drift_events_user_id_metric_started_on_key,priority:3" json:"started_on"`
	DetectedOn     time.Time      `gorm:"type:date;not null" json:"detected_on"`
	DurationDays   *int32         `gorm:"type:integer" json:"duration_days,omitempty"`
	CusumValue     *float64       `gorm:"type:numeric(8,3)" json:"cusum_value,omitempty"`
	Severity       *DriftSeverity `gorm:"type:text" json:"severity,omitempty"`
	AcknowledgedAt *time.Time     `json:"acknowledged_at,omitempty"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (DriftEvent) TableName() string { return "drift_events" }
