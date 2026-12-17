package config

import (
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Nama cookie autentikasi yang dipakai handler & middleware.
const AccessCookieName = "ms_at"

// Config menampung seluruh konfigurasi runtime aplikasi.
type Config struct {
	AppEnv      string
	Port        string // selalu dalam bentuk ":8080" (siap dipakai app.Listen)
	CORSOrigins []string

	DBHost     string
	DBPort     string
	DBName     string
	DBUser     string
	DBPassword string
	DBSSLMode  string
	// DatabaseURL (opsional) menimpa host/port/user/password di atas.
	// Banyak platform hosting hanya menyediakan satu variabel DATABASE_URL.
	DatabaseURL string

	DBMaxOpenConns       int
	DBMaxIdleConns       int
	DBConnMaxLifetimeMin int
	DBConnMaxIdleTimeMin int

	JWTAccessSecret string
	// JWTSessionTTL adalah masa berlaku JWT sekaligus sesi login (tanpa refresh).
	JWTSessionTTL time.Duration

	CookieDomain   string
	CookieSecure   bool
	CookieSameSite string

	AuthRateLimitPerMin   int
	GlobalRateLimitPerMin int
	DemoRateLimitPerMin   int
	CoachRateLimitPerMin  int

	BcryptCost          int
	AutoMigrate         bool
	DemoTTL             time.Duration
	DemoCleanupInterval time.Duration
	LLMProvider         string
	LLMAPIKey           string
	LLMModel            string
	LLMTimeout          time.Duration

	// Pelacakan waktu aktif web (activity tracking).
	ActivityDailyTargetMinutes int
	ActivityHeartbeatTimeout   time.Duration
	ActivityResumeWindow       time.Duration
}

// AppConfig adalah konfigurasi global yang di-load sekali saat startup.
var AppConfig *Config

// LoadEnv membaca .env (opsional) lalu membangun Config dan memvalidasinya.
// Error dikembalikan agar main dapat berhenti dengan pesan yang jelas,
// bukan panic di tengah library.
func LoadEnv() error {
	if err := godotenv.Load(); err != nil {
		log.Println("Info: file .env tidak ditemukan, memakai environment proses")
	}

	cfg := &Config{
		AppEnv:      strings.ToLower(getEnvString("APP_ENV", "development")),
		Port:        normalizeAddr(getEnvString("PORT", "3000")),
		CORSOrigins: getEnvList("CORS_ORIGINS", []string{"http://localhost:3000", "http://localhost:5173"}),

		DBHost:     os.Getenv("DB_HOST"),
		DBPort:     os.Getenv("DB_PORT"),
		DBName:     os.Getenv("DB_NAME"),
		DBUser:     os.Getenv("DB_USER"),
		DBPassword: os.Getenv("DB_PASSWORD"),
		DBSSLMode:  getEnvString("DB_SSLMODE", "disable"),

		DatabaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")),

		DBMaxOpenConns:       getEnvInt("DB_MAX_OPEN_CONNS", 10),
		DBMaxIdleConns:       getEnvInt("DB_MAX_IDLE_CONNS", 5),
		DBConnMaxLifetimeMin: getEnvInt("DB_CONN_MAX_LIFETIME_MIN", 30),
		DBConnMaxIdleTimeMin: getEnvInt("DB_CONN_MAX_IDLE_TIME_MIN", 5),

		JWTAccessSecret: os.Getenv("JWT_SECRET"),
		JWTSessionTTL:   getEnvDuration("JWT_SESSION_TTL", 30*24*time.Hour),

		CookieDomain:   os.Getenv("COOKIE_DOMAIN"),
		CookieSecure:   getEnvBool("COOKIE_SECURE", strings.ToLower(getEnvString("APP_ENV", "development")) != "development"),
		CookieSameSite: strings.ToLower(getEnvString("COOKIE_SAMESITE", "lax")),

		AuthRateLimitPerMin:   getEnvInt("AUTH_RATE_LIMIT_PER_MIN", 10),
		GlobalRateLimitPerMin: getEnvInt("GLOBAL_RATE_LIMIT_PER_MIN", 120),
		DemoRateLimitPerMin:   getEnvInt("DEMO_RATE_LIMIT_PER_MIN", 5),
		CoachRateLimitPerMin:  getEnvInt("COACH_RATE_LIMIT_PER_MIN", 12),

		BcryptCost:          getEnvInt("BCRYPT_COST", 12),
		AutoMigrate:         getEnvBool("DB_AUTO_MIGRATE", false),
		DemoTTL:             getEnvDuration("DEMO_TTL", 24*time.Hour),
		DemoCleanupInterval: getEnvDuration("DEMO_CLEANUP_INTERVAL", time.Hour),

		LLMProvider: getEnvString("LLM_PROVIDER", "gemini"),
		LLMAPIKey:   os.Getenv("GEMINI_API_KEY"),
		LLMModel:    getEnvString("LLM_MODEL", "gemini-3.8-flash"),
		LLMTimeout:  getEnvDuration("LLM_TIMEOUT", 8*time.Second),

		ActivityDailyTargetMinutes: getEnvInt("ACTIVITY_DAILY_TARGET_MIN", 120),
		ActivityHeartbeatTimeout:   getEnvDuration("ACTIVITY_HEARTBEAT_TIMEOUT", 3*time.Minute),
		ActivityResumeWindow:       getEnvDuration("ACTIVITY_RESUME_WINDOW", 10*time.Minute),
	}

	if err := cfg.Validate(); err != nil {
		return err
	}
	AppConfig = cfg
	return nil
}

// Validate memastikan konfigurasi wajib terisi sebelum aplikasi berjalan.
func (c *Config) Validate() error {
	var problems []string
	if c.DatabaseURL == "" {
		if c.DBHost == "" {
			problems = append(problems, "DB_HOST wajib diisi (atau set DATABASE_URL)")
		}
		if c.DBPort == "" {
			problems = append(problems, "DB_PORT wajib diisi")
		}
		if c.DBName == "" {
			problems = append(problems, "DB_NAME wajib diisi")
		}
		if c.DBUser == "" {
			problems = append(problems, "DB_USER wajib diisi")
		}
	}
	if len(c.JWTAccessSecret) < 32 {
		problems = append(problems, "JWT_SECRET wajib diisi minimal 32 karakter")
	}
	if c.JWTSessionTTL <= 0 {
		problems = append(problems, "JWT_SESSION_TTL harus lebih dari 0")
	}
	switch c.CookieSameSite {
	case "lax", "strict", "none":
	default:
		problems = append(problems, "COOKIE_SAMESITE harus lax, strict, atau none")
	}
	if c.CookieSameSite == "none" && !c.CookieSecure {
		problems = append(problems, "COOKIE_SAMESITE=none memerlukan COOKIE_SECURE=true (browser menolak SameSite=None tanpa Secure)")
	}
	if c.AppEnv == "production" && !c.CookieSecure {
		problems = append(problems, "COOKIE_SECURE harus true saat APP_ENV=production")
	}
	for _, origin := range c.CORSOrigins {
		if !validCORSOrigin(origin) {
			problems = append(problems, fmt.Sprintf("CORS_ORIGINS berisi origin tidak valid: %q (gunakan scheme + host eksplisit, tanpa wildcard/path)", origin))
		}
	}
	if c.BcryptCost < 10 || c.BcryptCost > 15 {
		problems = append(problems, "BCRYPT_COST harus antara 10 dan 15")
	}
	if c.CoachRateLimitPerMin < 0 {
		problems = append(problems, "COACH_RATE_LIMIT_PER_MIN tidak boleh negatif")
	}
	if len(problems) > 0 {
		return errors.New("konfigurasi tidak valid: " + strings.Join(problems, "; "))
	}
	return nil
}

// IsDevelopment menandai lingkungan lokal untuk perilaku yang lebih longgar
// (mis. cookie tidak memaksa Secure).
func (c *Config) IsDevelopment() bool { return c.AppEnv == "development" }

// validCORSOrigin memastikan origin CORS berupa scheme + host eksplisit.
// Wildcard ditolak karena CORS memakai credentials (cookie), sehingga
// Access-Control-Allow-Origin tidak boleh "*" maupun pola subdomain liar.
func validCORSOrigin(origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" || strings.Contains(origin, "*") {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	if u.Host == "" || u.User != nil {
		return false
	}
	if u.Path != "" && u.Path != "/" {
		return false
	}
	return u.RawQuery == "" && u.Fragment == ""
}

