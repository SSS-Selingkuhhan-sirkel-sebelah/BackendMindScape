package middlewares

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/ehanz12/BackendMindScape/models/users"
)

// Key Locals yang dipakai middleware auth dan handler.
const (
	ContextKeyUser      = "user"
	ContextKeyUserID    = "userID"
	ContextKeySessionID = "sessionID"
)

// CurrentUser mengambil user yang sudah dimuat middleware auth.
func CurrentUser(c *fiber.Ctx) *users.User {
	if u, ok := c.Locals(ContextKeyUser).(*users.User); ok {
		return u
	}
	return nil
}

// CurrentUserID mengambil id user aktif; uuid.Nil bila belum terautentikasi.
func CurrentUserID(c *fiber.Ctx) uuid.UUID {
	if id, ok := c.Locals(ContextKeyUserID).(uuid.UUID); ok {
		return id
	}
	return uuid.Nil
}

// CurrentSessionID mengambil id sesi aktif.
func CurrentSessionID(c *fiber.Ctx) uuid.UUID {
	if id, ok := c.Locals(ContextKeySessionID).(uuid.UUID); ok {
		return id
	}
	return uuid.Nil
}
