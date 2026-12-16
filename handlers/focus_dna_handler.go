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

// GetSchedule menangani GET /v1/focus-dna/schedule?date=YYYY-MM-DD.
func (h *FocusDNAHandler) GetSchedule(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	result, err := h.svc.GetAcceptedSchedule(c.UserContext(), services.FocusDNAAcceptedScheduleGetInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		Date:     c.Query("date"),
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromFocusDNAAcceptedSchedule(result))
}

// PutSchedule menangani PUT /v1/focus-dna/schedule.
func (h *FocusDNAHandler) PutSchedule(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.FocusDNAAcceptedSchedulePutRequest
	if err := parseStrictBody(c, &req); err != nil {
		return respondError(c, err)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	result, err := h.svc.PutAcceptedSchedule(c.UserContext(), services.FocusDNAAcceptedSchedulePutInput{
		UserID:        user.ID,
		Timezone:      user.Timezone,
		Date:          req.Date,
		AcceptedSlots: req.AcceptedSlots,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromFocusDNAAcceptedSchedule(result))
}
