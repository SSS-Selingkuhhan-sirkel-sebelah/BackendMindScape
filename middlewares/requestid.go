package middlewares

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/requestid"
)

// ContextKeyRequestID adalah key Locals untuk request ID.
const ContextKeyRequestID = "requestid"

// RequestID memberi setiap request ID unik (dipakai di log & response header).
func RequestID() fiber.Handler {
	return requestid.New(requestid.Config{
		Header:     fiber.HeaderXRequestID,
		ContextKey: ContextKeyRequestID,
	})
}
