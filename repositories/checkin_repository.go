package repositories

import (
	"context"
	"time"

	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CheckinRepository mengelola tabel checkins + checkin_tags.
type CheckinRepository struct {
	db *gorm.DB
}

func NewCheckinRepository(db *gorm.DB) *CheckinRepository {
	return &CheckinRepository{db: db}
}

// WithTx mengembalikan repository yang memakai transaksi tertentu.
func (r *CheckinRepository) WithTx(tx *gorm.DB) *CheckinRepository {
	return &CheckinRepository{db: tx}
}

// FindTagsByCodes mengambil katalog tag berdasarkan kode.
func (r *CheckinRepository) FindTagsByCodes(ctx context.Context, codes []string) ([]checkins.ActivityTag, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	var rows []checkins.ActivityTag
	err := r.db.WithContext(ctx).Where("code IN ?", codes).Find(&rows).Error
	return rows, err
}

// ListTags mengambil seluruh katalog tag aktivitas.
func (r *CheckinRepository) ListTags(ctx context.Context) ([]checkins.ActivityTag, error) {
	var rows []checkins.ActivityTag
	err := r.db.WithContext(ctx).Order("id ASC").Find(&rows).Error
	return rows, err
}

// checkinTag adalah baris join checkin_tags.
type checkinTag struct {
	CheckinID uuid.UUID `gorm:"column:checkin_id;primaryKey"`
	TagID     int16     `gorm:"column:tag_id;primaryKey"`
}

func (checkinTag) TableName() string { return "checkin_tags" }

// Upsert menyimpan check-in berdasarkan (user_id, checkin_date).
// Mengisi ulang tanggal yang sama akan memperbarui baris dan mengganti tag.
// Nilai created=false berarti baris sudah ada dan diperbarui.
func (r *CheckinRepository) Upsert(ctx context.Context, row *checkins.Checkin, tags []checkins.ActivityTag) (bool, error) {
	created := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		row.UpdatedAt = now

		var existing checkins.Checkin
		err := tx.Select("id", "created_at").
			Where("user_id = ? AND checkin_date = ?", row.UserID, row.CheckinDate).
			First(&existing).Error
		switch {
		case err == nil:
			row.ID = existing.ID
			row.CreatedAt = existing.CreatedAt
			if err := tx.Model(&checkins.Checkin{}).
				Where("id = ?", existing.ID).
				Updates(map[string]any{
					"mood":        row.Mood,
					"energy":      row.Energy,
					"stress_self": row.StressSelf,
					"sleep_hours": row.SleepHours,
					"note":        row.Note,
					"updated_at":  now,
				}).Error; err != nil {
				return err
			}
		case err == gorm.ErrRecordNotFound:
			created = true
			row.ID = uuid.New()
			row.CreatedAt = now
			if err := tx.Create(row).Error; err != nil {
				return err
			}
		default:
			return err
		}

		// Ganti seluruh tag agar upsert bersifat idempoten.
		if err := tx.Exec(`DELETE FROM checkin_tags WHERE checkin_id = ?`, row.ID).Error; err != nil {
			return err
		}
		if len(tags) > 0 {
			links := make([]checkinTag, 0, len(tags))
			for _, tag := range tags {
				links = append(links, checkinTag{CheckinID: row.ID, TagID: tag.ID})
			}
			if err := tx.Create(&links).Error; err != nil {
				return err
			}
		}

		row.Tags = tags
		return nil
	})
	if err != nil {
		return false, err
	}
	return created, nil
}

// ListByRange mengambil check-in user pada rentang tanggal (inklusif).
func (r *CheckinRepository) ListByRange(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]checkins.Checkin, error) {
	var rows []checkins.Checkin
	err := r.db.WithContext(ctx).
		Preload("Tags").
		Where("user_id = ? AND checkin_date >= ? AND checkin_date <= ?", userID, from, to).
		Order("checkin_date ASC").
		Find(&rows).Error
	return rows, err
}

// FindByDate mengambil satu check-in user pada tanggal tertentu.
func (r *CheckinRepository) FindByDate(ctx context.Context, userID uuid.UUID, date time.Time) (*checkins.Checkin, error) {
	var row checkins.Checkin
	err := r.db.WithContext(ctx).
		Preload("Tags").
		Where("user_id = ? AND checkin_date = ?", userID, date).
		First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}
