package handlers

import (
	"strconv"
	"strings"

	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// ActivityHandler menangani endpoint pelacakan waktu aktif web.
type ActivityHandler struct {
	svc *services.ActivityService
}

func NewActivityHandler(svc *services.ActivityService) *ActivityHandler {
	return &ActivityHandler{svc: svc}
}

// Start menangani POST /v1/activity/sessions/start.
// Body boleh kosong; seluruh timestamp ditentukan server.
func (h *ActivityHandler) Start(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	if len(c.Body()) > 0 {
		var req dto.ActivityStartRequest
		if err := parseStrictBody(c, &req); err != nil {
			return respondError(c, err)
		}
	}

	result, err := h.svc.Start(c.UserContext(), services.ActivityStartInput{
		ActivityInput: activityInput(user),
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.Created(c, dto.FromActivitySession(result))
}

// Heartbeat menangani POST /v1/activity/sessions/heartbeat.
func (h *ActivityHandler) Heartbeat(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.ActivityHeartbeatRequest
	if err := parseStrictBody(c, &req); err != nil {
		return respondError(c, err)
	}
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}
	req.Normalize()

	result, err := h.svc.Heartbeat(c.UserContext(), services.ActivityHeartbeatInput{
		ActivityInput:  activityInput(user),
		SessionID:      req.SessionID,
		TabSwitchDelta: req.TabSwitchDelta,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromActivitySession(result))
}

// Stop menangani POST /v1/activity/sessions/stop.
func (h *ActivityHandler) Stop(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.ActivityStopRequest
	if err := parseStrictBody(c, &req); err != nil {
		return respondError(c, err)
	}
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}
	req.Normalize()

	result, err := h.svc.Stop(c.UserContext(), services.ActivityStopInput{
		ActivityInput:  activityInput(user),
		SessionID:      req.SessionID,
		TabSwitchDelta: req.TabSwitchDelta,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromActivitySession(result))
}

// Today menangani GET /v1/activity/today.
func (h *ActivityHandler) Today(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	result, err := h.svc.Today(c.UserContext(), activityInput(user))
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromActivityToday(result))
}

// Rhythm menangani GET /v1/activity/rhythm?days=7.
func (h *ActivityHandler) Rhythm(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	raw := strings.TrimSpace(c.Query("days"))
	days := dto.ActivityDefaultRangeDays
	if raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return respondError(c, utils.BadRequest(utils.CodeValidation,
				"Data yang dikirim tidak valid").WithDetails(map[string]string{
				"days": "harus berupa angka",
			}))
		}
		if parsed < dto.ActivityRangeDaysMin || parsed > dto.ActivityRangeDaysMax {
			return respondError(c, utils.BadRequest(utils.CodeValidation,
				"Data yang dikirim tidak valid").WithDetails(map[string]string{
				"days": "harus antara 1 dan 30",
			}))
		}
		days = parsed
	}

	result, err := h.svc.Rhythm(c.UserContext(), services.ActivityRhythmParams{
		ActivityInput: activityInput(user),
		Days:          days,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromActivityRhythm(result))
}

func activityInput(user *users.User) services.ActivityInput {
	return services.ActivityInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		IsDemo:   user.IsDemo,
	}
}
