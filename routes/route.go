package routes

import (
	"log"
	"strings"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/handlers"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/seeder"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SetupRoutes menghubungkan seluruh dependency (repository -> service -> handler)
// ke route. Endpoint publik hanya health & auth; sisanya wajib terautentikasi.
func SetupRoutes(app *fiber.App, cfg *config.Config, db *gorm.DB) {
	// ----- Dependency wiring -----
	userRepo := repositories.NewUserRepository(db)
	sessionRepo := repositories.NewSessionRepository(db)
	consentRepo := repositories.NewConsentRepository(db)
	checkinRepo := repositories.NewCheckinRepository(db)
	windowRepo := repositories.NewWindowRepository(db)
	analysisRepo := repositories.NewAnalysisRepository(db)
	focusDNARepo := repositories.NewFocusDNARepository(db)
	coachRepo := repositories.NewCoachRepository(db)
	safetyRepo := repositories.NewSafetyRepository(db)
	privacyRepo := repositories.NewPrivacyRepository(db)
	forecastRepo := repositories.NewForecastRepository(db)
	questRepo := repositories.NewQuestRepository(db)
	activityRepo := repositories.NewActivityRepository(db)
	focusSyncRepo := repositories.NewFocusSyncRepository(db)

	authService := services.NewAuthService(db, cfg, userRepo, sessionRepo, consentRepo)
	consentService := services.NewConsentService(consentRepo)
	demoService := services.NewDemoService(db, cfg, userRepo, sessionRepo, seeder.NewDemoSeeder(2027))
	safetyService := services.NewSafetyService(safetyRepo, checkinRepo, analysisRepo)
	checkinService := services.NewCheckinService(checkinRepo, safetyService)
	windowService := services.NewWindowService(windowRepo, consentRepo)
	analysisService := services.NewAnalysisService(analysisRepo, consentRepo)
	focusDNAService := services.NewFocusDNAService(focusDNARepo, consentRepo)
	activityService := services.NewActivityService(activityRepo,
		cfg.ActivityDailyTargetMinutes, cfg.ActivityHeartbeatTimeout, cfg.ActivityResumeWindow)
	coachLLM := services.NewGeminiClient(cfg)
	if coachLLM != nil {
		log.Printf("Coach LLM aktif (provider=gemini, model=%s)", coachLLM.Model())
	} else {
		log.Printf("Coach LLM tidak aktif: set GEMINI_API_KEY dan LLM_PROVIDER=gemini; sementara ini pakai jawaban template")
	}
	coachService := services.NewCoachService(cfg, coachRepo, analysisService, consentRepo,
		coachLLM, safetyService, activityService)
	privacyService := services.NewPrivacyService(privacyRepo)
	forecastService := services.NewForecastService(forecastRepo, consentRepo)
	questService := services.NewQuestService(questRepo, consentRepo, analysisService, safetyService)
	weeklyService := services.NewWeeklyService(analysisRepo, questRepo, consentRepo)
	focusSyncService := services.NewFocusSyncService(cfg, focusSyncRepo, consentRepo)

	authHandler := handlers.NewAuthHandler(authService, cfg)
	consentHandler := handlers.NewConsentHandler(consentService)
	demoHandler := handlers.NewDemoHandler(demoService, cfg)
	checkinHandler := handlers.NewCheckinHandler(checkinService)
	windowHandler := handlers.NewWindowHandler(windowService)
	insightHandler := handlers.NewInsightHandler(analysisService)
	focusDNAHandler := handlers.NewFocusDNAHandler(focusDNAService)
	coachHandler := handlers.NewCoachHandler(coachService)
	safetyHandler := handlers.NewSafetyHandler(safetyService)
	privacyHandler := handlers.NewPrivacyHandler(privacyService, cfg)
	forecastHandler := handlers.NewForecastHandler(forecastService)
	questHandler := handlers.NewQuestHandler(questService)
	weeklyHandler := handlers.NewWeeklyHandler(weeklyService)
	activityHandler := handlers.NewActivityHandler(activityService)
	focusSyncHandler := handlers.NewFocusSyncHandler(focusSyncService)

	// ----- Public -----
	app.Get("/healthz", handlers.Health())

	api := app.Group("/api/v1")

	globalLimiter := limiter.New(limiter.Config{
		Max:        cfg.GlobalRateLimitPerMin,
		Expiration: time.Minute,
		KeyGenerator: func(c *fiber.Ctx) string {
			return c.IP()
		},
		LimitReached: func(c *fiber.Ctx) error {
			return utils.Fail(c, utils.RateLimited("Terlalu banyak permintaan. Coba lagi nanti."))
		},
	})
	api.Use(globalLimiter)

	// Limiter lebih ketat untuk endpoint autentikasi (anti brute-force).
	authLimiter := limiter.New(limiter.Config{
		Max:        cfg.AuthRateLimitPerMin,
		Expiration: time.Minute,
		KeyGenerator: func(c *fiber.Ctx) string {
			return c.IP()
		},
		LimitReached: func(c *fiber.Ctx) error {
			return utils.Fail(c, utils.RateLimited("Terlalu banyak percobaan autentikasi. Coba lagi nanti."))
		},
	})

	api.Post("/auth/register", authLimiter, authHandler.Register)
	api.Post("/auth/login", authLimiter, authHandler.Login)
	api.Post("/auth/logout", authHandler.Logout)

	// Limiter demo mencegah pembuatan akun/data sintetis berulang kali.
	demoLimiter := limiter.New(limiter.Config{
		Max:        cfg.DemoRateLimitPerMin,
		Expiration: time.Minute,
		KeyGenerator: func(c *fiber.Ctx) string {
			return c.IP()
		},
		LimitReached: func(c *fiber.Ctx) error {
			return utils.Fail(c, utils.RateLimited("Terlalu banyak sesi demo. Coba lagi nanti."))
		},
	})
	api.Post("/demo/start", demoLimiter, demoHandler.Start)

	// ----- Protected -----
	// Middleware auth dipasang per-route (bukan api.Use) agar path yang tidak
	// dikenal tetap menghasilkan 404, bukan 401.
	requireAuth := middlewares.Auth(cfg, userRepo, sessionRepo)

	api.Get("/me", requireAuth, handlers.Me)
	// Pusat privasi: hapus akun + seluruh data turunan secara permanen.
	api.Delete("/me/data", requireAuth, privacyHandler.DeleteMyData)
	api.Get("/consents", requireAuth, consentHandler.List)
	api.Put("/consents", requireAuth, consentHandler.Update)

	// Check-in berisi data sensitif: wajib consent `checkin_data`.
	requireCheckinConsent := middlewares.RequireConsent(consentRepo, users.ConsentSignalCheckinData)
	api.Post("/checkins", requireAuth, requireCheckinConsent, checkinHandler.Upsert)
	api.Get("/checkins", requireAuth, requireCheckinConsent, checkinHandler.List)
	api.Get("/activity-tags", requireAuth, checkinHandler.Tags)

	// Ingestion Focus Room: hanya data agregat, tanpa keystroke/URL mentah.
	requireTypingConsent := middlewares.RequireConsent(consentRepo, users.ConsentSignalTypingDynamics)
	requireTabConsent := middlewares.RequireConsent(consentRepo, users.ConsentSignalTabActivity)
	requireIdleConsent := middlewares.RequireConsent(consentRepo, users.ConsentSignalIdleActivity)
	api.Post("/windows", requireAuth, requireTypingConsent, requireTabConsent,
		requireIdleConsent, windowHandler.Ingest)

	// Analisis baseline & anomali. Consent sinyal lain dicek di service:
	// data yang consent-nya dicabut tidak dipakai dalam perhitungan.
	api.Post("/insights/recompute", requireAuth, requireTypingConsent, insightHandler.Recompute)
	// Dashboard membaca ringkasan tersimpan dan menyegarkannya bila usang.
	api.Get("/insights/today", requireAuth, requireTypingConsent, insightHandler.Today)

	// Focus DNA memakai sinyal perilaku yang sama; consent sinyal lain
	// (tab/idle/scroll) diperiksa di service agar fitur yang dicabut tidak
	// ikut masuk ke klaster.
	api.Get("/focus-dna", requireAuth, requireTypingConsent, focusDNAHandler.Get)
	api.Get("/focus-dna/schedule", requireAuth, requireTypingConsent, focusDNAHandler.GetSchedule)
	api.Put("/focus-dna/schedule", requireAuth, requireTypingConsent, focusDNAHandler.PutSchedule)

	// Sinkronisasi Focus Tasks & Focus Notes lintas perangkat.
	// Tasks memakai auth sesi normal; Notes adalah teks sensitif sehingga wajib
	// consent `focus_notes` dan dienkripsi AES-256-GCM at rest.
	requireFocusNotesConsent := middlewares.RequireConsent(consentRepo, users.ConsentSignalFocusNotes)
	api.Get("/focus/tasks", requireAuth, focusSyncHandler.GetTasks)
	api.Put("/focus/tasks", requireAuth, focusSyncHandler.PutTasks)
	api.Get("/focus/notes", requireAuth, requireFocusNotesConsent, focusSyncHandler.GetNote)
	api.Put("/focus/notes", requireAuth, requireFocusNotesConsent, focusSyncHandler.PutNote)

	// Forecast burnout 7 hari (F10) memakai ringkasan harian yang sama.
	api.Get("/forecast", requireAuth, requireTypingConsent, forecastHandler.Get)
	// Recharge Quests (F11): quest dijeda otomatis saat safety aktif.
	api.Get("/quests/today", requireAuth, requireTypingConsent, questHandler.Today)
	api.Post("/quests/:id/respond", requireAuth, requireTypingConsent, questHandler.Respond)
	api.Post("/feedback", requireAuth, requireTypingConsent, questHandler.Feedback)
	// Laporan mingguan (F12/X7) dihitung dari agregat, tanpa LLM.
	api.Get("/reflection/weekly", requireAuth, requireTypingConsent, weeklyHandler.Get)

	// Pelacakan waktu aktif web. Hanya durasi agregat dan jumlah pindah tab;
	// tidak ada keystroke/URL. Consent `tab_activity` dijaga middleware karena
	// inti fitur ini adalah durasi + perpindahan tab.
	api.Post("/activity/sessions/start", requireAuth, requireTabConsent, activityHandler.Start)
	api.Post("/activity/sessions/heartbeat", requireAuth, requireTabConsent, activityHandler.Heartbeat)
	api.Post("/activity/sessions/stop", requireAuth, requireTabConsent, activityHandler.Stop)
	api.Get("/activity/today", requireAuth, requireTabConsent, activityHandler.Today)
	api.Get("/activity/rhythm", requireAuth, requireTabConsent, activityHandler.Rhythm)

	// AI Coach hanya menerima ringkasan angka. Consent `coach_llm` wajib dan
	// `typing_dynamics` tetap diperlukan karena ringkasan berasal dari sinyal itu.
	requireCoachConsent := middlewares.RequireConsent(consentRepo, users.ConsentSignalCoachLLM)
	coachLimit := cfg.CoachRateLimitPerMin
	if coachLimit <= 0 {
		coachLimit = 12
	}
	coachLimiter := limiter.New(limiter.Config{
		Max:        coachLimit,
		Expiration: time.Minute,
		KeyGenerator: func(c *fiber.Ctx) string {
			if id := middlewares.CurrentUserID(c); id != uuid.Nil {
				return id.String()
			}
			return c.IP()
		},
		LimitReached: func(c *fiber.Ctx) error {
			return utils.Fail(c, utils.RateLimited("Terlalu banyak pesan coach. Coba lagi nanti."))
		},
	})
	api.Get("/coach/insight", requireAuth, requireTypingConsent, requireCoachConsent, coachHandler.Insight)
	api.Post("/coach/chat", requireAuth, coachLimiter, requireTypingConsent, requireCoachConsent, coachHandler.Chat)

	// Safety net F8: sengaja TANPA consent agar tombol bantuan selalu bisa
	// dipakai, termasuk saat user mencabut seluruh consent data.
	api.Get("/safety/status", requireAuth, safetyHandler.Status)
	api.Post("/safety/help", requireAuth, safetyHandler.Help)
	api.Post("/safety/events/:id/acknowledge", requireAuth, safetyHandler.Acknowledge)

	// ----- Fallback 404/405 dengan envelope JSON -----
	knownPaths := map[string]bool{
		"/api/v1/auth/register":               true,
		"/api/v1/auth/login":                  true,
		"/api/v1/auth/logout":                 true,
		"/api/v1/demo/start":                  true,
		"/api/v1/me":                          true,
		"/api/v1/me/data":                     true,
		"/api/v1/consents":                    true,
		"/api/v1/checkins":                    true,
		"/api/v1/activity-tags":               true,
		"/api/v1/windows":                     true,
		"/api/v1/insights/recompute":          true,
		"/api/v1/insights/today":              true,
		"/api/v1/focus-dna":                   true,
		"/api/v1/focus-dna/schedule":          true,
		"/api/v1/focus/tasks":                 true,
		"/api/v1/focus/notes":                 true,
		"/api/v1/forecast":                    true,
		"/api/v1/quests/today":                true,
		"/api/v1/feedback":                    true,
		"/api/v1/reflection/weekly":           true,
		"/api/v1/coach/insight":               true,
		"/api/v1/coach/chat":                  true,
		"/api/v1/safety/status":               true,
		"/api/v1/safety/help":                 true,
		"/api/v1/activity/sessions/start":     true,
		"/api/v1/activity/sessions/heartbeat": true,
		"/api/v1/activity/sessions/stop":      true,
		"/api/v1/activity/today":              true,
		"/api/v1/activity/rhythm":             true,
	}
	// Path dinamis (mis. acknowledge event) tidak bisa didaftarkan persis;
	// prefix dipakai agar metode yang salah tetap menghasilkan 405.
	knownPrefixes := []string{
		"/api/v1/safety/events/",
		"/api/v1/quests/",
	}
	api.Use(func(c *fiber.Ctx) error {
		if knownPaths[c.Path()] || hasKnownPrefix(c.Path(), knownPrefixes) {
			return utils.Fail(c, utils.New(fiber.StatusMethodNotAllowed,
				"METHOD_NOT_ALLOWED", "Metode HTTP tidak didukung untuk endpoint ini"))
		}
		return utils.Fail(c, utils.NotFound("Endpoint tidak ditemukan"))
	})
}

func hasKnownPrefix(path string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
