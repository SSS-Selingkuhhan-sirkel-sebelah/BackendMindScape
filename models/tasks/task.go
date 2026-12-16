package tasks

import (
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// TaskType adalah kategori tugas (kolom tasks.task_type).
type TaskType string

const (
	TaskTypeDeepWork TaskType = "deep_work"
	TaskTypeStudy    TaskType = "study"
	TaskTypeCreative TaskType = "creative"
	TaskTypeAdmin    TaskType = "admin"
	TaskTypeGeneral  TaskType = "general"
)

// TaskDifficulty adalah tingkat kesulitan tugas (kolom tasks.difficulty).
type TaskDifficulty string

const (
	TaskDifficultyBerat  TaskDifficulty = "berat"
	TaskDifficultySedang TaskDifficulty = "sedang"
	TaskDifficultyRingan TaskDifficulty = "ringan"
)

// TaskStatus adalah status pengerjaan tugas (kolom tasks.status).
type TaskStatus string

const (
	TaskStatusTodo  TaskStatus = "todo"
	TaskStatusDoing TaskStatus = "doing"
	TaskStatusDone  TaskStatus = "done"
)

// Task memetakan tabel "tasks" (Focus Room / F4).
type Task struct {
	ID          uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID      `gorm:"type:uuid;not null;index:idx_tasks_user_status,priority:1;index:idx_tasks_user_for_date,priority:1" json:"user_id"`
	ForDate     *time.Time     `gorm:"column:for_date;type:date;index:idx_tasks_user_for_date,priority:2" json:"for_date,omitempty"`
	ClientID    *string        `gorm:"column:client_id;type:text" json:"client_id,omitempty"`
	Title       string         `gorm:"not null" json:"title"`
	TaskType    TaskType       `gorm:"type:text;not null;default:general" json:"task_type"`
	Difficulty  TaskDifficulty `gorm:"type:text;not null;default:ringan" json:"difficulty"`
	Position    int            `gorm:"not null;default:0;index:idx_tasks_user_for_date,priority:3" json:"position"`
	EstMinutes  *int32         `json:"est_minutes,omitempty"`
	DueDate     *time.Time     `gorm:"type:date" json:"due_date,omitempty"`
	Status      TaskStatus     `gorm:"type:text;not null;default:todo;index:idx_tasks_user_status,priority:2" json:"status"`
	CompletedAt *time.Time     `json:"completed_at,omitempty"`
	CreatedAt   time.Time      `gorm:"not null;default:now()" json:"created_at"`
	UpdatedAt   time.Time      `gorm:"not null;default:now()" json:"updated_at"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (Task) TableName() string { return "tasks" }
