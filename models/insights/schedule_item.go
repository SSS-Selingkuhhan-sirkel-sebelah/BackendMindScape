package insights

import (
	"time"

	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/models/tasks"
	"github.com/google/uuid"
)

// ScheduleItem memetakan tabel "schedule_items": slot jadwal per suggestions.
type ScheduleItem struct {
	ID           uuid.UUID             `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	SuggestionID uuid.UUID             `gorm:"type:uuid;not null;index:idx_schedule_items_suggestion" json:"suggestion_id"`
	TaskID       uuid.UUID             `gorm:"type:uuid;not null" json:"task_id"`
	SlotStart    time.Time             `gorm:"not null" json:"slot_start"`
	SlotEnd      time.Time             `gorm:"not null" json:"slot_end"`
	ClusterLabel *ml.FocusClusterLabel `gorm:"type:text" json:"cluster_label,omitempty"` // jam_emas | stabil | lesu
	Position     int16                 `gorm:"type:smallint;not null;default:0" json:"position"`

	Suggestion *ScheduleSuggestion `gorm:"foreignKey:SuggestionID;constraint:OnDelete:CASCADE" json:"suggestion,omitempty"`
	Task       *tasks.Task         `gorm:"foreignKey:TaskID;constraint:OnDelete:CASCADE" json:"task,omitempty"`
}

func (ScheduleItem) TableName() string { return "schedule_items" }
