package checkins

// ActivityCategory adalah kategori tag aktivitas (kolom activity_tags.category).
type ActivityCategory string

const (
	ActivityCategoryGerak   ActivityCategory = "gerak"
	ActivityCategorySosial  ActivityCategory = "sosial"
	ActivityCategoryTidur   ActivityCategory = "tidur"
	ActivityCategoryLayar   ActivityCategory = "layar"
	ActivityCategoryKerja   ActivityCategory = "kerja"
	ActivityCategoryLainnya ActivityCategory = "lainnya"
)

// ActivityTag memetakan tabel katalog "activity_tags".
type ActivityTag struct {
	ID       int16            `gorm:"primaryKey;autoIncrement" json:"id"`
	Code     string           `gorm:"not null;uniqueIndex" json:"code"`
	Label    string           `gorm:"not null" json:"label"`
	Category ActivityCategory `gorm:"type:text;not null" json:"category"`
}

func (ActivityTag) TableName() string { return "activity_tags" }
