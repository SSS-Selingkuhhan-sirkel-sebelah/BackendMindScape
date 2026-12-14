package quests

import (
	"time"
)

// QuestCategory adalah kategori quest (kolom quests.category).
type QuestCategory string

const (
	QuestCategoryNapas         QuestCategory = "napas"
	QuestCategoryGerak         QuestCategory = "gerak"
	QuestCategoryIstirahatMata QuestCategory = "istirahat_mata"
	QuestCategoryRefleksi      QuestCategory = "refleksi"
	QuestCategoryPerencanaan   QuestCategory = "perencanaan"
	QuestCategoryTidur         QuestCategory = "tidur"
	QuestCategorySosial        QuestCategory = "sosial"
	QuestCategoryPemeliharaan  QuestCategory = "pemeliharaan"
)

// Quest memetakan tabel katalog "quests" (Recharge Quests / X1).
type Quest struct {
	ID           int16         `gorm:"primaryKey;autoIncrement" json:"id"`
	Code         string        `gorm:"not null;uniqueIndex" json:"code"`
	Title        string        `gorm:"not null" json:"title"`
	Description  string        `gorm:"not null" json:"description"`
	Category     QuestCategory `gorm:"type:text;not null" json:"category"`
	DurationMin  int16         `gorm:"column:duration_min;type:smallint;not null" json:"duration_min"`
	FallbackText string        `gorm:"not null" json:"fallback_text"` // template bila LLM gagal
	IsActive     bool          `gorm:"not null;default:true" json:"is_active"`
	CreatedAt    time.Time     `gorm:"not null;default:now()" json:"created_at"`
}

func (Quest) TableName() string { return "quests" }
