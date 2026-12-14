package handlers

import (
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// FocusDNAHandler menangani GET /v1/focus-dna.
type FocusDNAHandler struct {
	svc *services.FocusDNAService
}

func NewFocusDNAHandler(svc *services.FocusDNAService) *FocusDNAHandler {
	return &FocusDNAHandler{svc: svc}
}

// Get mengembalikan jam emas, jam lesu, durasi fokus optimal, dan usulan
// jadwal harian. Semua data berasal dari sinyal yang sudah disetujui user.
func (h *FocusDNAHandler) Get(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	result, err := h.svc.Get(c.UserContext(), services.FocusDNAInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		IsDemo:   user.IsDemo,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromFocusDNA(result))
}
