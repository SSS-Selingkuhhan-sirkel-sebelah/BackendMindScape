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

// setAuthCookies menaruh access & refresh token di cookie httpOnly.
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
	c.Cookie(&fiber.Cookie{
		Name:     config.RefreshCookieName,
		Value:    pair.RefreshToken,
		Path:     "/api/v1/auth",
		Domain:   cfg.CookieDomain,
		Expires:  pair.RefreshExpiresAt,
		HTTPOnly: true,
		Secure:   cfg.CookieSecure,
		SameSite: cookieSameSite(cfg),
	})
}

// clearAuthCookies menghapus kedua cookie saat logout / sesi tidak valid.
func clearAuthCookies(c *fiber.Ctx, cfg *config.Config) {
	expired := time.Unix(0, 0)
	for _, cookie := range []*fiber.Cookie{
		{Name: config.AccessCookieName, Path: "/"},
		{Name: config.RefreshCookieName, Path: "/api/v1/auth"},
	} {
		cookie.Value = ""
		cookie.Expires = expired
		cookie.MaxAge = -1
		cookie.Domain = cfg.CookieDomain
		cookie.HTTPOnly = true
		cookie.Secure = cfg.CookieSecure
		cookie.SameSite = cookieSameSite(cfg)
		c.Cookie(cookie)
	}
}
