package utils

import (
	"github.com/gofiber/fiber/v2"
)

// Envelope adalah bentuk response JSON yang konsisten untuk seluruh API.
//   - sukses : {"data": ..., "error": null}
//   - gagal  : {"data": null, "error": {"code": "...", "message": "...", "details": ...}}
type Envelope struct {
	Data  any        `json:"data"`
	Error *ErrorBody `json:"error"`
	Meta  *Meta      `json:"meta,omitempty"`
}

// ErrorBody adalah representasi error yang aman untuk klien.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// Meta menampung metadata pagination.
type Meta struct {
	Page       int   `json:"page"`
	PerPage    int   `json:"per_page"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

// OK mengirim response sukses 200.
func OK(c *fiber.Ctx, data any) error {
	return c.Status(fiber.StatusOK).JSON(Envelope{Data: data})
}

// Created mengirim response sukses 201.
func Created(c *fiber.Ctx, data any) error {
	return c.Status(fiber.StatusCreated).JSON(Envelope{Data: data})
}

// OKWithMeta mengirim response sukses beserta metadata pagination.
func OKWithMeta(c *fiber.Ctx, data any, meta *Meta) error {
	return c.Status(fiber.StatusOK).JSON(Envelope{Data: data, Meta: meta})
}

// NoContent mengirim 204 tanpa body.
func NoContent(c *fiber.Ctx) error {
	return c.SendStatus(fiber.StatusNoContent)
}

// Fail mengirim response error sesuai AppError.
func Fail(c *fiber.Ctx, err error) error {
	appErr := AsAppError(err)
	return c.Status(appErr.Status).JSON(Envelope{
		Error: &ErrorBody{
			Code:    appErr.Code,
			Message: appErr.Message,
			Details: appErr.Details,
		},
	})
}
