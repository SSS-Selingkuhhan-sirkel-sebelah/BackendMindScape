package repositories

import (
	"context"
	"time"

	"github.com/ehanz12/BackendMindScape/models/coach"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SafetyRepository mengelola tabel safety_events (safety net F8).
// Yang disimpan hanya nama aturan, bukan teks pengguna.
type SafetyRepository struct {
	db *gorm.DB
}

func NewSafetyRepository(db *gorm.DB) *SafetyRepository {
	return &SafetyRepository{db: db}
}

// Create menyimpan satu safety event.
func (r *SafetyRepository) Create(ctx context.Context, event *coach.SafetyEvent) error {
	return r.db.WithContext(ctx).Create(event).Error
}

// FindByID mengambil event milik user. Nil tanpa error berarti tidak ada.
func (r *SafetyRepository) FindByID(ctx context.Context, userID, eventID uuid.UUID) (*coach.SafetyEvent, error) {
	var event coach.SafetyEvent
	err := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", eventID, userID).
		First(&event).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &event, nil
}

// FindByTriggerForDay mengambil event dengan trigger tertentu pada satu hari.
// Dipakai untuk mencegah event mood_streak dibuat berulang pada hari yang sama.
func (r *SafetyRepository) FindByTriggerForDay(
	ctx context.Context,
	userID uuid.UUID,
	trigger coach.SafetyTriggerType,
	from, to time.Time,
) (*coach.SafetyEvent, error) {
	var event coach.SafetyEvent
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND trigger_type = ? AND help_shown_at >= ? AND help_shown_at < ?",
			userID, trigger, from, to).
		Order("help_shown_at DESC").
		First(&event).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &event, nil
}

// LatestUnacknowledged mengambil event terbaru yang belum diakui user.
// Event inilah yang menjaga quests tetap berhenti sampai user menekan
// "sudah saya baca".
func (r *SafetyRepository) LatestUnacknowledged(ctx context.Context, userID uuid.UUID) (*coach.SafetyEvent, error) {
	var event coach.SafetyEvent
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND acknowledged_at IS NULL", userID).
		Order("help_shown_at DESC").
		First(&event).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &event, nil
}

// Acknowledge menandai event sudah dibaca. Event milik user lain tidak bisa
// diakui; hasil nil berarti event tidak ditemukan untuk user tersebut.
func (r *SafetyRepository) Acknowledge(
	ctx context.Context,
	userID, eventID uuid.UUID,
	at time.Time,
) (*coach.SafetyEvent, error) {
	var event coach.SafetyEvent
	err := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", eventID, userID).
		First(&event).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if event.AcknowledgedAt == nil {
		if err := r.db.WithContext(ctx).
			Model(&coach.SafetyEvent{}).
			Where("id = ? AND user_id = ? AND acknowledged_at IS NULL", eventID, userID).
			Update("acknowledged_at", at).Error; err != nil {
			return nil, err
		}
		event.AcknowledgedAt = &at
	}
	return &event, nil
}
