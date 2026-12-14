package handlers

import (
	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/middlewares"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// PrivacyHandler menangani pusat privasi (F13), termasuk penghapusan seluruh
// data dalam satu transaksi.
type PrivacyHandler struct {
	svc *services.PrivacyService
	cfg *config.Config
}

func NewPrivacyHandler(svc *services.PrivacyService, cfg *config.Config) *PrivacyHandler {
	return &PrivacyHandler{svc: svc, cfg: cfg}
}

// DeleteMyData menangani DELETE /v1/me/data. Body wajib berisi
// {"confirm":"HAPUS"}; setelah berhasil, cookie sesi dibersihkan.
func (h *PrivacyHandler) DeleteMyData(c *fiber.Ctx) error {
	user := middlewares.CurrentUser(c)
	if user == nil {
		return utils.Fail(c, utils.Unauthorized("Autentikasi diperlukan"))
	}

	var req dto.DeleteMyDataRequest
	if err := parseStrictBody(c, &req); err != nil {
		return respondError(c, err)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	result, err := h.svc.DeleteAllData(c.UserContext(), user.ID)
	if err != nil {
		return respondError(c, err)
	}

	clearAuthCookies(c, h.cfg)
	return utils.OK(c, dto.FromDeleteAllData(result))
}
