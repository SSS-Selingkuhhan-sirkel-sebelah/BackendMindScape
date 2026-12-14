package repositories

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PrivacyRepository menangani penghapusan seluruh data milik satu user.
// Seluruh tabel anak memakai ON DELETE CASCADE ke users, sehingga satu
// DELETE pada users (dalam transaksi) menghapus data secara permanen.
type PrivacyRepository struct {
	db *gorm.DB
}

func NewPrivacyRepository(db *gorm.DB) *PrivacyRepository {
	return &PrivacyRepository{db: db}
}

// DeleteUser menghapus baris users milik userID. Mengembalikan false bila
// baris tidak ditemukan. Penghapusan berjalan dalam transaksi; kegagalan
// apa pun membatalkan seluruh cascade.
func (r *PrivacyRepository) DeleteUser(ctx context.Context, userID uuid.UUID) (bool, error) {
	deleted := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec("DELETE FROM users WHERE id = ?", userID)
		if result.Error != nil {
			return result.Error
		}
		deleted = result.RowsAffected > 0
		return nil
	})
	if err != nil {
		return false, err
	}
	return deleted, nil
}
