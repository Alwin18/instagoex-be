package notification

import (
	"insta-go/internal/http/middleware"
	apperr "insta-go/internal/shared/errors"
	"insta-go/internal/shared/pagination"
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

func (h *Handler) List(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	limit := pagination.ParseLimit(c.Query("limit"), 30, 50)
	items, meta, err := h.svc.ListNotifications(c.UserContext(), uid, c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Daftar notifikasi", items, meta)
}

func (h *Handler) MarkRead(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	var req MarkReadRequest
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return apperr.Validation("Format JSON tidak valid", nil)
		}
		if err := h.val.Struct(&req); err != nil {
			return err
		}
	}
	if err := h.svc.MarkRead(c.UserContext(), uid, req.NotificationIDs); err != nil {
		return err
	}
	return response.OK[any](c, "Notifikasi ditandai terbaca", nil)
}

func (h *Handler) ListFollowRequests(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	limit := pagination.ParseLimit(c.Query("limit"), 20, 50)
	items, meta, err := h.svc.ListFollowRequests(c.UserContext(), uid, c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Daftar permintaan mengikuti", items, meta)
}

func (h *Handler) AcceptFollowRequest(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	reqID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID permintaan tidak valid", nil)
	}
	if err := h.svc.AcceptFollowRequest(c.UserContext(), uid, reqID); err != nil {
		return err
	}
	return response.OK[any](c, "Permintaan mengikuti diterima", nil)
}

func (h *Handler) RejectFollowRequest(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	reqID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID permintaan tidak valid", nil)
	}
	if err := h.svc.RejectFollowRequest(c.UserContext(), uid, reqID); err != nil {
		return err
	}
	return response.OK[any](c, "Permintaan mengikuti ditolak", nil)
}
