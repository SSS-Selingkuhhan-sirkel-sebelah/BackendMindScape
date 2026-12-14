package database

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DB adalah handle global GORM. Library lain sebaiknya menerima *gorm.DB
// lewat dependency injection; variabel ini dipertahankan untuk kompatibilitas
// dengan kode yang sudah ada.
var DB *gorm.DB

// ConnectDB membuka koneksi, mengatur connection pool, lalu mem-ping database.
// Error dikembalikan (bukan log.Fatal) agar bisa ditangani pemanggil dan diuji.
func ConnectDB(ctx context.Context, cfg *config.Config) (*gorm.DB, error) {
	logLevel := logger.Warn
	if cfg.IsDevelopment() {
		logLevel = logger.Info
	}

	// ParameterizedQueries=true mencegah nilai kolom (email, hash password, dsb.)
	// tercetak di log production. ErrRecordNotFound tidak dianggap error.
	gormLogger := logger.New(log.New(os.Stdout, "", log.LstdFlags|log.LUTC), logger.Config{
		SlowThreshold:             500 * time.Millisecond,
		LogLevel:                  logLevel,
		IgnoreRecordNotFoundError: true,
		ParameterizedQueries:      !cfg.IsDevelopment(),
		Colorful:                  cfg.IsDevelopment(),
	})

	db, err := gorm.Open(postgres.Open(cfg.DSN()), &gorm.Config{
		Logger: gormLogger,
		NowFunc: func() time.Time {
			return time.Now().UTC()
		},
	})
	if err != nil {
		return nil, fmt.Errorf("gagal membuka koneksi database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil *sql.DB: %w", err)
	}

	sqlDB.SetMaxOpenConns(cfg.DBMaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.DBMaxIdleConns)
	sqlDB.SetConnMaxLifetime(time.Duration(cfg.DBConnMaxLifetimeMin) * time.Minute)
	sqlDB.SetConnMaxIdleTime(time.Duration(cfg.DBConnMaxIdleTimeMin) * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		return nil, fmt.Errorf("database tidak merespons ping: %w", err)
	}

	DB = db
	log.Printf("Database terhubung (pool: max_open=%d max_idle=%d lifetime=%dm idle_time=%dm)",
		cfg.DBMaxOpenConns, cfg.DBMaxIdleConns, cfg.DBConnMaxLifetimeMin, cfg.DBConnMaxIdleTimeMin)
	return db, nil
}

// Close menutup connection pool. Aman dipanggil saat shutdown.
func Close(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// WithTx menjalankan fn di dalam satu transaksi database.
// Semua operasi di dalam fn harus memakai tx (bukan DB global) agar konsisten.
func WithTx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	if DB == nil {
		return errors.New("database belum terhubung")
	}
	return DB.WithContext(ctx).Transaction(fn)
}

// Ping memeriksa kesehatan koneksi (dipakai endpoint /healthz).
func Ping(ctx context.Context) error {
	if DB == nil {
		return errors.New("database belum terhubung")
	}
	sqlDB, err := DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}
