package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	database "github.com/ehanz12/BackendMindScape/databases"
	"github.com/ehanz12/BackendMindScape/handlers"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/routes"
	"github.com/ehanz12/BackendMindScape/scheduler"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	if err := run(); err != nil {
		log.Fatalf("startup gagal: %v", err)
	}
}

func run() error {
	// 1. Konfigurasi (validasi env wajib sebelum menyentuh database).
	if err := config.LoadEnv(); err != nil {
		return err
	}
	cfg := config.AppConfig
	log.Printf("Konfigurasi dimuat (env=%s, port=%s)", cfg.AppEnv, cfg.Port)

	// 2. Database.
	connectCtx, cancelConnect := context.WithTimeout(context.Background(), 15*time.Second)
	db, err := database.ConnectDB(connectCtx, cfg)
	cancelConnect()
	if err != nil {
		return err
	}
	defer func() {
		if err := database.Close(db); err != nil {
			log.Printf("Gagal menutup database: %v", err)
		}
	}()

	// 3. Migrasi (baseline otomatis bila database sudah dibuat manual).
	migrateCtx, cancelMigrate := context.WithTimeout(context.Background(), 60*time.Second)
	err = database.Migrate(migrateCtx, cfg)
	cancelMigrate()
	if err != nil {
		return err
	}

	// 4. Scheduler in-process: bersihkan akun demo kedaluwarsa.
	schedulerCtx, stopScheduler := context.WithCancel(context.Background())
	defer stopScheduler()
	scheduler.StartDemoCleanup(schedulerCtx, db, cfg.DemoCleanupInterval)

	// 5. Aplikasi Fiber.
	app := fiber.New(fiber.Config{
		AppName:               "Mindscape API",
		ErrorHandler:          handlers.ErrorHandler,
		BodyLimit:             1 << 20, // 1 MB
		ReadTimeout:           15 * time.Second,
		WriteTimeout:          30 * time.Second,
		IdleTimeout:           60 * time.Second,
		DisableStartupMessage: true,
	})

	app.Use(middlewares.Recover())
	app.Use(middlewares.RequestID())
	app.Use(middlewares.Logger())
	app.Use(middlewares.Secure(cfg))
	app.Use(cors.New(cors.Config{
		AllowOrigins:     strings.Join(cfg.CORSOrigins, ","),
		AllowMethods:     "GET,POST,PUT,PATCH,DELETE,OPTIONS",
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization, X-Request-ID",
		ExposeHeaders:    "X-Request-ID",
		AllowCredentials: true,
		MaxAge:           600,
	}))

	routes.SetupRoutes(app, cfg, db)

	// 6. Server + graceful shutdown.
	listenErr := make(chan error, 1)
	go func() {
		log.Printf("Mindscape API berjalan di %s", cfg.Port)
		listenErr <- app.Listen(cfg.Port)
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-listenErr:
		return err
	case sig := <-quit:
		log.Printf("Menerima sinyal %s, mematikan server...", sig)
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelShutdown()
		if err := app.ShutdownWithContext(shutdownCtx); err != nil {
			return err
		}
		log.Println("Server berhenti dengan rapi")
		return nil
	}
}
