package repositories

import (
	"context"
	"time"

	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/insights"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// FocusDNARepository menyimpan snapshot K-Means Focus DNA dan membaca data
// mentah yang dibutuhkan untuk menghitungnya.
type FocusDNARepository struct {
	db *gorm.DB
}

func NewFocusDNARepository(db *gorm.DB) *FocusDNARepository {
	return &FocusDNARepository{db: db}
}

// WithTx mengembalikan repository yang memakai transaksi tertentu.
func (r *FocusDNARepository) WithTx(tx *gorm.DB) *FocusDNARepository {
	return &FocusDNARepository{db: tx}
}

// ListWindows mengambil feature window dalam rentang UTC.
func (r *FocusDNARepository) ListWindows(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]focus.FeatureWindow, error) {
	var rows []focus.FeatureWindow
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND window_start >= ? AND window_start < ?", userID, from, to).
		Order("window_start ASC").
		Find(&rows).Error
	return rows, err
}

// CurrentClusters mengambil snapshot Focus DNA yang sedang aktif.
func (r *FocusDNARepository) CurrentClusters(ctx context.Context, userID uuid.UUID) ([]ml.FocusCluster, error) {
	var rows []ml.FocusCluster
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND is_current = ?", userID, true).
		Order("cluster_idx ASC").
		Find(&rows).Error
	return rows, err
}

// ReplaceCurrent mengganti snapshot aktif dalam satu transaksi. Riwayat run
// lama tidak disimpan agar tabel tetap ringkas; drift historis punya tabel
// sendiri. Gagal di tengah transaksi tidak meninggalkan snapshot setengah jadi.
func (r *FocusDNARepository) ReplaceCurrent(ctx context.Context, userID uuid.UUID, clusters []ml.FocusCluster) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&ml.FocusCluster{}).Error; err != nil {
			return err
		}
		if len(clusters) == 0 {
			return nil
		}
		return tx.Create(&clusters).Error
	})
}

// LatestWindowAt mengembalikan akhir window terbaru pada rentang tertentu.
func (r *FocusDNARepository) LatestWindowAt(ctx context.Context, userID uuid.UUID, from time.Time) (time.Time, bool, error) {
	var latest *time.Time
	if err := r.db.WithContext(ctx).Raw(
		`SELECT MAX(window_end) FROM feature_windows WHERE user_id = ? AND window_start >= ?`,
		userID, from,
	).Scan(&latest).Error; err != nil {
		return time.Time{}, false, err
	}
	if latest == nil {
		return time.Time{}, false, nil
	}
	return latest.UTC(), true, nil
}

// LatestConsentUpdate mengembalikan waktu perubahan consent terakhir user.
func (r *FocusDNARepository) LatestConsentUpdate(ctx context.Context, userID uuid.UUID) (time.Time, bool, error) {
	var latest *time.Time
	if err := r.db.WithContext(ctx).Raw(
		`SELECT MAX(updated_at) FROM consents WHERE user_id = ?`, userID,
	).Scan(&latest).Error; err != nil {
		return time.Time{}, false, err
	}
	if latest == nil {
		return time.Time{}, false, nil
	}
	return latest.UTC(), true, nil
}

// CompletedSessionMinutes mengambil durasi sesi fokus yang selesai. Data ini
// dipakai untuk mengestimasi durasi fokus optimal dari kebiasaan nyata user.
func (r *FocusDNARepository) CompletedSessionMinutes(ctx context.Context, userID uuid.UUID, from time.Time) ([]int32, error) {
	var minutes []int32
	err := r.db.WithContext(ctx).
		Model(&focus.FocusSession{}).
		Where("user_id = ? AND planned_minutes IS NOT NULL AND planned_minutes > 0 AND end_reason = ? AND started_at >= ?",
			userID, string(focus.EndReasonCompleted), from).
		Order("started_at DESC").
		Limit(50).
		Pluck("planned_minutes", &minutes).Error
	return minutes, err
}

// GetAcceptedSchedule membaca jadwal Focus DNA yang disimpan user pada satu tanggal.
func (r *FocusDNARepository) GetAcceptedSchedule(ctx context.Context, userID uuid.UUID, forDate time.Time) (*insights.ScheduleSuggestion, error) {
	var row insights.ScheduleSuggestion
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND for_date = ?", userID, forDate.Format("2006-01-02")).
		First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// UpsertAcceptedSchedule menyimpan daftar slot jadwal yang disetujui per (user_id, for_date).
func (r *FocusDNARepository) UpsertAcceptedSchedule(ctx context.Context, row *insights.ScheduleSuggestion) error {
	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}, {Name: "for_date"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"status", "accepted_slots", "responded_at", "updated_at",
			}),
		}).
		Create(row).Error
}
