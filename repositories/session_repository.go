package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SessionRepository mengelola tabel auth_sessions (refresh token).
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

// FindByHash mencari sesi berdasarkan hash refresh token.
func (r *SessionRepository) FindByHash(ctx context.Context, hash string) (*users.AuthSession, error) {
	var session users.AuthSession
	err := r.db.WithContext(ctx).Where("refresh_token_hash = ?", hash).First(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, gorm.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// FindByID mengambil sesi berdasarkan id (dipakai middleware untuk memastikan
// sesi yang dipakai access token belum dicabut).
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

// RevokeByHash mencabut sesi berdasarkan hash refresh token (logout).
func (r *SessionRepository) RevokeByHash(ctx context.Context, hash string) error {
	return r.db.WithContext(ctx).
		Model(&users.AuthSession{}).
		Where("refresh_token_hash = ? AND revoked_at IS NULL", hash).
		Update("revoked_at", time.Now().UTC()).Error
}

// Rotate mencabut sesi lama lalu menyimpan sesi baru dalam satu transaksi.
// Bila sesi lama sudah dicabut (mis. token dipakai ulang), gorm.ErrRecordNotFound
// dikembalikan agar service menolak permintaan.
func (r *SessionRepository) Rotate(ctx context.Context, oldID uuid.UUID, next *users.AuthSession) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&users.AuthSession{}).
			Where("id = ? AND revoked_at IS NULL", oldID).
			Update("revoked_at", time.Now().UTC())
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Create(next).Error
	})
}
