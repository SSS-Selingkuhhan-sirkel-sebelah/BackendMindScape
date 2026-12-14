package repositories

import (
	"context"
	"errors"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// UserRepository mengelola akses tabel users.
type UserRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{db: db}
}

// WithTx mengembalikan repository yang memakai transaksi tertentu.
func (r *UserRepository) WithTx(tx *gorm.DB) *UserRepository {
	return &UserRepository{db: tx}
}

// Create menyimpan user baru. Email & password_hash boleh NULL hanya untuk akun demo.
func (r *UserRepository) Create(ctx context.Context, user *users.User) error {
	return r.db.WithContext(ctx).Create(user).Error
}

// FindByEmail mencari user berdasarkan email (kolom CITEXT, case-insensitive).
// Mengembalikan gorm.ErrRecordNotFound bila tidak ada.
func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*users.User, error) {
	var user users.User
	err := r.db.WithContext(ctx).Where("email = ?", email).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, gorm.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// FindByID mencari user berdasarkan primary key.
func (r *UserRepository) FindByID(ctx context.Context, id uuid.UUID) (*users.User, error) {
	var user users.User
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, gorm.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}
