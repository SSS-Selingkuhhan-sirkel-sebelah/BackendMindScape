package services

import (
	"context"
	"strings"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// ConsentService menangani pembacaan & pembaruan consent granular.
type ConsentService struct {
	repo *repositories.ConsentRepository
}

func NewConsentService(repo *repositories.ConsentRepository) *ConsentService {
	return &ConsentService{repo: repo}
}

// List mengembalikan seluruh consent milik user (termasuk yang belum pernah diisi).
func (s *ConsentService) List(ctx context.Context, userID uuid.UUID) ([]users.Consent, error) {
	rows, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, utils.Internal(err)
	}
	return rows, nil
}

// Update menyimpan perubahan consent dalam satu transaksi.
func (s *ConsentService) Update(ctx context.Context, userID uuid.UUID, signals map[users.ConsentSignal]bool, policyVersion string) ([]users.Consent, error) {
	if len(signals) == 0 {
		return nil, utils.BadRequest(utils.CodeValidation, "Minimal satu sinyal harus dikirim")
	}
	for signal := range signals {
		if !isKnownSignal(signal) {
			return nil, utils.BadRequest(utils.CodeValidation, "Sinyal consent tidak dikenali: "+string(signal))
		}
	}

	policyVersion = strings.TrimSpace(policyVersion)
	if policyVersion == "" {
		policyVersion = "v1"
	}

	if err := s.repo.UpsertMany(ctx, userID, signals, policyVersion); err != nil {
		return nil, utils.Internal(err)
	}
	return s.List(ctx, userID)
}

func isKnownSignal(signal users.ConsentSignal) bool {
	switch signal {
	case users.ConsentSignalTypingDynamics,
		users.ConsentSignalTabActivity,
		users.ConsentSignalIdleActivity,
		users.ConsentSignalScrollActivity,
		users.ConsentSignalCheckinData,
		users.ConsentSignalCoachLLM,
		users.ConsentSignalFocusNotes:
		return true
	default:
		return false
	}
}
