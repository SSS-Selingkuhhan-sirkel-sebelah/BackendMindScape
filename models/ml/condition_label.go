package ml

// ConditionLabel memetakan tabel lookup "condition_labels".
type ConditionLabel struct {
	Code            string `gorm:"type:text;primaryKey" json:"code"`
	Description     string `gorm:"not null" json:"description"`
	RuleDescription string `gorm:"not null" json:"rule_description"`
}

func (ConditionLabel) TableName() string { return "condition_labels" }
