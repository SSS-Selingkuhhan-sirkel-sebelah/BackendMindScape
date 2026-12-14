package services

import (
	"context"
	"time"

	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// DeleteAllDataResult menandai waktu penghapusan permanen.
type DeleteAllDataResult struct {
	DeletedAt time.Time
}

// PrivacyService mengorkestrasi hak penghapusan data (F13).
type PrivacyService struct {
	repo *repositories.PrivacyRepository
}

func NewPrivacyService(repo *repositories.PrivacyRepository) *PrivacyService {
	return &PrivacyService{repo: repo}
}

// DeleteAllData menghapus akun dan seluruh data turunannya secara permanen.
// Cascade database menangani auth_sessions, consents, check-in, feature window,
// tabel ML, coach, safety, quest, dan tabel addon lain yang memiliki user_id.
func (s *PrivacyService) DeleteAllData(ctx context.Context, userID uuid.UUID) (*DeleteAllDataResult, error) {
	deleted, err := s.repo.DeleteUser(ctx, userID)
	if err != nil {
		return nil, utils.Internal(err)
	}
	if !deleted {
		return nil, utils.NotFound("Pengguna tidak ditemukan")
	}
	return &DeleteAllDataResult{
		DeletedAt: time.Now().UTC().Truncate(time.Microsecond),
	}, nil
}
