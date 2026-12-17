package services

import (
	"context"
	"errors"
	"strings"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// TokenPair adalah hasil pembuatan sesi: satu JWT + id sesi database.
// Token tidak pernah dimasukkan ke body response; handler menaruhnya di cookie httpOnly.
type TokenPair struct {
	AccessToken     string
	SessionID       uuid.UUID
	AccessExpiresAt time.Time
}

// RegisterInput adalah input service untuk pendaftaran akun.
type RegisterInput struct {
	Email       string
	Password    string
	DisplayName string
	Timezone    string
	Consents    map[users.ConsentSignal]bool
	UserAgent   string
}

// LoginInput adalah input service untuk login.
type LoginInput struct {
	Email     string
	Password  string
	UserAgent string
}

// AuthService menangani alur autentikasi: register, login, logout.
type AuthService struct {
	db       *gorm.DB
	cfg      *config.Config
	users    *repositories.UserRepository
	sessions *repositories.SessionRepository
	consents *repositories.ConsentRepository
}

func NewAuthService(
	db *gorm.DB,
	cfg *config.Config,
	users *repositories.UserRepository,
	sessions *repositories.SessionRepository,
	consents *repositories.ConsentRepository,
) *AuthService {
	return &AuthService{db: db, cfg: cfg, users: users, sessions: sessions, consents: consents}
}

func errInvalidCredentials() error {
	return utils.Unauthorized("Email atau password salah")
}

// Register membuat user baru, consent awal (opsional), dan sesi login.
// User + consent + sesi disimpan dalam satu transaksi agar konsisten.
func (s *AuthService) Register(ctx context.Context, in RegisterInput) (*users.User, *TokenPair, error) {
	existing, err := s.users.FindByEmail(ctx, in.Email)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, utils.Internal(err)
	}
	if existing != nil {
		return nil, nil, utils.Conflict("EMAIL_TAKEN", "Email sudah terdaftar")
	}

	hash, err := utils.HashPassword(in.Password, s.cfg.BcryptCost)
	if err != nil {
		return nil, nil, utils.Internal(err)
	}

	now := time.Now().UTC()
	email := in.Email
	user := &users.User{
		Email:        &email,
		PasswordHash: &hash,
		DisplayName:  in.DisplayName,
		Timezone:     in.Timezone,
		IsDemo:       false,
		OnboardedAt:  &now,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	// ID dibuat di aplikasi agar bisa dipakai sebagai klaim access token
	// sebelum INSERT dijalankan.
	user.ID = uuid.New()

	session, pair, err := BuildSession(user.ID, in.UserAgent, s.cfg)
	if err != nil {
		return nil, nil, err
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.users.WithTx(tx).Create(ctx, user); err != nil {
			return err
		}
		if len(in.Consents) > 0 {
			if err := s.consents.WithTx(tx).UpsertMany(ctx, user.ID, in.Consents, "v1"); err != nil {
				return err
			}
		}
		return s.sessions.WithTx(tx).Create(ctx, session)
	})
	if err != nil {
		if isDuplicateKey(err) {
			return nil, nil, utils.Conflict("EMAIL_TAKEN", "Email sudah terdaftar")
		}
		return nil, nil, utils.Internal(err)
	}

	return user, pair, nil
}

// Login memverifikasi kredensial lalu membuat sesi baru.
// Pesan error selalu generik agar tidak membocorkan email mana yang terdaftar.
func (s *AuthService) Login(ctx context.Context, in LoginInput) (*users.User, *TokenPair, error) {
	user, err := s.users.FindByEmail(ctx, in.Email)
	if errors.Is(err, gorm.ErrRecordNotFound) || (user != nil && user.PasswordHash == nil) {
		return nil, nil, errInvalidCredentials()
	}
	if err != nil {
		return nil, nil, utils.Internal(err)
	}
	if err := utils.CheckPassword(*user.PasswordHash, in.Password); err != nil {
		return nil, nil, errInvalidCredentials()
	}

	session, pair, err := BuildSession(user.ID, in.UserAgent, s.cfg)
	if err != nil {
		return nil, nil, err
	}
	if err := s.sessions.Create(ctx, session); err != nil {
		return nil, nil, utils.Internal(err)
	}
	return user, pair, nil
}

// Logout mencabut sesi aktif berdasarkan id sesi dari JWT. Idempoten:
// sesi kosong/tidak dikenal tetap dianggap berhasil agar klien bisa membersihkan cookie.
func (s *AuthService) Logout(ctx context.Context, sessionID uuid.UUID) error {
	if sessionID == uuid.Nil {
		return nil
	}
	if err := s.sessions.Revoke(ctx, sessionID); err != nil {
		return utils.Internal(err)
	}
	return nil
}

// isDuplicateKey mendeteksi pelanggaran UNIQUE PostgreSQL (kode 23505).
func isDuplicateKey(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return strings.Contains(err.Error(), "duplicate key")
}
