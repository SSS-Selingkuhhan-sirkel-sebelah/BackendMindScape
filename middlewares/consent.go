package middlewares

import (
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// RequireConsent menolak request bila user belum memberikan consent untuk sinyal
// tertentu. Error memuat details.signal agar frontend bisa membuka toggle yang tepat.
func RequireConsent(repo *repositories.ConsentRepository, signal users.ConsentSignal) fiber.Handler {
	return func(c *fiber.Ctx) error {
		userID := CurrentUserID(c)
		if userID == uuid.Nil {
			return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
		}

		granted, err := repo.IsGranted(c.UserContext(), userID, signal)
		if err != nil {
			return utils.Fail(c, utils.Internal(err))
		}
		if !granted {
			return utils.Fail(c, utils.ConsentRequired(string(signal)))
		}
		return c.Next()
	}
}
