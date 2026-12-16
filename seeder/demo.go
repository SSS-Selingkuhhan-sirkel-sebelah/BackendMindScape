package seeder

import (
	"context"
	"fmt"
	"time"

	"github.com/ehanz12/BackendMindScape/models/quests"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// DemoSeeder membangun dan menyimpan data demo sintetis.
// Seed tetap (default 2027) membuat data dapat direproduksi.
type DemoSeeder struct {
	seed int64
}

func NewDemoSeeder(seed int64) *DemoSeeder {
	return &DemoSeeder{seed: seed}
}

// Seed menulis seluruh data demo memakai tx milik pemanggil, sehingga user,
// sesi, dan data sintetis dibuat secara atomik (gagal semua atau sukses semua).
func (s *DemoSeeder) Seed(ctx context.Context, tx *gorm.DB, userID uuid.UUID, timezone string) (*DemoStats, error) {
	var catalog []quests.Quest
	if err := tx.WithContext(ctx).Select("id", "code").Find(&catalog).Error; err != nil {
		return nil, fmt.Errorf("gagal membaca katalog quest: %w", err)
	}
	questIDs := make(map[string]int16, len(catalog))
	for _, q := range catalog {
		questIDs[q.Code] = q.ID
	}

	data, err := buildDemoData(userID, timezone, time.Now(), s.seed, questIDs)
	if err != nil {
		return nil, err
	}

	if err := createInBatches(ctx, tx, data.consents); err != nil {
		return nil, fmt.Errorf("gagal menyisipkan consent demo: %w", err)
	}
	if err := createInBatches(ctx, tx, data.checkins); err != nil {
		return nil, fmt.Errorf("gagal menyisipkan check-in demo: %w", err)
	}
	if err := createInBatches(ctx, tx, data.windows); err != nil {
		return nil, fmt.Errorf("gagal menyisipkan feature window demo: %w", err)
	}
	if err := createInBatches(ctx, tx, data.summaries); err != nil {
		return nil, fmt.Errorf("gagal menyisipkan daily summary demo: %w", err)
	}
	if err := createInBatches(ctx, tx, data.conditions); err != nil {
		return nil, fmt.Errorf("gagal menyisipkan daily condition demo: %w", err)
	}
	if err := createInBatches(ctx, tx, data.baselines); err != nil {
		return nil, fmt.Errorf("gagal menyisipkan feature baseline demo: %w", err)
	}
	if err := createInBatches(ctx, tx, data.clusters); err != nil {
		return nil, fmt.Errorf("gagal menyisipkan focus cluster demo: %w", err)
	}
	if err := createInBatches(ctx, tx, data.forecasts); err != nil {
		return nil, fmt.Errorf("gagal menyisipkan forecast demo: %w", err)
	}
	if err := createInBatches(ctx, tx, data.questLogs); err != nil {
		return nil, fmt.Errorf("gagal menyisipkan quest log demo: %w", err)
	}
	if err := createInBatches(ctx, tx, data.activity); err != nil {
		return nil, fmt.Errorf("gagal menyisipkan sesi aktivitas demo: %w", err)
	}
	if err := createInBatches(ctx, tx, data.hourly); err != nil {
		return nil, fmt.Errorf("gagal menyisipkan agregat aktivitas demo: %w", err)
	}

	return data.stats, nil
}

func createInBatches[T any](ctx context.Context, tx *gorm.DB, rows []T) error {
	if len(rows) == 0 {
		return nil
	}
	return tx.WithContext(ctx).CreateInBatches(rows, 100).Error
}
