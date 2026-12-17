package repositories

import (
	"context"
	"database/sql"
	"time"

	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AnalysisRepository menyimpan hasil baseline & ringkasan harian.
type AnalysisRepository struct {
	db *gorm.DB
}

func NewAnalysisRepository(db *gorm.DB) *AnalysisRepository {
	return &AnalysisRepository{db: db}
}

// WithTx mengembalikan repository yang memakai transaksi tertentu.
func (r *AnalysisRepository) WithTx(tx *gorm.DB) *AnalysisRepository {
	return &AnalysisRepository{db: tx}
}

// ListWindows mengambil feature window dalam rentang UTC.
func (r *AnalysisRepository) ListWindows(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]focus.FeatureWindow, error) {
	var rows []focus.FeatureWindow
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND window_start >= ? AND window_start < ?", userID, from, to).
		Order("window_start ASC").
		Find(&rows).Error
	return rows, err
}

// ListCheckins mengambil check-in dalam rentang tanggal.
func (r *AnalysisRepository) ListCheckins(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]checkins.Checkin, error) {
	var rows []checkins.Checkin
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND checkin_date >= ? AND checkin_date <= ?",
			userID, from.Format("2006-01-02"), to.Format("2006-01-02")).
		Order("checkin_date ASC").
		Find(&rows).Error
	return rows, err
}

// GetSummary mengambil ringkasan harian satu tanggal. Nil tanpa error berarti
// belum ada ringkasan (mis. user baru atau belum pernah dihitung).
func (r *AnalysisRepository) GetSummary(ctx context.Context, userID uuid.UUID, day time.Time) (*ml.DailySummary, error) {
	var row ml.DailySummary
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND summary_date = ?", userID, day.Format("2006-01-02")).
		First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ListSummaries mengambil ringkasan harian dalam rentang tanggal, terurut naik.
func (r *AnalysisRepository) ListSummaries(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]ml.DailySummary, error) {
	var rows []ml.DailySummary
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND summary_date >= ? AND summary_date <= ?",
			userID, from.Format("2006-01-02"), to.Format("2006-01-02")).
		Order("summary_date ASC").
		Find(&rows).Error
	return rows, err
}

// ListConditions mengambil kondisi harian dalam rentang tanggal.
func (r *AnalysisRepository) ListConditions(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]ml.DailyCondition, error) {
	var rows []ml.DailyCondition
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND summary_date >= ? AND summary_date <= ?",
			userID, from.Format("2006-01-02"), to.Format("2006-01-02")).
		Order("summary_date ASC, condition_code ASC").
		Find(&rows).Error
	return rows, err
}

// ListConditionLabels mengambil katalog label kondisi untuk kebutuhan laporan.
func (r *AnalysisRepository) ListConditionLabels(ctx context.Context) ([]ml.ConditionLabel, error) {
	var rows []ml.ConditionLabel
	err := r.db.WithContext(ctx).Order("code ASC").Find(&rows).Error
	return rows, err
}

// LatestDataAt mengembalikan waktu data terbaru pada rentang tanggal tertentu
// (akhir window Focus Room atau pembaruan check-in). Dipakai untuk memutuskan
// apakah ringkasan tersimpan masih layak ditampilkan.
func (r *AnalysisRepository) LatestDataAt(
	ctx context.Context,
	userID uuid.UUID,
	windowFrom, windowTo time.Time,
	checkinFrom, checkinTo time.Time,
	now time.Time,
) (time.Time, bool, error) {
	// MAX() mengembalikan NULL bila belum ada data; pakai sql.NullTime agar
	// scan tidak gagal untuk user baru tanpa feature window maupun check-in.
	// Timestamp masa depan diabaikan agar tidak memicu recompute berulang.
	var latest sql.NullTime
	err := r.db.WithContext(ctx).Raw(`
		SELECT MAX(ts) FROM (
			SELECT MAX(window_end) AS ts
			FROM feature_windows
			WHERE user_id = ? AND window_start >= ? AND window_start < ? AND window_end <= ?
			UNION ALL
			SELECT MAX(updated_at) AS ts
			FROM checkins
			WHERE user_id = ? AND checkin_date >= ? AND checkin_date <= ? AND updated_at <= ?
		) data`,
		userID, windowFrom, windowTo, now, userID, checkinFrom, checkinTo, now,
	).Scan(&latest).Error
	if err != nil {
		return time.Time{}, false, err
	}
	if !latest.Valid {
		return time.Time{}, false, nil
	}
	return latest.Time.UTC(), true, nil
}

// LatestConsentUpdate mengembalikan waktu perubahan consent terakhir user.
func (r *AnalysisRepository) LatestConsentUpdate(ctx context.Context, userID uuid.UUID) (time.Time, bool, error) {
	var latest sql.NullTime
	if err := r.db.WithContext(ctx).Raw(
		`SELECT MAX(updated_at) FROM consents WHERE user_id = ?`, userID,
	).Scan(&latest).Error; err != nil {
		return time.Time{}, false, err
	}
	if !latest.Valid {
		return time.Time{}, false, nil
	}
	return latest.Time.UTC(), true, nil
}

// Save menulis baseline, ringkasan harian, dan kondisi dalam satu transaksi.
// Ringkasan di-upsert sehingga recompute bersifat idempoten.
func (r *AnalysisRepository) Save(
	ctx context.Context,
	userID uuid.UUID,
	summaries []ml.DailySummary,
	baselines []ml.FeatureBaseline,
	conditions map[string][]ml.DailyCondition,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for i := range summaries {
			summary := summaries[i]
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "user_id"}, {Name: "summary_date"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"stress_score", "focus_score", "sleep_hours", "mood_avg",
					"deviation_sigma", "top_factors", "baseline_ready",
					"data_days", "confidence", "computed_at",
				}),
			}).Create(&summary).Error; err != nil {
				return err
			}

			if err := tx.Where("user_id = ? AND summary_date = ?", summary.UserID, summary.SummaryDate).
				Delete(&ml.DailyCondition{}).Error; err != nil {
				return err
			}
			key := summary.SummaryDate.Format("2006-01-02")
			if rows := conditions[key]; len(rows) > 0 {
				if err := tx.Create(&rows).Error; err != nil {
					return err
				}
			}
		}

		if len(baselines) > 0 {
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "user_id"}, {Name: "feature"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"ewma_mean", "ewma_var", "n_obs", "n_days", "updated_at",
				}),
			}).Create(&baselines).Error; err != nil {
				return err
			}
		}

		// Baseline yang tidak lagi dihitung (mis. consent sinyalnya dicabut)
		// dihapus agar tidak ada data turunan yang tertinggal.
		keep := make([]string, 0, len(baselines))
		for _, b := range baselines {
			keep = append(keep, string(b.Feature))
		}
		query := tx.Where("user_id = ?", userID)
		if len(keep) > 0 {
			query = query.Where("feature NOT IN ?", keep)
		}
		if err := query.Delete(&ml.FeatureBaseline{}).Error; err != nil {
			return err
		}
		return nil
	})
}
