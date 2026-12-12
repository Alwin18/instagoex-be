package auth

import (
	"insta-go/internal/http/middleware"
	apperr "insta-go/internal/shared/errors"
	"insta-go/internal/shared/response"
	"insta-go/internal/shared/validator"

	"github.com/gofiber/fiber/v2"
)

type Handler struct {
	svc *Service
	val *validator.Validator
}

func NewHandler(svc *Service, val *validator.Validator) *Handler {
	return &Handler{svc: svc, val: val}
}

func (h *Handler) Register(c *fiber.Ctx) error {
	var req RegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}

	res, err := h.svc.Register(c.UserContext(), req, c.Get("User-Agent"))
	if err != nil {
		return err
	}
	return response.Created(c, "Registrasi berhasil", res)
}

func (h *Handler) Login(c *fiber.Ctx) error {
	var req LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}

	res, err := h.svc.Login(c.UserContext(), req, c.Get("User-Agent"))
	if err != nil {
		return err
	}
	return response.OK(c, "Login berhasil", res)
}

func (h *Handler) Refresh(c *fiber.Ctx) error {
	var req RefreshRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}

	res, err := h.svc.Refresh(c.UserContext(), req, c.Get("User-Agent"))
	if err != nil {
		return err
	}
	return response.OK(c, "Token berhasil diperbarui", res)
}

func (h *Handler) Logout(c *fiber.Ctx) error {
	userID, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}

	var req LogoutRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}

	if err := h.svc.Logout(c.UserContext(), userID, req); err != nil {
		return err
	}
	return response.OK[any](c, "Logout berhasil", nil)
}

func (h *Handler) ChangePassword(c *fiber.Ctx) error {
	userID, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}

	var req ChangePasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}

	if err := h.svc.ChangePassword(c.UserContext(), userID, req); err != nil {
		return err
	}
	return response.OK[any](c, "Kata sandi berhasil diubah", nil)
}
