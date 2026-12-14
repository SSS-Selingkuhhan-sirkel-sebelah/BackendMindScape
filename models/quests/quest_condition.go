package quests

import (
	"github.com/ehanz12/BackendMindScape/models/ml"
)

// QuestCondition memetakan tabel "quest_conditions": quest cocok untuk kondisi apa.
// PK gabungan (quest_id, condition_code).
type QuestCondition struct {
	QuestID       int16  `gorm:"primaryKey" json:"quest_id"`
	ConditionCode string `gorm:"type:text;primaryKey" json:"condition_code"`

	Quest     *Quest             `gorm:"foreignKey:QuestID;constraint:OnDelete:CASCADE" json:"quest,omitempty"`
	Condition *ml.ConditionLabel `gorm:"foreignKey:ConditionCode;references:Code" json:"condition,omitempty"`
}

func (QuestCondition) TableName() string { return "quest_conditions" }
