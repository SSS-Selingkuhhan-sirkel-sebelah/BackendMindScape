package handlers

import (
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// CoachHandler menangani endpoint AI Coach (F7).
type CoachHandler struct {
	svc *services.CoachService
}

func NewCoachHandler(svc *services.CoachService) *CoachHandler {
	return &CoachHandler{svc: svc}
}

// Insight menangani GET /v1/coach/insight. Hasil di-cache per hari lokal dan
// dipakai ulang selama ringkasan angka tidak berubah.
func (h *CoachHandler) Insight(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	result, err := h.svc.DailyInsight(c.UserContext(), services.CoachInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		IsDemo:   user.IsDemo,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromCoachInsight(result))
}

// Chat menangani POST /v1/coach/chat. Pesan yang terdeteksi berisiko tidak
// pernah dikirim ke LLM; server mengembalikan kartu bantuan deterministik.
func (h *CoachHandler) Chat(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.CoachChatRequest
	if err := parseStrictBody(c, &req); err != nil {
		return respondError(c, err)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	var threadID *uuid.UUID
	if req.ThreadID != "" {
		parsed, err := uuid.Parse(req.ThreadID)
		if err != nil {
			return respondError(c, utils.BadRequest(utils.CodeValidation, "thread_id tidak valid"))
		}
		if parsed != uuid.Nil {
			threadID = &parsed
		}
	}

	result, err := h.svc.Chat(c.UserContext(), services.CoachChatInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		IsDemo:   user.IsDemo,
		Message:  req.Message,
		ThreadID: threadID,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromCoachChat(result))
}
