package middlewares

import (
	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/gofiber/fiber/v2"
)

// Secure menambahkan security header dasar. Aplikasi ini tidak memakai kamera
// atau mikrofon, jadi keduanya diblokir eksplisit lewat Permissions-Policy.
func Secure(cfg *config.Config) fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Set(fiber.HeaderXContentTypeOptions, "nosniff")
		c.Set(fiber.HeaderXFrameOptions, "DENY")
		c.Set(fiber.HeaderReferrerPolicy, "no-referrer")
		c.Set("X-XSS-Protection", "0")
		c.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), interest-cohort=()")
		if !cfg.IsDevelopment() {
			c.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		return c.Next()
	}
}
