package repositories

import (
	"context"

	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// WindowRepository mengelola tabel feature_windows (ingestion Focus Room).
type WindowRepository struct {
	db *gorm.DB
}

func NewWindowRepository(db *gorm.DB) *WindowRepository {
	return &WindowRepository{db: db}
}

// WithTx mengembalikan repository yang memakai transaksi tertentu.
func (r *WindowRepository) WithTx(tx *gorm.DB) *WindowRepository {
	return &WindowRepository{db: tx}
}

// Create menyimpan satu feature window secara idempoten berdasarkan
// (user_id, window_start). Bila sudah ada, baris lama dikembalikan apa adanya.
func (r *WindowRepository) Create(ctx context.Context, row *focus.FeatureWindow) (*focus.FeatureWindow, bool, error) {
	res := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "window_start"}},
		DoNothing: true,
	}).Create(row)
	if res.Error != nil {
		return nil, false, res.Error
	}
	if res.RowsAffected > 0 {
		return row, true, nil
	}

	var existing focus.FeatureWindow
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND window_start = ?", row.UserID, row.WindowStart).
		First(&existing).Error; err != nil {
		return nil, false, err
	}
	return &existing, false, nil
}

// SessionBelongsToUser memeriksa kepemilikan sesi fokus.
func (r *WindowRepository) SessionBelongsToUser(ctx context.Context, sessionID, userID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&focus.FocusSession{}).
		Where("id = ? AND user_id = ?", sessionID, userID).
		Count(&count).Error
	return count > 0, err
}
