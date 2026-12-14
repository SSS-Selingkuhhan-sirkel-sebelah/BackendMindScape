package middlewares

import (
	"errors"
	"strings"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// Auth memverifikasi access token dari cookie httpOnly (atau header Bearer
// untuk klien non-browser), memastikan sesinya belum dicabut/kedaluwarsa,
// lalu memuat user ke Locals.
func Auth(cfg *config.Config, users *repositories.UserRepository, sessions *repositories.SessionRepository) fiber.Handler {
	return func(c *fiber.Ctx) error {
		raw := extractAccessToken(c)
		if raw == "" {
			if err := utils.Fail(c, utils.Unauthorized("Token akses tidak ditemukan")); err != nil {
				return err
			}
			return nil
		}

		claims, err := services.ParseAccessToken(cfg.JWTAccessSecret, raw)
		if err != nil {
			if errors.Is(err, services.ErrTokenExpired) {
				return utils.Fail(c, utils.TokenExpired("Token akses sudah kedaluwarsa"))
			}
			return utils.Fail(c, utils.Unauthorized("Token akses tidak valid"))
		}

		ctx := c.UserContext()
		session, err := sessions.FindByID(ctx, claims.SessionID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return utils.Fail(c, utils.Unauthorized("Sesi tidak ditemukan"))
		}
		if err != nil {
			return utils.Fail(c, utils.Internal(err))
		}
		if session.RevokedAt != nil || !session.ExpiresAt.After(time.Now().UTC()) || session.UserID != claims.UserID {
			return utils.Fail(c, utils.Unauthorized("Sesi sudah berakhir"))
		}

		user, err := users.FindByID(ctx, claims.UserID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return utils.Fail(c, utils.Unauthorized("Pengguna tidak ditemukan"))
		}
		if err != nil {
			return utils.Fail(c, utils.Internal(err))
		}
		if user.IsDemo && user.DemoExpiresAt != nil && user.DemoExpiresAt.Before(time.Now().UTC()) {
			return utils.Fail(c, utils.Unauthorized("Sesi demo sudah berakhir"))
		}

		c.Locals(ContextKeyUser, user)
		c.Locals(ContextKeyUserID, user.ID)
		c.Locals(ContextKeySessionID, session.ID)
		return c.Next()
	}
}

// extractAccessToken membaca cookie dulu, lalu header Authorization Bearer.
func extractAccessToken(c *fiber.Ctx) string {
	if v := strings.TrimSpace(c.Cookies(config.AccessCookieName)); v != "" {
		return v
	}
	header := strings.TrimSpace(c.Get(fiber.HeaderAuthorization))
	if len(header) > 7 && strings.EqualFold(header[:7], "bearer ") {
		return strings.TrimSpace(header[7:])
	}
	return ""
}
