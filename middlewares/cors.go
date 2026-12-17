package middlewares

import (
	"strings"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
)

const (
	corsMethods = "GET,POST,PUT,PATCH,DELETE,OPTIONS"
	corsHeaders = "Origin, Content-Type, Accept, Authorization, X-Request-ID"
)

// CORS membungkus middleware CORS Fiber dengan credentials aktif (cookie
// autentikasi) dan daftar origin eksplisit. Daftar kosong tidak boleh
// membuat Fiber menganggap AllowOrigins sebagai "*" (yang akan panic saat
// AllowCredentials=true).
func CORS(cfg *config.Config) fiber.Handler {
	origins := allowedOrigins(cfg.CORSOrigins)

	c := cors.Config{
		AllowMethods:     corsMethods,
		AllowHeaders:     corsHeaders,
		ExposeHeaders:    "X-Request-ID",
		AllowCredentials: true,
		MaxAge:           600,
	}
	if len(origins) == 0 {
		// AllowOriginsFunc non-nil mencegah Fiber mengisi default "*".
		// Fungsi selalu false: tidak ada origin lintas situs yang diizinkan.
		c.AllowOriginsFunc = func(string) bool { return false }
		return cors.New(c)
	}
	c.AllowOrigins = strings.Join(origins, ",")
	return cors.New(c)
}

// allowedOrigins menormalkan daftar origin dan membuang nilai kosong atau
// wildcard secara defensif (validasi config sudah menolak wildcard).
func allowedOrigins(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, origin := range raw {
		normalized := normalizeOrigin(origin)
		if normalized == "" {
			continue
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out
}

func normalizeOrigin(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	raw = strings.TrimSuffix(raw, "/")
	if raw == "" || strings.Contains(raw, "*") {
		return ""
	}
	return raw
}
