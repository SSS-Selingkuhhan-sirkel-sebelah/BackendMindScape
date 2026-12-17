package middlewares

import (
	"net/url"
	"strings"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// OriginCheck melindungi request yang mengubah state (POST/PUT/PATCH/DELETE)
// dari CSRF lintas origin, terutama saat cookie memakai SameSite=None.
// Origin (fallback Referer) harus cocok dengan CORS_ORIGINS atau host request
// sendiri. Request tanpa Origin/Referer (curl, Postman, test) tetap lolos
// karena tidak membawa cookie browser lintas situs.
func OriginCheck(cfg *config.Config) fiber.Handler {
	allowed := make(map[string]struct{})
	for _, origin := range allowedOrigins(cfg.CORSOrigins) {
		allowed[origin] = struct{}{}
	}

	return func(c *fiber.Ctx) error {
		switch c.Method() {
		case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions, fiber.MethodTrace:
			return c.Next()
		}

		raw := strings.TrimSpace(c.Get(fiber.HeaderOrigin))
		if raw == "" {
			raw = strings.TrimSpace(c.Get(fiber.HeaderReferer))
		}
		if raw == "" {
			return c.Next()
		}

		origin, ok := requestOrigin(raw)
		if !ok {
			return utils.Forbidden("Origin tidak diizinkan")
		}
		if _, ok := allowed[origin]; ok {
			return c.Next()
		}
		host := c.Hostname()
		if host == "" {
			host = c.Get(fiber.HeaderHost)
		}
		if sameRequestHost(origin, host) {
			return c.Next()
		}
		return utils.Forbidden("Origin tidak diizinkan")
	}
}

// requestOrigin mengambil scheme + host dari header Origin atau Referer.
func requestOrigin(raw string) (string, bool) {
	if raw == "" || raw == "null" {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", false
	}
	origin := normalizeOrigin(u.Scheme + "://" + u.Host)
	if origin == "" {
		return "", false
	}
	return origin, true
}

// sameRequestHost mengizinkan request same-origin (mis. frontend dan API
// disajikan lewat reverse proxy yang sama). Scheme tidak dibandingkan agar
// tetap benar di belakang TLS terminator.
func sameRequestHost(origin, host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, host)
}
