package repositories

import (
	"context"
	"time"

	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/tasks"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// FocusSyncRepository menyimpan tugas harian Focus Room dan catatan terenkripsi.
type FocusSyncRepository struct {
	db *gorm.DB
}

func NewFocusSyncRepository(db *gorm.DB) *FocusSyncRepository {
	return &FocusSyncRepository{db: db}
}

// ListTasksByDate mengambil seluruh tugas user pada satu tanggal lokal, urut position.
func (r *FocusSyncRepository) ListTasksByDate(ctx context.Context, userID uuid.UUID, forDate time.Time) ([]tasks.Task, error) {
	var rows []tasks.Task
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND for_date = ?", userID, forDate.Format("2006-01-02")).
		Order("position ASC, created_at ASC").
		Find(&rows).Error
	return rows, err
}

// ReplaceTasksByDate mengganti seluruh daftar tugas user pada satu tanggal
// dalam satu transaksi (full replace per tanggal). Tugas di tanggal lain tidak tersentuh.
func (r *FocusSyncRepository) ReplaceTasksByDate(ctx context.Context, userID uuid.UUID, forDate time.Time, rows []tasks.Task) error {
	dateStr := forDate.Format("2006-01-02")
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ? AND for_date = ?", userID, dateStr).Delete(&tasks.Task{}).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Create(&rows).Error
	})
}

// PurgeExpiredNotes menghapus catatan yang sudah melewati batas retensi milik user.
func (r *FocusSyncRepository) PurgeExpiredNotes(ctx context.Context, userID uuid.UUID, now time.Time) error {
	return r.db.WithContext(ctx).
		Where("user_id = ? AND expires_at <= ?", userID, now.UTC()).
		Delete(&focus.FocusNote{}).Error
}

// GetNoteByDate mengambil catatan terenkripsi pada tanggal tertentu yang belum kedaluwarsa.
func (r *FocusSyncRepository) GetNoteByDate(ctx context.Context, userID uuid.UUID, forDate, now time.Time) (*focus.FocusNote, error) {
	var row focus.FocusNote
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND for_date = ? AND expires_at > ?", userID, forDate.Format("2006-01-02"), now.UTC()).
		First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// UpsertNoteByDate menyimpan atau memperbarui catatan terenkripsi per (user_id, for_date).
func (r *FocusSyncRepository) UpsertNoteByDate(ctx context.Context, note *focus.FocusNote) error {
	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}, {Name: "for_date"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"session_id", "note_cipher", "expires_at", "updated_at",
			}),
		}).
		Create(note).Error
}

// DeleteNoteByDate menghapus baris catatan saat pengguna mengosongkan isi catatan.
func (r *FocusSyncRepository) DeleteNoteByDate(ctx context.Context, userID uuid.UUID, forDate time.Time) error {
	return r.db.WithContext(ctx).
		Where("user_id = ? AND for_date = ?", userID, forDate.Format("2006-01-02")).
		Delete(&focus.FocusNote{}).Error
}
