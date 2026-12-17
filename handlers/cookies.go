package handlers

import (
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/gofiber/fiber/v2"
)

func cookieSameSite(cfg *config.Config) string {
	switch cfg.CookieSameSite {
	case "strict":
		return fiber.CookieSameSiteStrictMode
	case "none":
		return fiber.CookieSameSiteNoneMode
	default:
		return fiber.CookieSameSiteLaxMode
	}
}

// setAuthCookies menaruh JWT sesi di cookie httpOnly.
// Token tidak pernah dikembalikan di body JSON.
func setAuthCookies(c *fiber.Ctx, cfg *config.Config, pair *services.TokenPair) {
	c.Cookie(&fiber.Cookie{
		Name:     config.AccessCookieName,
		Value:    pair.AccessToken,
		Path:     "/",
		Domain:   cfg.CookieDomain,
		Expires:  pair.AccessExpiresAt,
		HTTPOnly: true,
		Secure:   cfg.CookieSecure,
		SameSite: cookieSameSite(cfg),
	})
}

// clearAuthCookies menghapus cookie sesi saat logout / sesi tidak valid.
func clearAuthCookies(c *fiber.Ctx, cfg *config.Config) {
	c.Cookie(&fiber.Cookie{
		Name:     config.AccessCookieName,
		Value:    "",
		Path:     "/",
		Domain:   cfg.CookieDomain,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HTTPOnly: true,
		Secure:   cfg.CookieSecure,
		SameSite: cookieSameSite(cfg),
	})
}
