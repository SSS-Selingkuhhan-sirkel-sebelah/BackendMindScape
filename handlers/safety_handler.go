package handlers

import (
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// SafetyHandler menangani safety net F8. Endpoint ini sengaja tidak memakai
// consent agar tombol bantuan selalu dapat diakses.
type SafetyHandler struct {
	svc *services.SafetyService
}

func NewSafetyHandler(svc *services.SafetyService) *SafetyHandler {
	return &SafetyHandler{svc: svc}
}

// Status menangani GET /v1/safety/status.
func (h *SafetyHandler) Status(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	status, err := h.svc.Status(c.UserContext(), services.SafetyInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromSafetyStatus(status))
}

// Help menangani POST /v1/safety/help. Body opsional; default tombol manual.
func (h *SafetyHandler) Help(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.SafetyHelpRequest
	if len(c.Body()) > 0 {
		if err := parseStrictBody(c, &req); err != nil {
			return respondError(c, err)
		}
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	status, err := h.svc.Help(c.UserContext(), services.SafetyHelpInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		Trigger:  req.Trigger,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromSafetyStatus(status))
}

// Acknowledge menangani POST /v1/safety/events/:id/acknowledge.
func (h *SafetyHandler) Acknowledge(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	eventID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return respondError(c, utils.BadRequest(utils.CodeValidation, "id safety event tidak valid"))
	}

	result, err := h.svc.Acknowledge(c.UserContext(), user.ID, eventID)
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromSafetyAck(result))
}
