package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/seeder"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// DemoStartInput adalah input pembuatan sesi demo.
type DemoStartInput struct {
	Timezone  string
	UserAgent string
}

// DemoStartResult berisi user demo, token, dan statistik data sintetis.
type DemoStartResult struct {
	User  *users.User
	Pair  *TokenPair
	Stats *seeder.DemoStats
}

// DemoService membuat akun demo terisolasi beserta data sintetis 30 hari.
type DemoService struct {
	db       *gorm.DB
	cfg      *config.Config
	users    *repositories.UserRepository
	sessions *repositories.SessionRepository
	seeder   *seeder.DemoSeeder
}

func NewDemoService(
	db *gorm.DB,
	cfg *config.Config,
	users *repositories.UserRepository,
	sessions *repositories.SessionRepository,
	demoSeeder *seeder.DemoSeeder,
) *DemoService {
	return &DemoService{db: db, cfg: cfg, users: users, sessions: sessions, seeder: demoSeeder}
}

// Start membuat user demo (tanpa email/password), sesi login, dan seluruh
// data sintetis dalam satu transaksi. Bila seeding gagal, user tidak tertinggal.
func (s *DemoService) Start(ctx context.Context, in DemoStartInput) (*DemoStartResult, error) {
	timezone := strings.TrimSpace(in.Timezone)
	if timezone == "" {
		timezone = "Asia/Jakarta"
	}
	if _, err := time.LoadLocation(timezone); err != nil {
		return nil, utils.BadRequest(utils.CodeValidation, "Zona waktu tidak valid")
	}

	now := time.Now().UTC()
	expiresAt := now.Add(s.cfg.DemoTTL)
	userID := uuid.New()

	user := &users.User{
		ID:            userID,
		DisplayName:   "Tamu Mindscape",
		Timezone:      timezone,
		IsDemo:        true,
		DemoExpiresAt: &expiresAt,
		OnboardedAt:   &now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	// Sesi demo tidak boleh hidup lebih lama dari akun demo maupun sesi biasa.
	sessionTTL := s.cfg.DemoTTL
	if s.cfg.JWTSessionTTL > 0 && s.cfg.JWTSessionTTL < sessionTTL {
		sessionTTL = s.cfg.JWTSessionTTL
	}
	session, pair, err := BuildSession(userID, in.UserAgent, s.cfg, sessionTTL)
	if err != nil {
		return nil, err
	}

	var stats *seeder.DemoStats
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.users.WithTx(tx).Create(ctx, user); err != nil {
			return err
		}
		st, err := s.seeder.Seed(ctx, tx, userID, timezone)
		if err != nil {
			return err
		}
		stats = st
		return s.sessions.WithTx(tx).Create(ctx, session)
	})
	if err != nil {
		return nil, utils.Internal(fmt.Errorf("gagal membuat data demo: %w", err))
	}

	return &DemoStartResult{User: user, Pair: pair, Stats: stats}, nil
}
