package middlewares

import (
	"fmt"
	"log"
	"runtime/debug"

	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// Recover menangkap panic agar proses tidak mati dan klien menerima
// response error yang konsisten. Stack trace hanya ditulis ke log server.
func Recover() fiber.Handler {
	return func(c *fiber.Ctx) error {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("panic request_id=%s path=%s err=%v\n%s",
					c.Locals(ContextKeyRequestID), c.Path(), r, debug.Stack())
				_ = utils.Fail(c, utils.Internal(fmt.Errorf("panic: %v", r)))
			}
		}()
		return c.Next()
	}
}
