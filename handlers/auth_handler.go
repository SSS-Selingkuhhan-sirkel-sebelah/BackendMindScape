package handlers

import (
	"strings"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// AuthHandler menangani endpoint autentikasi.
type AuthHandler struct {
	svc *services.AuthService
	cfg *config.Config
}

func NewAuthHandler(svc *services.AuthService, cfg *config.Config) *AuthHandler {
	return &AuthHandler{svc: svc, cfg: cfg}
}

// Register menangani POST /v1/auth/register.
func (h *AuthHandler) Register(c *fiber.Ctx) error {
	var req dto.RegisterRequest
	if err := parseBody(c, &req); err != nil {
		return respondError(c, err)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	user, pair, err := h.svc.Register(c.UserContext(), services.RegisterInput{
		Email:       req.Email,
		Password:    req.Password,
		DisplayName: req.DisplayName,
		Timezone:    req.Timezone,
		Consents:    req.ToConsentMap(),
		UserAgent:   c.Get(fiber.HeaderUserAgent),
	})
	if err != nil {
		return respondError(c, err)
	}

	setAuthCookies(c, h.cfg, pair)
	return utils.Created(c, buildAuthResponse(user, pair))
}

// Login menangani POST /v1/auth/login.
func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var req dto.LoginRequest
	if err := parseBody(c, &req); err != nil {
		return respondError(c, err)
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	user, pair, err := h.svc.Login(c.UserContext(), services.LoginInput{
		Email:     req.Email,
		Password:  req.Password,
		UserAgent: c.Get(fiber.HeaderUserAgent),
	})
	if err != nil {
		return respondError(c, err)
	}

	setAuthCookies(c, h.cfg, pair)
	return utils.OK(c, buildAuthResponse(user, pair))
}

// Logout menangani POST /v1/auth/logout (mencabut sesi + menghapus cookie).
// Sesi dicari dari JWT di cookie (atau Bearer); token kedaluwarsa/rusak
// tetap dibersihkan agar klien bisa keluar.
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	var sessionID uuid.UUID
	if raw := sessionToken(c); raw != "" {
		if claims, err := services.ParseAccessToken(h.cfg.JWTAccessSecret, raw); err == nil {
			sessionID = claims.SessionID
		}
	}
	if err := h.svc.Logout(c.UserContext(), sessionID); err != nil {
		return respondError(c, err)
	}
	clearAuthCookies(c, h.cfg)
	return utils.OK(c, fiber.Map{"logged_out": true})
}

func sessionToken(c *fiber.Ctx) string {
	if v := strings.TrimSpace(c.Cookies(config.AccessCookieName)); v != "" {
		return v
	}
	header := strings.TrimSpace(c.Get(fiber.HeaderAuthorization))
	if len(header) > 7 && strings.EqualFold(header[:7], "bearer ") {
		return strings.TrimSpace(header[7:])
	}
	return ""
}

func buildAuthResponse(user *users.User, pair *services.TokenPair) dto.AuthResponse {
	return dto.AuthResponse{
		User:            dto.FromUser(user),
		AccessExpiresAt: pair.AccessExpiresAt,
	}
}
