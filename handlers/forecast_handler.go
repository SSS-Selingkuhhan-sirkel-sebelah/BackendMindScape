package handlers

import (
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// ForecastHandler menangani endpoint forecast burnout 7 hari (F10).
type ForecastHandler struct {
	svc *services.ForecastService
}

func NewForecastHandler(svc *services.ForecastService) *ForecastHandler {
	return &ForecastHandler{svc: svc}
}

// Get menangani GET /v1/forecast.
func (h *ForecastHandler) Get(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	result, err := h.svc.Get(c.UserContext(), services.ForecastInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromForecast(result))
}
