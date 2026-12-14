package repositories

import (
	"context"
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ConsentRepository mengelola tabel consents (PK gabungan user_id + signal).
type ConsentRepository struct {
	db *gorm.DB
}

func NewConsentRepository(db *gorm.DB) *ConsentRepository {
	return &ConsentRepository{db: db}
}

// WithTx mengembalikan repository yang memakai transaksi tertentu.
func (r *ConsentRepository) WithTx(tx *gorm.DB) *ConsentRepository {
	return &ConsentRepository{db: tx}
}

// ListByUser mengambil semua consent milik user, terurut berdasarkan signal.
func (r *ConsentRepository) ListByUser(ctx context.Context, userID uuid.UUID) ([]users.Consent, error) {
	var rows []users.Consent
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("signal ASC").
		Find(&rows).Error
	return rows, err
}

// UpsertMany menyimpan perubahan consent dalam satu transaksi.
// Grant -> granted_at diisi, revoked_at dikosongkan.
// Revoke -> revoked_at diisi.
func (r *ConsentRepository) UpsertMany(ctx context.Context, userID uuid.UUID, signals map[users.ConsentSignal]bool, policyVersion string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		for signal, granted := range signals {
			row := users.Consent{
				UserID:        userID,
				Signal:        signal,
				Granted:       granted,
				PolicyVersion: policyVersion,
				UpdatedAt:     now,
			}
			if granted {
				row.GrantedAt = &now
			} else {
				row.RevokedAt = &now
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "user_id"}, {Name: "signal"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"granted", "policy_version", "granted_at", "revoked_at", "updated_at",
				}),
			}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// IsGranted memeriksa apakah satu sinyal sudah disetujui user.
func (r *ConsentRepository) IsGranted(ctx context.Context, userID uuid.UUID, signal users.ConsentSignal) (bool, error) {
	var consent users.Consent
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND signal = ?", userID, signal).
		First(&consent).Error
	if err == gorm.ErrRecordNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return consent.Granted, nil
}
