package live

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

func (h *Handler) Start(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	var req StartLiveRequest
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return apperr.Validation("Format JSON tidak valid", nil)
		}
		if err := h.val.Struct(&req); err != nil {
			return err
		}
	}
	res, err := h.svc.Start(c.UserContext(), uid, req.Title)
	if err != nil {
		return err
	}
	return response.Created(c, "Siaran langsung dimulai", res)
}

func (h *Handler) End(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	lid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID siaran tidak valid", nil)
	}
	if err := h.svc.End(c.UserContext(), uid, lid); err != nil {
		return err
	}
	return response.OK[any](c, "Siaran langsung diakhiri", nil)
}

func (h *Handler) GetDetail(c *fiber.Ctx) error {
	lid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID siaran tidak valid", nil)
	}
	res, err := h.svc.GetDetail(c.UserContext(), lid)
	if err != nil {
		return err
	}
	return response.OK(c, "Detail siaran langsung", res)
}

func (h *Handler) AddComment(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	lid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID siaran tidak valid", nil)
	}
	var req CreateLiveCommentRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	res, err := h.svc.AddComment(c.UserContext(), uid, lid, req.Content)
	if err != nil {
		return err
	}
	return response.Created(c, "Komentar live dikirim", res)
}

func (h *Handler) PinComment(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	lid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID siaran tidak valid", nil)
	}
	cid, err := uuid.Parse(c.Params("comment_id"))
	if err != nil {
		return apperr.Validation("ID komentar tidak valid", nil)
	}
	var req PinLiveCommentRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	if err := h.svc.PinComment(c.UserContext(), uid, lid, cid, *req.IsPinned); err != nil {
		return err
	}
	return response.OK[any](c, "Semat komentar live diperbarui", nil)
}

func (h *Handler) Like(c *fiber.Ctx) error {
	lid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID siaran tidak valid", nil)
	}
	if err := h.svc.SendHeart(c.UserContext(), lid); err != nil {
		return err
	}
	return response.OK[any](c, "Heart dikirim", nil)
}
