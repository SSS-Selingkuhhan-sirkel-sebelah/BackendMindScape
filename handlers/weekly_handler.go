package handlers

import (
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// WeeklyHandler menangani laporan mingguan (F12/X7).
type WeeklyHandler struct {
	svc *services.WeeklyService
}

func NewWeeklyHandler(svc *services.WeeklyService) *WeeklyHandler {
	return &WeeklyHandler{svc: svc}
}

// Get menangani GET /v1/reflection/weekly.
func (h *WeeklyHandler) Get(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	result, err := h.svc.Get(c.UserContext(), services.WeeklyInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromWeekly(result))
}
