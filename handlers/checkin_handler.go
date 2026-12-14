package handlers

import (
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// CheckinHandler menangani endpoint check-in harian.
type CheckinHandler struct {
	svc *services.CheckinService
}

func NewCheckinHandler(svc *services.CheckinService) *CheckinHandler {
	return &CheckinHandler{svc: svc}
}

// Upsert menangani POST /v1/checkins (buat atau isi ulang hari yang sama).
func (h *CheckinHandler) Upsert(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.CheckinUpsertRequest
	if err := parseBody(c, &req); err != nil {
		return respondError(c, err)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	result, err := h.svc.Upsert(c.UserContext(), services.UpsertCheckinInput{
		UserID:      user.ID,
		Timezone:    user.Timezone,
		CheckinDate: req.CheckinDate,
		Mood:        req.Mood,
		Energy:      req.Energy,
		StressSelf:  req.StressSelf,
		SleepHours:  req.SleepHours,
		Note:        req.Note,
		Tags:        req.Tags,
	})
	if err != nil {
		return respondError(c, err)
	}

	resp := dto.FromCheckin(result.Checkin)
	if result.Safety != nil {
		safety := dto.FromSafetyStatus(result.Safety)
		resp.Safety = &safety
	}
	if result.Created {
		return utils.Created(c, resp)
	}
	return utils.OK(c, resp)
}

// List menangani GET /v1/checkins?from=YYYY-MM-DD&to=YYYY-MM-DD.
func (h *CheckinHandler) List(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	result, err := h.svc.List(c.UserContext(), user.ID, user.Timezone,
		c.Query("from"), c.Query("to"))
	if err != nil {
		return respondError(c, err)
	}

	rows := make([]dto.CheckinResponse, 0, len(result.Rows))
	for i := range result.Rows {
		rows = append(rows, dto.FromCheckin(&result.Rows[i]))
	}
	return utils.OK(c, dto.CheckinListResponse{
		From:     result.From.Format("2006-01-02"),
		To:       result.To.Format("2006-01-02"),
		Checkins: rows,
	})
}

// Tags menangani GET /v1/activity-tags (katalog tag check-in).
func (h *CheckinHandler) Tags(c *fiber.Ctx) error {
	rows, err := h.svc.ListTags(c.UserContext())
	if err != nil {
		return respondError(c, err)
	}
	tags := make([]dto.ActivityTagResponse, 0, len(rows))
	for i := range rows {
		tags = append(tags, dto.FromActivityTag(&rows[i]))
	}
	return utils.OK(c, dto.ActivityTagListResponse{Tags: tags})
}
