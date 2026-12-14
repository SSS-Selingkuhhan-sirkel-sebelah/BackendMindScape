package handlers

import (
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// QuestHandler menangani Recharge Quests harian (F11).
type QuestHandler struct {
	svc *services.QuestService
}

func NewQuestHandler(svc *services.QuestService) *QuestHandler {
	return &QuestHandler{svc: svc}
}

// Today menangani GET /v1/quests/today.
func (h *QuestHandler) Today(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	result, err := h.svc.Today(c.UserContext(), services.QuestTodayInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		IsDemo:   user.IsDemo,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromQuestToday(result))
}

// Respond menangani POST /v1/quests/:id/respond. `id` adalah UUID quest_log.
func (h *QuestHandler) Respond(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	logID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return respondError(c, utils.BadRequest(utils.CodeValidation, "id quest tidak valid"))
	}

	var req dto.QuestRespondRequest
	if err := parseStrictBody(c, &req); err != nil {
		return respondError(c, err)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	result, err := h.svc.Respond(c.UserContext(), services.QuestRespondInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		LogID:    logID,
		Action:   req.Action,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromQuestRespond(result))
}

// Feedback menangani POST /v1/feedback. Endpoint ini kompatibel dengan tabel
// endpoint PRD dan memakai quest_log_id di body.
func (h *QuestHandler) Feedback(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.QuestFeedbackRequest
	if err := parseStrictBody(c, &req); err != nil {
		return respondError(c, err)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	logID, err := uuid.Parse(req.QuestLogID)
	if err != nil {
		return respondError(c, utils.BadRequest(utils.CodeValidation, "quest_log_id tidak valid"))
	}

	result, err := h.svc.Respond(c.UserContext(), services.QuestRespondInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		LogID:    logID,
		Action:   req.Action,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromQuestRespond(result))
}
