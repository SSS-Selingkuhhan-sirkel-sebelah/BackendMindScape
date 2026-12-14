package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"strings"

	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// ErrorHandler dipasang di fiber.Config agar semua error (termasuk 404/405)
// memakai envelope JSON yang sama dan tidak membocorkan detail internal.
func ErrorHandler(c *fiber.Ctx, err error) error {
	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		switch fiberErr.Code {
		case fiber.StatusNotFound:
			return utils.Fail(c, utils.NotFound("Endpoint tidak ditemukan"))
		case fiber.StatusMethodNotAllowed:
			return utils.Fail(c, utils.New(fiber.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Metode HTTP tidak didukung"))
		case fiber.StatusRequestEntityTooLarge:
			return utils.Fail(c, utils.New(fiber.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Body request terlalu besar"))
		default:
			return utils.Fail(c, utils.New(fiberErr.Code, "HTTP_ERROR", fiberErr.Message))
		}
	}

	appErr := utils.AsAppError(err)
	if appErr.Code == utils.CodeInternal {
		log.Printf("internal error request_id=%v path=%s err=%v", c.Locals(middlewares.ContextKeyRequestID), c.Path(), appErr)
	}
	return utils.Fail(c, appErr)
}

// parseBody membaca JSON body dan mengubah kegagalan parsing menjadi 400.
func parseBody(c *fiber.Ctx, out any) error {
	if len(c.Body()) == 0 {
		return utils.BadRequest(utils.CodeInvalidJSON, "Body JSON wajib diisi")
	}
	if err := c.BodyParser(out); err != nil {
		return utils.BadRequest(utils.CodeInvalidJSON, "Body JSON tidak valid")
	}
	return nil
}

// parseStrictBody seperti parseBody, tetapi menolak field yang tidak dikenal.
// Dipakai pada ingestion agar field terlarang (mis. URL/keystroke mentah)
// tidak pernah diterima, sengaja maupun tidak sengaja.
func parseStrictBody(c *fiber.Ctx, out any) error {
	if len(c.Body()) == 0 {
		return utils.BadRequest(utils.CodeInvalidJSON, "Body JSON wajib diisi")
	}

	dec := json.NewDecoder(bytes.NewReader(c.Body()))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		if field, ok := unknownJSONField(err); ok {
			return utils.BadRequest(utils.CodeValidation, "Field tidak diizinkan").
				WithDetails(map[string]string{"field": field})
		}
		return utils.BadRequest(utils.CodeInvalidJSON, "Body JSON tidak valid")
	}

	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return utils.BadRequest(utils.CodeInvalidJSON, "Body JSON hanya boleh satu objek")
	}
	return nil
}

func unknownJSONField(err error) (string, bool) {
	const prefix = "json: unknown field "
	msg := err.Error()
	if !strings.HasPrefix(msg, prefix) {
		return "", false
	}
	field := strings.Trim(strings.TrimPrefix(msg, prefix), `"`)
	if field == "" {
		return "", false
	}
	return field, true
}

// respondError menulis error bertipe ke response. Error internal dicatat,
// tetapi klien hanya menerima pesan generik.
func respondError(c *fiber.Ctx, err error) error {
	appErr := utils.AsAppError(err)
	if appErr.Code == utils.CodeInternal {
		log.Printf("internal error request_id=%v path=%s err=%v", c.Locals(middlewares.ContextKeyRequestID), c.Path(), appErr)
	}
	return utils.Fail(c, appErr)
}
