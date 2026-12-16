package handlers

import (
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// FocusSyncHandler menangani sinkronisasi Focus Tasks & Focus Notes lintas perangkat.
type FocusSyncHandler struct {
	svc *services.FocusSyncService
}

func NewFocusSyncHandler(svc *services.FocusSyncService) *FocusSyncHandler {
	return &FocusSyncHandler{svc: svc}
}

// GetTasks menangani GET /v1/focus/tasks?date=YYYY-MM-DD.
func (h *FocusSyncHandler) GetTasks(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	result, err := h.svc.GetTasks(c.UserContext(), services.FocusTasksGetInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		Date:     c.Query("date"),
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromFocusTasks(result))
}

// PutTasks menangani PUT /v1/focus/tasks (full replace per tanggal).
func (h *FocusSyncHandler) PutTasks(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.FocusTasksPutRequest
	if err := parseStrictBody(c, &req); err != nil {
		return respondError(c, err)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	items := make([]services.FocusTaskItem, 0, len(req.Tasks))
	for _, t := range req.Tasks {
		items = append(items, services.FocusTaskItem{
			ID:       t.ID,
			Title:    t.Title,
			Category: t.Category,
			Done:     t.Done,
			Position: t.Position,
		})
	}

	result, err := h.svc.PutTasks(c.UserContext(), services.FocusTasksPutInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		Date:     req.Date,
		Tasks:    items,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromFocusTasks(result))
}

// GetNote menangani GET /v1/focus/notes?date=YYYY-MM-DD (wajib consent focus_notes).
func (h *FocusSyncHandler) GetNote(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	result, err := h.svc.GetNote(c.UserContext(), services.FocusNoteGetInput{
		UserID:   user.ID,
		Timezone: user.Timezone,
		Date:     c.Query("date"),
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromFocusNote(result))
}

// PutNote menangani PUT /v1/focus/notes (wajib consent focus_notes, terenkripsi at rest).
func (h *FocusSyncHandler) PutNote(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.FocusNotePutRequest
	if err := parseStrictBody(c, &req); err != nil {
		return respondError(c, err)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	var sessionID *uuid.UUID
	if req.SessionID != nil {
		parsed, err := uuid.Parse(*req.SessionID)
		if err != nil || parsed == uuid.Nil {
			return respondError(c, utils.BadRequest(utils.CodeValidation, "session_id tidak valid"))
		}
		sessionID = &parsed
	}

	result, err := h.svc.PutNote(c.UserContext(), services.FocusNotePutInput{
		UserID:    user.ID,
		Timezone:  user.Timezone,
		Date:      req.Date,
		Note:      req.Note,
		SessionID: sessionID,
	})
	if err != nil {
		return respondError(c, err)
	}
	return utils.OK(c, dto.FromFocusNote(result))
}
