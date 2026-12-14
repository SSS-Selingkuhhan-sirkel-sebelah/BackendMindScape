package handlers

import (
	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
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

// Refresh menangani POST /v1/auth/refresh dengan rotasi refresh token.
func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
	user, pair, err := h.svc.Refresh(
		c.UserContext(),
		c.Cookies(config.RefreshCookieName),
		c.Get(fiber.HeaderUserAgent),
	)
	if err != nil {
		clearAuthCookies(c, h.cfg)
		return respondError(c, err)
	}

	setAuthCookies(c, h.cfg, pair)
	return utils.OK(c, buildAuthResponse(user, pair))
}

// Logout menangani POST /v1/auth/logout (mencabut sesi + menghapus cookie).
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	if err := h.svc.Logout(c.UserContext(), c.Cookies(config.RefreshCookieName)); err != nil {
		return respondError(c, err)
	}
	clearAuthCookies(c, h.cfg)
	return utils.OK(c, fiber.Map{"logged_out": true})
}

func buildAuthResponse(user *users.User, pair *services.TokenPair) dto.AuthResponse {
	return dto.AuthResponse{
		User:             dto.FromUser(user),
		AccessExpiresAt:  pair.AccessExpiresAt,
		RefreshExpiresAt: pair.RefreshExpiresAt,
	}
}
