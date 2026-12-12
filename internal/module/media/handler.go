package media

import (
	"insta-go/internal/http/middleware"
	apperr "insta-go/internal/shared/errors"
	"insta-go/internal/shared/response"
	"insta-go/internal/shared/validator"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type Handler struct {
	svc *Service
	val *validator.Validator
}

func NewHandler(svc *Service, val *validator.Validator) *Handler {
	return &Handler{svc: svc, val: val}
}

func (h *Handler) Presign(c *fiber.Ctx) error {
	userID, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}

	var req PresignRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}

	res, err := h.svc.Presign(c.UserContext(), userID, req)
	if err != nil {
		return err
	}
	return response.Created(c, "URL unggahan berhasil dibuat", res)
}

func (h *Handler) Complete(c *fiber.Ctx) error {
	userID, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}

	mediaID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID media tidak valid", nil)
	}

	res, err := h.svc.Complete(c.UserContext(), userID, mediaID)
	if err != nil {
		return err
	}
	return response.OK(c, "Media berhasil diverifikasi", res)
}
