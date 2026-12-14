package services

import (
	"context"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// consentMask merangkum sinyal opsional yang masih disetujui user.
// Sinyal typing selalu wajib dan diperiksa lebih dulu.
type consentMask struct {
	checkin bool
	tab     bool
	idle    bool
	scroll  bool
}

// loadConsentMask dipakai bersama oleh mesin baseline dan Focus DNA agar
// pencabutan consent selalu dihormati dengan aturan yang sama.
func loadConsentMask(ctx context.Context, consents *repositories.ConsentRepository, userID uuid.UUID) (consentMask, error) {
	typing, err := consents.IsGranted(ctx, userID, users.ConsentSignalTypingDynamics)
	if err != nil {
		return consentMask{}, utils.Internal(err)
	}
	if !typing {
		return consentMask{}, utils.ConsentRequired(string(users.ConsentSignalTypingDynamics))
	}

	checkin, err := consents.IsGranted(ctx, userID, users.ConsentSignalCheckinData)
	if err != nil {
		return consentMask{}, utils.Internal(err)
	}
	tab, err := consents.IsGranted(ctx, userID, users.ConsentSignalTabActivity)
	if err != nil {
		return consentMask{}, utils.Internal(err)
	}
	idle, err := consents.IsGranted(ctx, userID, users.ConsentSignalIdleActivity)
	if err != nil {
		return consentMask{}, utils.Internal(err)
	}
	scroll, err := consents.IsGranted(ctx, userID, users.ConsentSignalScrollActivity)
	if err != nil {
		return consentMask{}, utils.Internal(err)
	}

	return consentMask{checkin: checkin, tab: tab, idle: idle, scroll: scroll}, nil
}
