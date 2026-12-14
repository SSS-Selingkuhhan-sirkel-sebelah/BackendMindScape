package checkins

import "github.com/google/uuid"

// CheckinTag memetakan tabel pivot "checkin_tags" (PK gabungan checkin_id + tag_id).
// Model ini dipakai bila butuh query langsung ke tabel pivot.
type CheckinTag struct {
	CheckinID uuid.UUID `gorm:"type:uuid;primaryKey" json:"checkin_id"`
	TagID     int16     `gorm:"primaryKey" json:"tag_id"`

	Checkin *Checkin     `gorm:"foreignKey:CheckinID;constraint:OnDelete:CASCADE" json:"checkin,omitempty"`
	Tag     *ActivityTag `gorm:"foreignKey:TagID" json:"tag,omitempty"`
}

func (CheckinTag) TableName() string { return "checkin_tags" }
