package repositories

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/models/activity"
	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/tasks"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ActivityRepository mengelola sesi aktivitas web dan agregat per jam.
type ActivityRepository struct {
	db *gorm.DB
}

func NewActivityRepository(db *gorm.DB) *ActivityRepository {
	return &ActivityRepository{db: db}
}

// WithTx mengembalikan repository yang memakai transaksi tertentu.
func (r *ActivityRepository) WithTx(tx *gorm.DB) *ActivityRepository {
	return &ActivityRepository{db: tx}
}

// WithinTx menjalankan fn dalam satu transaksi database.
func (r *ActivityRepository) WithinTx(ctx context.Context, fn func(tx *ActivityRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(r.WithTx(tx))
	})
}

// LockOpenSession mengambil sesi terbuka milik user dengan row lock.
// Mengembalikan nil tanpa error bila tidak ada sesi terbuka.
func (r *ActivityRepository) LockOpenSession(ctx context.Context, userID uuid.UUID) (*activity.Session, error) {
	var row activity.Session
	err := r.db.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND ended_at IS NULL", userID).
		First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// LockSession mengambil satu sesi milik user dengan row lock.
// Mengembalikan nil tanpa error bila sesi tidak ditemukan / milik user lain.
func (r *ActivityRepository) LockSession(ctx context.Context, userID, sessionID uuid.UUID) (*activity.Session, error) {
	var row activity.Session
	err := r.db.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND user_id = ?", sessionID, userID).
		First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// CreateSession menyimpan sesi aktivitas baru.
func (r *ActivityRepository) CreateSession(ctx context.Context, row *activity.Session) error {
	return r.db.WithContext(ctx).Create(row).Error
}

// IsOpenSessionConflict melaporkan apakah error berasal dari unique index
// idx_activity_sessions_one_open. Ini terjadi bila dua request start berjalan
// bersamaan: yang kalah harus mencoba lagi dan memakai sesi pemenang.
func IsOpenSessionConflict(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == "23505" && strings.Contains(pgErr.ConstraintName, "idx_activity_sessions_one_open")
}

// UpdateSession memperbarui kolom tertentu pada satu sesi.
func (r *ActivityRepository) UpdateSession(ctx context.Context, sessionID uuid.UUID, updates map[string]any) error {
	return r.db.WithContext(ctx).
		Model(&activity.Session{}).
		Where("id = ?", sessionID).
		Updates(updates).Error
}

// TouchSession mencatat heartbeat terakhir dan menambah jumlah pindah tab
// serta detik aktif secara atomik (increment, bukan overwrite).
func (r *ActivityRepository) TouchSession(ctx context.Context, sessionID uuid.UUID, lastSeenAt time.Time, activeSeconds, tabSwitchDelta int32) error {
	updates := map[string]any{"last_seen_at": lastSeenAt.UTC()}
	if activeSeconds > 0 {
		updates["active_seconds"] = gorm.Expr(
			"activity_sessions.active_seconds + ?", activeSeconds)
	}
	if tabSwitchDelta > 0 {
		updates["tab_switch_count"] = gorm.Expr(
			"activity_sessions.tab_switch_count + ?", tabSwitchDelta)
	}
	return r.db.WithContext(ctx).
		Model(&activity.Session{}).
		Where("id = ?", sessionID).
		Updates(updates).Error
}

// UpsertHourly menambahkan (increment) agregat per jam secara atomik.
// Baris dengan (user_id, activity_date, hour) sama akan dijumlahkan, bukan
// ditimpa, sehingga heartbeat berulang tetap akumulatif.
func (r *ActivityRepository) UpsertHourly(ctx context.Context, rows []activity.Hourly) error {
	if len(rows) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "user_id"}, {Name: "activity_date"}, {Name: "hour"},
		},
		DoUpdates: clause.Assignments(map[string]any{
			"active_seconds":   gorm.Expr("activity_hourly.active_seconds + excluded.active_seconds"),
			"tab_switch_count": gorm.Expr("activity_hourly.tab_switch_count + excluded.tab_switch_count"),
			"updated_at":       gorm.Expr("excluded.updated_at"),
		}),
	}).Create(&rows).Error
}

// ListHourly mengambil agregat per jam dalam rentang tanggal lokal (inklusif).
func (r *ActivityRepository) ListHourly(ctx context.Context, userID uuid.UUID, fromDate, toDate time.Time) ([]activity.Hourly, error) {
	var rows []activity.Hourly
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND activity_date >= ? AND activity_date <= ?", userID, fromDate, toDate).
		Order("activity_date ASC, hour ASC").
		Find(&rows).Error
	return rows, err
}

// ListSessionsByDate mengambil sesi aktivitas dalam rentang tanggal lokal (inklusif).
func (r *ActivityRepository) ListSessionsByDate(ctx context.Context, userID uuid.UUID, fromDate, toDate time.Time) ([]activity.Session, error) {
	var rows []activity.Session
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND session_date >= ? AND session_date <= ?", userID, fromDate, toDate).
		Order("started_at ASC").
		Find(&rows).Error
	return rows, err
}

// ListFocusSessions mengambil sesi Focus Room yang beririsan dengan rentang UTC.
// Sesi yang masih berjalan (ended_at NULL) ikut diambil.
func (r *ActivityRepository) ListFocusSessions(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]focus.FocusSession, error) {
	var rows []focus.FocusSession
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND started_at < ? AND (ended_at IS NULL OR ended_at >= ?)", userID, to, from).
		Order("started_at ASC").
		Find(&rows).Error
	return rows, err
}

// ListCompletedTasks mengambil tugas yang selesai dalam rentang UTC.
// Hanya kolom id dan completed_at yang dibaca (tidak ada judul/isi tugas).
func (r *ActivityRepository) ListCompletedTasks(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]tasks.Task, error) {
	var rows []tasks.Task
	err := r.db.WithContext(ctx).
		Select("id", "completed_at").
		Where("user_id = ? AND status = ? AND completed_at IS NOT NULL AND completed_at >= ? AND completed_at < ?",
			userID, string(tasks.TaskStatusDone), from, to).
		Order("completed_at ASC").
		Find(&rows).Error
	return rows, err
}
