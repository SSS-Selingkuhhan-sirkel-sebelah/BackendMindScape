package handlers

import (
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// WindowHandler menangani ingestion feature window.
type WindowHandler struct {
	svc *services.WindowService
}

func NewWindowHandler(svc *services.WindowService) *WindowHandler {
	return &WindowHandler{svc: svc}
}

// Ingest menangani POST /v1/windows.
// Payload memakai parser ketat: field asing (termasuk user_id, URL, keystroke
// mentah) langsung ditolak 400.
func (h *WindowHandler) Ingest(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.WindowIngestRequest
	if err := parseStrictBody(c, &req); err != nil {
		return respondError(c, err)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	row, created, err := h.svc.Ingest(c.UserContext(), services.IngestWindowInput{
		UserID:         user.ID,
		Timezone:       user.Timezone,
		SessionID:      req.SessionID,
		WindowStart:    req.WindowStart,
		WindowEnd:      req.WindowEnd,
		TypingWPM:      req.TypingWPM,
		ErrorRate:      req.ErrorRate,
		PauseMsMedian:  req.PauseMsMedian,
		TabLeaveCount:  req.TabLeaveCount,
		IdleRatio:      req.IdleRatio,
		ScrollVelocity: req.ScrollVelocity,
		TaskType:       req.TaskType,
	})
	if err != nil {
		return respondError(c, err)
	}

	resp := dto.FromFeatureWindow(row)
	if created {
		return utils.Created(c, resp)
	}
	return utils.OK(c, resp)
}
