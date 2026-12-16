package database

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/migrations"
	"github.com/jackc/pgx/v5"
)

// Migrate menjalankan migrasi SQL yang belum tercatat di tabel schema_migrations.
//
// Baseline otomatis: bila database sudah memiliki tabel (mis. hasil menjalankan
// schema.sql manual) tetapi belum punya schema_migrations, semua migrasi
// ditandai sudah diterapkan agar tidak terjadi error "table already exists".
func Migrate(ctx context.Context, cfg *config.Config) error {
	// QueryExecModeSimpleProtocol memungkinkan satu Exec berisi banyak statement
	// (DDL, DO block, function) seperti file SQL pada umumnya.
	connConfig, err := pgx.ParseConfig(cfg.DSN())
	if err != nil {
		return fmt.Errorf("konfigurasi database untuk migrasi tidak valid: %w", err)
	}
	connConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	conn, err := pgx.ConnectConfig(ctx, connConfig)
	if err != nil {
		return fmt.Errorf("gagal terhubung untuk migrasi: %w", err)
	}
	defer conn.Close(context.Background())

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    text PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("gagal membuat tabel schema_migrations: %w", err)
	}

	entries, err := migrations.FS.ReadDir(".")
	if err != nil {
		return fmt.Errorf("gagal membaca file migrasi: %w", err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)

	applied := map[string]bool{}
	rows, err := conn.Query(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("gagal membaca schema_migrations: %w", err)
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		applied[v] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	// Baseline untuk database yang sudah dibuat manual dengan schema.sql.
	// Hanya menandai migrasi yang objek utamanya memang sudah ada agar migrasi
	// baru (mis. 0004_...) tetap dieksekusi pada database lama.
	if len(applied) == 0 {
		var hasUsers, hasActivity, hasFocusNotes bool
		if err := conn.QueryRow(ctx, `
			SELECT
				to_regclass('public.users') IS NOT NULL,
				to_regclass('public.activity_sessions') IS NOT NULL,
				to_regclass('public.focus_notes') IS NOT NULL
		`).Scan(&hasUsers, &hasActivity, &hasFocusNotes); err != nil {
			return err
		}
		if hasUsers {
			log.Println("Migrasi: database sudah memiliki tabel awal, menyelaraskan baseline migrasi")
			for _, f := range files {
				alreadyPresent := strings.HasPrefix(f, "0001_") || strings.HasPrefix(f, "0002_") ||
					(strings.HasPrefix(f, "0003_") && hasActivity) ||
					(strings.HasPrefix(f, "0004_") && hasFocusNotes)
				if !alreadyPresent {
					continue
				}
				if _, err := conn.Exec(ctx,
					`INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING`,
					f); err != nil {
					return err
				}
				applied[f] = true
			}
		}
	}

	for _, f := range files {
		if applied[f] {
			continue
		}
		content, err := migrations.FS.ReadFile(f)
		if err != nil {
			return fmt.Errorf("gagal membaca %s: %w", f, err)
		}
		log.Printf("Migrasi: menerapkan %s", f)

		// Exec tanpa argumen memakai simple protocol pgx sehingga satu file
		// boleh berisi banyak statement (DDL, DO block, function).
		tx, err := conn.Begin(ctx)
		if err != nil {
			return fmt.Errorf("gagal memulai transaksi migrasi %s: %w", f, err)
		}
		if _, err := tx.Exec(ctx, string(content)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("migrasi %s gagal: %w", f, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations (version) VALUES ($1)`, f); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("gagal mencatat migrasi %s: %w", f, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("gagal commit migrasi %s: %w", f, err)
		}
	}

	return nil
}
