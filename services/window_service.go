package services

import (
	"context"
	"time"

	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// IngestWindowInput adalah input service untuk POST /v1/windows.
type IngestWindowInput struct {
	UserID         uuid.UUID
	Timezone       string
	SessionID      *uuid.UUID
	WindowStart    time.Time
	WindowEnd      time.Time
	TypingWPM      *float64
	ErrorRate      *float64
	PauseMsMedian  *int32
	TabLeaveCount  int32
	IdleRatio      *float64
	ScrollVelocity *float64
	TaskType       *string
}

// WindowService menangani ingestion feature window dari Focus Room.
type WindowService struct {
	windows  *repositories.WindowRepository
	consents *repositories.ConsentRepository
}

func NewWindowService(windows *repositories.WindowRepository, consents *repositories.ConsentRepository) *WindowService {
	return &WindowService{windows: windows, consents: consents}
}

// Ingest menyimpan satu window secara idempoten. Bila kombinasi
// (user_id, window_start) sudah ada, baris lama dikembalikan tanpa duplikasi.
func (s *WindowService) Ingest(ctx context.Context, in IngestWindowInput) (*focus.FeatureWindow, bool, error) {
	// Toleransi clock skew kecil untuk window yang baru selesai.
	if in.WindowEnd.After(time.Now().UTC().Add(2 * time.Minute)) {
		return nil, false, utils.BadRequest(utils.CodeValidation,
			"Window tidak boleh berada di masa depan")
	}

	if in.SessionID != nil {
		owned, err := s.windows.SessionBelongsToUser(ctx, *in.SessionID, in.UserID)
		if err != nil {
			return nil, false, utils.Internal(err)
		}
		if !owned {
			return nil, false, utils.NotFound("Sesi fokus tidak ditemukan")
		}
	}

	// Scroll adalah sinyal terpisah. Base signal lain sudah dijaga middleware;
	// di sini hanya diperiksa bila payload benar-benar membawa data scroll.
	if in.ScrollVelocity != nil {
		granted, err := s.consents.IsGranted(ctx, in.UserID, users.ConsentSignalScrollActivity)
		if err != nil {
			return nil, false, utils.Internal(err)
		}
		if !granted {
			return nil, false, utils.ConsentRequired(string(users.ConsentSignalScrollActivity))
		}
	}

	loc := locationOrDefault(in.Timezone)
	row := &focus.FeatureWindow{
		UserID:         in.UserID,
		SessionID:      in.SessionID,
		WindowStart:    in.WindowStart.UTC(),
		WindowEnd:      in.WindowEnd.UTC(),
		HourOfDay:      int16(in.WindowStart.In(loc).Hour()),
		TypingWPM:      in.TypingWPM,
		ErrorRate:      in.ErrorRate,
		PauseMsMedian:  in.PauseMsMedian,
		TabLeaveCount:  in.TabLeaveCount,
		IdleRatio:      in.IdleRatio,
		ScrollVelocity: in.ScrollVelocity,
		TaskType:       in.TaskType,
	}

	saved, created, err := s.windows.Create(ctx, row)
	if err != nil {
		return nil, false, utils.Internal(err)
	}
	return saved, created, nil
}
