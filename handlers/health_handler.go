package handlers

import (
	"context"
	"time"

	database "github.com/ehanz12/BackendMindScape/databases"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// Health menangani GET /healthz untuk health-check platform hosting.
func Health() fiber.Handler {
	return func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer cancel()

		if err := database.Ping(ctx); err != nil {
			return utils.Fail(c, utils.New(fiber.StatusServiceUnavailable,
				"DATABASE_UNAVAILABLE", "Database tidak dapat dijangkau"))
		}

		return utils.OK(c, fiber.Map{
			"status":   "ok",
			"database": "up",
			"time":     time.Now().UTC(),
		})
	}
}
