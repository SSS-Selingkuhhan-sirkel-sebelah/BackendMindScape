package ml

import (
	"encoding/json"
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// FocusClusterLabel adalah label klaster Focus DNA.
type FocusClusterLabel string

const (
	FocusClusterJamEmas FocusClusterLabel = "jam_emas"
	FocusClusterStabil  FocusClusterLabel = "stabil"
	FocusClusterLesu    FocusClusterLabel = "lesu"
)

// FocusCluster memetakan tabel "focus_clusters": hasil K-Means (Focus DNA).
type FocusCluster struct {
	ID              uuid.UUID         `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID          uuid.UUID         `gorm:"type:uuid;not null;uniqueIndex:focus_clusters_user_id_run_at_cluster_idx_key,priority:1;index:idx_focus_clusters_current" json:"user_id"`
	RunAt           time.Time         `gorm:"not null;default:now();uniqueIndex:focus_clusters_user_id_run_at_cluster_idx_key,priority:2" json:"run_at"`
	IsCurrent       bool              `gorm:"not null;default:true" json:"is_current"`
	K               int16             `gorm:"type:smallint;not null" json:"k"` // 2..4
	Silhouette      *float64          `gorm:"type:numeric(4,3)" json:"silhouette,omitempty"`
	ClusterIdx      int16             `gorm:"type:smallint;not null;uniqueIndex:focus_clusters_user_id_run_at_cluster_idx_key,priority:3" json:"cluster_idx"`
	Label           FocusClusterLabel `gorm:"type:text;not null" json:"label"`
	PeakHours       Int16Array        `gorm:"type:smallint[];not null" json:"peak_hours"`
	AvgFocusMinutes *float64          `gorm:"type:numeric(5,1)" json:"avg_focus_minutes,omitempty"`
	AvgFocusScore   *float64          `gorm:"type:numeric(5,2)" json:"avg_focus_score,omitempty"`
	Centroid        json.RawMessage   `gorm:"type:jsonb" json:"centroid,omitempty"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (FocusCluster) TableName() string { return "focus_clusters" }
