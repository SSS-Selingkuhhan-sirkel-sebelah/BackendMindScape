package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SessionRepository mengelola tabel auth_sessions.
type SessionRepository struct {
	db *gorm.DB
}

func NewSessionRepository(db *gorm.DB) *SessionRepository {
	return &SessionRepository{db: db}
}

// WithTx mengembalikan repository yang memakai transaksi tertentu.
func (r *SessionRepository) WithTx(tx *gorm.DB) *SessionRepository {
	return &SessionRepository{db: tx}
}

func (r *SessionRepository) Create(ctx context.Context, session *users.AuthSession) error {
	return r.db.WithContext(ctx).Create(session).Error
}

// FindByID mengambil sesi berdasarkan id (dipakai middleware untuk memastikan
// sesi yang dipakai JWT belum dicabut/kedaluwarsa).
func (r *SessionRepository) FindByID(ctx context.Context, id uuid.UUID) (*users.AuthSession, error) {
	var session users.AuthSession
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, gorm.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// Revoke mencabut sesi. Idempoten: sesi yang sudah dicabut tidak error.
func (r *SessionRepository) Revoke(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).
		Model(&users.AuthSession{}).
		Where("id = ? AND revoked_at IS NULL", id).
		Update("revoked_at", time.Now().UTC()).Error
}
