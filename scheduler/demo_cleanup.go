package scheduler

import (
	"context"
	"log"
	"time"

	"gorm.io/gorm"
)

// StartDemoCleanup menjalankan pembersihan akun demo kedaluwarsa secara berkala.
// Berjalan di goroutine dan berhenti ketika ctx dibatalkan.
func StartDemoCleanup(ctx context.Context, db *gorm.DB, interval time.Duration) {
	if interval <= 0 {
		interval = time.Hour
	}

	go func() {
		runDemoCleanup(ctx, db)

		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runDemoCleanup(ctx, db)
			}
		}
	}()
}

func runDemoCleanup(ctx context.Context, db *gorm.DB) {
	n, err := CleanupExpiredDemos(ctx, db)
	if err != nil {
		log.Printf("demo cleanup gagal: %v", err)
		return
	}
	if n > 0 {
		log.Printf("demo cleanup: %d akun demo kedaluwarsa dihapus", n)
	}
}

// CleanupExpiredDemos menghapus user demo yang sudah lewat masa berlaku.
// Seluruh data turunannya ikut terhapus lewat ON DELETE CASCADE.
func CleanupExpiredDemos(ctx context.Context, db *gorm.DB) (int64, error) {
	res := db.WithContext(ctx).Exec(
		`DELETE FROM users WHERE is_demo = true AND demo_expires_at IS NOT NULL AND demo_expires_at < ?`,
		time.Now().UTC(),
	)
	return res.RowsAffected, res.Error
}
