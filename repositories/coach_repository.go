package repositories

import (
	"context"
	"time"

	"github.com/ehanz12/BackendMindScape/models/activity"
	"github.com/ehanz12/BackendMindScape/models/coach"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/models/quests"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CoachRepository menyimpan pesan coach dan membaca data pendukung yang
// boleh dikirim ke LLM (hanya angka agregat).
type CoachRepository struct {
	db *gorm.DB
}

func NewCoachRepository(db *gorm.DB) *CoachRepository {
	return &CoachRepository{db: db}
}

// CreateMessage menyimpan satu pesan coach.
func (r *CoachRepository) CreateMessage(ctx context.Context, message *coach.CoachMessage) error {
	return r.db.WithContext(ctx).Create(message).Error
}

// CreateExchange menyimpan pesan pengguna dan balasan assistant sekaligus.
func (r *CoachRepository) CreateExchange(ctx context.Context, userMessage, assistantMessage *coach.CoachMessage) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(userMessage).Error; err != nil {
			return err
		}
		return tx.Create(assistantMessage).Error
	})
}

// LatestDailyInsight mengambil insight harian terakhir sejak `since`.
func (r *CoachRepository) LatestDailyInsight(ctx context.Context, userID uuid.UUID, since time.Time) (*coach.CoachMessage, error) {
	var row coach.CoachMessage
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND kind = ? AND role = ? AND created_at >= ?",
			userID, coach.CoachMessageDailyInsight, coach.CoachMessageRoleAssistant, since).
		Order("created_at DESC").
		First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ThreadMessages mengambil pesan terakhir pada satu thread, urut kronologis.
// Pemanggil membatasi jumlahnya agar prompt tetap pendek.
func (r *CoachRepository) ThreadMessages(ctx context.Context, userID, threadID uuid.UUID, limit int) ([]coach.CoachMessage, error) {
	if limit <= 0 {
		return []coach.CoachMessage{}, nil
	}
	var rows []coach.CoachMessage
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND thread_id = ? AND kind = ?", userID, threadID, coach.CoachMessageChat).
		Order("created_at DESC, role ASC").
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	// Balik agar kronologis (lama -> baru) untuk prompt.
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	return rows, nil
}

// ThreadBelongsToUser memastikan thread chat tidak bisa diakses user lain.
func (r *CoachRepository) ThreadBelongsToUser(ctx context.Context, userID, threadID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&coach.CoachMessage{}).
		Where("user_id = ? AND thread_id = ? AND kind = ?", userID, threadID, coach.CoachMessageChat).
		Count(&count).Error
	return count > 0, err
}

// LatestForecastRisk mengambil risiko burnout terdekat yang relevan. Forecast
// belum menjadi fitur wajib; bila tidak ada baris, hasilnya nil.
func (r *CoachRepository) LatestForecastRisk(ctx context.Context, userID uuid.UUID, today time.Time) (*float64, error) {
	var values []float64
	err := r.db.WithContext(ctx).
		Model(&ml.Forecast{}).
		Where("user_id = ? AND generated_on <= ? AND target_date >= ?", userID, today, today).
		Order("generated_on DESC, target_date ASC").
		Limit(1).
		Pluck("burnout_risk", &values).Error
	if err != nil {
		return nil, err
	}
	if len(values) == 0 {
		return nil, nil
	}
	return &values[0], nil
}

// LatestForecasts mengambil deret forecast 7 hari terbaru (maksimal 7 baris)
// untuk tanggal generate terakhir <= today agar coach tahu tren & puncak risiko.
func (r *CoachRepository) LatestForecasts(ctx context.Context, userID uuid.UUID, today time.Time) ([]ml.Forecast, error) {
	var latestDate *time.Time
	if err := r.db.WithContext(ctx).
		Model(&ml.Forecast{}).
		Select("MAX(generated_on)").
		Where("user_id = ? AND generated_on <= ?", userID, today.Format("2006-01-02")).
		Scan(&latestDate).Error; err != nil {
		return nil, err
	}
	if latestDate == nil {
		return nil, nil
	}
	var rows []ml.Forecast
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND generated_on = ?", userID, latestDate.Format("2006-01-02")).
		Order("target_date ASC").
		Limit(7).
		Find(&rows).Error
	return rows, err
}

// CurrentFocusClusters mengambil seluruh klaster Focus DNA aktif (maksimal 4
// baris) dalam satu query ringan untuk jam emas, jam lesu, dan durasi optimal.
func (r *CoachRepository) CurrentFocusClusters(ctx context.Context, userID uuid.UUID) ([]ml.FocusCluster, error) {
	var clusters []ml.FocusCluster
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND is_current = ?", userID, true).
		Order("cluster_idx ASC").
		Find(&clusters).Error
	return clusters, err
}

// TodayQuests mengambil daftar quest harian yang sudah diterbitkan hari ini
// (maksimal 3 baris) tanpa membuat baris baru.
func (r *CoachRepository) TodayQuests(ctx context.Context, userID uuid.UUID, date time.Time) ([]quests.QuestLog, error) {
	var rows []quests.QuestLog
	err := r.db.WithContext(ctx).
		Preload("Quest").
		Where("user_id = ? AND issued_date = ?", userID, date.Format("2006-01-02")).
		Order("shown_at ASC").
		Limit(3).
		Find(&rows).Error
	return rows, err
}

// SluggishHours mengambil jam lesu dari snapshot Focus DNA aktif. Dipakai
// sebagai petunjuk jam rawan distraksi di ringkasan coach.
func (r *CoachRepository) SluggishHours(ctx context.Context, userID uuid.UUID) ([]int16, error) {
	var clusters []ml.FocusCluster
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND is_current = ? AND label = ?", userID, true, ml.FocusClusterLesu).
		Order("cluster_idx ASC").
		Find(&clusters).Error
	if err != nil {
		return nil, err
	}
	for _, cluster := range clusters {
		if len(cluster.PeakHours) > 0 {
			return append([]int16{}, cluster.PeakHours...), nil
		}
	}
	return nil, nil
}

// CoachActivityDayStat memuat total detik aktif pada satu tanggal lokal.
type CoachActivityDayStat struct {
	ActivityDate  time.Time
	ActiveSeconds int64
}

// RecentSummaries mengambil ringkasan harian dalam rentang tanggal untuk
// menjawab pertanyaan riwayat/tren/hari tertinggi tanpa menyentuh data mentah.
func (r *CoachRepository) RecentSummaries(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]ml.DailySummary, error) {
	var rows []ml.DailySummary
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND summary_date >= ? AND summary_date <= ?",
			userID, from.Format("2006-01-02"), to.Format("2006-01-02")).
		Order("summary_date ASC").
		Find(&rows).Error
	return rows, err
}

// BestActivityDay mengambil hari dengan total waktu aktif tertinggi dalam
// rentang tanggal. Nil bila belum ada aktivitas tercatat.
func (r *CoachRepository) BestActivityDay(ctx context.Context, userID uuid.UUID, from, to time.Time) (*CoachActivityDayStat, error) {
	var rows []CoachActivityDayStat
	err := r.db.WithContext(ctx).
		Model(&activity.Hourly{}).
		Select("activity_date, SUM(active_seconds) AS active_seconds").
		Where("user_id = ? AND activity_date >= ? AND activity_date <= ?",
			userID, from.Format("2006-01-02"), to.Format("2006-01-02")).
		Group("activity_date").
		Having("SUM(active_seconds) > 0").
		Order("active_seconds DESC, activity_date DESC").
		Limit(1).
		Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}
