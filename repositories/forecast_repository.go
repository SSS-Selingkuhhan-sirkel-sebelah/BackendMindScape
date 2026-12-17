package repositories

import (
	"context"
	"time"

	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ForecastRepository menyimpan dan membaca forecast burnout 7 hari.
type ForecastRepository struct {
	db *gorm.DB
}

func NewForecastRepository(db *gorm.DB) *ForecastRepository {
	return &ForecastRepository{db: db}
}

// ListSummaries mengambil ringkasan harian yang dipakai sebagai deret forecast.
func (r *ForecastRepository) ListSummaries(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]ml.DailySummary, error) {
	var rows []ml.DailySummary
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND summary_date >= ? AND summary_date <= ?",
			userID, from.Format("2006-01-02"), to.Format("2006-01-02")).
		Order("summary_date ASC").
		Find(&rows).Error
	return rows, err
}

// ReplaceDay mengganti seluruh forecast untuk satu tanggal generate. Operasi
// berjalan dalam transaksi sehingga tidak ada baris setengah jadi.
func (r *ForecastRepository) ReplaceDay(ctx context.Context, userID uuid.UUID, generatedOn time.Time, rows []ml.Forecast) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ? AND generated_on = ?", userID, generatedOn.Format("2006-01-02")).
			Delete(&ml.Forecast{}).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Create(&rows).Error
	})
}

// ListForDay membaca forecast yang digenerate pada tanggal tertentu.
func (r *ForecastRepository) ListForDay(ctx context.Context, userID uuid.UUID, generatedOn time.Time) ([]ml.Forecast, error) {
	var rows []ml.Forecast
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND generated_on = ?", userID, generatedOn.Format("2006-01-02")).
		Order("target_date ASC").
		Find(&rows).Error
	return rows, err
}
