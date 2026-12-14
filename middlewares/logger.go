package middlewares

import (
	"log"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// Logger mencatat method, path, status, latency, dan identitas request.
// Body, query, cookie, dan header sensitif TIDAK pernah dicatat.
func Logger() fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()

		userID := "-"
		if id, ok := c.Locals(ContextKeyUserID).(uuid.UUID); ok && id != uuid.Nil {
			userID = id.String()
		}

		log.Printf("http method=%s path=%s status=%d latency=%s ip=%s request_id=%v user_id=%s",
			c.Method(), c.Path(), c.Response().StatusCode(),
			time.Since(start).Round(time.Millisecond), c.IP(),
			c.Locals(ContextKeyRequestID), userID)

		return err
	}
}
