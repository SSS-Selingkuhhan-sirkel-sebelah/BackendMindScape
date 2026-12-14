package handlers

import (
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// ConsentHandler menangani endpoint consent.
type ConsentHandler struct {
	svc *services.ConsentService
}

func NewConsentHandler(svc *services.ConsentService) *ConsentHandler {
	return &ConsentHandler{svc: svc}
}

// List menangani GET /v1/consents.
func (h *ConsentHandler) List(c *fiber.Ctx) error {
	userID := middlewares.CurrentUserID(c)
	if userID == uuid.Nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}
	rows, err := h.svc.List(c.UserContext(), userID)
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, consentPayload(rows))
}

// Update menangani PUT /v1/consents.
func (h *ConsentHandler) Update(c *fiber.Ctx) error {
	userID := middlewares.CurrentUserID(c)
	if userID == uuid.Nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.ConsentUpdateRequest
	if err := parseBody(c, &req); err != nil {
		return respondError(c, err)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	rows, err := h.svc.Update(c.UserContext(), userID, req.ToConsentMap(), req.PolicyVersion)
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, consentPayload(rows))
}

// consentPayload membungkus daftar consent + daftar sinyal yang tersedia,
// sehingga frontend bisa merender toggle lengkap walau user belum pernah mengisi.
func consentPayload(rows []users.Consent) fiber.Map {
	out := make([]dto.ConsentResponse, 0, len(rows))
	for i := range rows {
		out = append(out, dto.FromConsent(&rows[i]))
	}
	signals := make([]string, 0, len(dto.Signals))
	for _, s := range dto.Signals {
		signals = append(signals, string(s))
	}
	return fiber.Map{"consents": out, "available_signals": signals}
}