// DSN membangun connection string libpq untuk driver GORM/pgx.
func (c *Config) DSN() string {
	if c.DatabaseURL != "" {
		return c.DatabaseURL
	}
	return fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=Asia/Jakarta",
		c.DBHost, c.DBUser, c.DBPassword, c.DBName, c.DBPort, c.DBSSLMode)
}

// normalizeAddr memastikan PORT dalam format alamat listen Fiber.
// Platform hosting biasanya memberi "8080" (tanpa titik dua), sementara
// Fiber butuh ":8080". Nilai ":8080" tetap dipakai apa adanya.
func normalizeAddr(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ":3000"
	}
	if !strings.HasPrefix(raw, ":") {
		return ":" + raw
	}
	return raw
}

func getEnvString(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(val)
	if err != nil || parsed <= 0 {
		log.Printf("Warning: %s tidak valid (%q), pakai default %d", key, val, fallback)
		return fallback
	}
	return parsed
}

func getEnvBool(key string, fallback bool) bool {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(val)
	if err != nil {
		log.Printf("Warning: %s tidak valid (%q), pakai default %t", key, val, fallback)
		return fallback
	}
	return parsed
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(val)
	if err != nil || parsed <= 0 {
		log.Printf("Warning: %s tidak valid (%q), pakai default %s", key, val, fallback)
		return fallback
	}
	return parsed
}

func getEnvList(key string, fallback []string) []string {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	parts := strings.Split(val, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}
