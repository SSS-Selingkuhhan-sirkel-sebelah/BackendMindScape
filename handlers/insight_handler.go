package handlers

import (
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// InsightHandler menangani perhitungan baseline & ringkasan harian.
type InsightHandler struct {
	svc *services.AnalysisService
}

func NewInsightHandler(svc *services.AnalysisService) *InsightHandler {
	return &InsightHandler{svc: svc}
}

// Recompute menangani POST /v1/insights/recompute.
// Body boleh kosong; bila ada, hanya field `date` yang diterima.
func (h *InsightHandler) Recompute(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.InsightRecomputeRequest
	if len(c.Body()) > 0 {
		if err := parseStrictBody(c, &req); err != nil {
			return respondError(c, err)
		}
		req.Normalize()
		if err := req.Validate(); err != nil {
			return respondError(c, err)
		}
	}

	result, err := h.svc.Recompute(c.UserContext(), services.RecomputeInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		Date:     req.Date,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromRecompute(result))
}

// Today menangani GET /v1/insights/today: dashboard hari ini, tren 14 hari,
// dan kartu penjelas. Ringkasan disegarkan hanya bila belum ada atau sudah usang.
func (h *InsightHandler) Today(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	result, err := h.svc.Today(c.UserContext(), services.TodayInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromToday(result))
}
