package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/ehanz12/BackendMindScape/models/quests"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrQuestCompleted menandai quest log yang sudah berstatus done saat baris
// dikunci. Dipakai untuk menolak request paralel/ulang dengan 409.
var ErrQuestCompleted = errors.New("quest sudah selesai")

// QuestRepository mengelola katalog quest, riwayat quest, dan state bandit.
type QuestRepository struct {
	db *gorm.DB
}

func NewQuestRepository(db *gorm.DB) *QuestRepository {
	return &QuestRepository{db: db}
}

// Catalog mengambil quest aktif beserta kondisi yang cocok.
func (r *QuestRepository) Catalog(ctx context.Context) ([]quests.Quest, map[int16][]string, error) {
	var catalog []quests.Quest
	if err := r.db.WithContext(ctx).
		Where("is_active = ?", true).
		Order("id ASC").
		Find(&catalog).Error; err != nil {
		return nil, nil, err
	}

	var rows []quests.QuestCondition
	if err := r.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	conditions := make(map[int16][]string, len(catalog))
	for _, row := range rows {
		conditions[row.QuestID] = append(conditions[row.QuestID], row.ConditionCode)
	}
	return catalog, conditions, nil
}

// LogsForDate mengambil quest yang sudah diberikan pada tanggal lokal tertentu.
func (r *QuestRepository) LogsForDate(ctx context.Context, userID uuid.UUID, date time.Time) ([]quests.QuestLog, error) {
	var rows []quests.QuestLog
	err := r.db.WithContext(ctx).
		Preload("Quest").
		Where("user_id = ? AND issued_date = ?", userID, date.Format("2006-01-02")).
		Order("shown_at ASC").
		Find(&rows).Error
	return rows, err
}

// LogsRange mengambil riwayat quest dalam rentang tanggal.
func (r *QuestRepository) LogsRange(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]quests.QuestLog, error) {
	var rows []quests.QuestLog
	err := r.db.WithContext(ctx).
		Preload("Quest").
		Where("user_id = ? AND issued_date >= ? AND issued_date <= ?", userID, from.Format("2006-01-02"), to.Format("2006-01-02")).
		Order("issued_date ASC, shown_at ASC").
		Find(&rows).Error
	return rows, err
}

// FindLog mengambil satu quest log milik user. Preload katalog agar handler
// dapat menampilkan judul tanpa query tambahan.
func (r *QuestRepository) FindLog(ctx context.Context, userID, logID uuid.UUID) (*quests.QuestLog, error) {
	var row quests.QuestLog
	err := r.db.WithContext(ctx).
		Preload("Quest").
		Where("id = ? AND user_id = ?", logID, userID).
		First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, gorm.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// BanditArms mengambil state Thompson Sampling untuk satu bucket waktu.
func (r *QuestRepository) BanditArms(ctx context.Context, userID uuid.UUID, bucket quests.QuestTimeBucket) ([]quests.BanditArm, error) {
	var rows []quests.BanditArm
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND time_bucket = ?", userID, bucket).
		Find(&rows).Error
	return rows, err
}

// CreateDailyQuests menyimpan maksimal tiga quest untuk satu hari. Advisory
// lock mencegah dua request paralel membuat lebih dari tiga baris.
func (r *QuestRepository) CreateDailyQuests(
	ctx context.Context,
	userID uuid.UUID,
	date time.Time,
	logs []quests.QuestLog,
	arms []quests.BanditArm,
) (bool, error) {
	created := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		lockKey := userID.String() + ":" + date.Format("2006-01-02")
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", lockKey).Error; err != nil {
			return err
		}

		var existing int64
		if err := tx.Model(&quests.QuestLog{}).
			Where("user_id = ? AND issued_date = ?", userID, date.Format("2006-01-02")).
			Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return nil
		}
		if len(logs) == 0 {
			return nil
		}
		if err := tx.Create(&logs).Error; err != nil {
			return err
		}
		if len(arms) > 0 {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "user_id"}, {Name: "quest_id"}, {Name: "time_bucket"}},
				DoNothing: true,
			}).Create(&arms).Error; err != nil {
				return err
			}
		}
		created = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return created, nil
}

// Respond memperbarui status quest log dan state bandit dalam satu transaksi.
// Update bandit hanya dilakukan untuk respons baru; pemanggilan idempoten
// dengan status yang sama tidak menambah pull.
func (r *QuestRepository) Respond(
	ctx context.Context,
	userID, logID uuid.UUID,
	status quests.QuestLogStatus,
	reward float64,
	respondedAt time.Time,
	stressBefore *float64,
) (*quests.QuestLog, *quests.BanditArm, error) {
	var updated quests.QuestLog
	var arm quests.BanditArm
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Preload("Quest").
			Where("id = ? AND user_id = ?", logID, userID).
			First(&updated).Error; err != nil {
			return err
		}
		if updated.Status == quests.QuestLogStatusDone {
			return ErrQuestCompleted
		}

		updates := map[string]any{
			"status":       status,
			"responded_at": respondedAt,
			"reward":       reward,
		}
		if stressBefore != nil {
			updates["stress_before"] = *stressBefore
		}
		// Pakai model kosong agar GORM tidak ikut menyimpan relasi Quest yang
		// sudah di-preload (kolom id identity tidak boleh ditulis ulang).
		if err := tx.Model(&quests.QuestLog{}).
			Where("id = ? AND user_id = ?", logID, userID).
			Updates(updates).Error; err != nil {
			return err
		}
		updated.Status = status
		updated.RespondedAt = &respondedAt
		updated.Reward = &reward
		if stressBefore != nil {
			updated.StressBefore = stressBefore
		}

		insert := quests.BanditArm{
			UserID:     userID,
			QuestID:    updated.QuestID,
			TimeBucket: updated.TimeBucket,
			Alpha:      1 + reward,
			Beta:       1 + (1 - reward),
			Pulls:      1,
			UpdatedAt:  respondedAt,
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}, {Name: "quest_id"}, {Name: "time_bucket"}},
			DoUpdates: clause.Assignments(map[string]any{
				"alpha":      gorm.Expr("bandit_arms.alpha + ?", reward),
				"beta":       gorm.Expr("bandit_arms.beta + ?", 1-reward),
				"pulls":      gorm.Expr("bandit_arms.pulls + 1"),
				"updated_at": respondedAt,
			}),
		}).Create(&insert).Error; err != nil {
			return err
		}

		if err := tx.Where("user_id = ? AND quest_id = ? AND time_bucket = ?",
			userID, updated.QuestID, updated.TimeBucket).
			First(&arm).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &updated, &arm, nil
}
