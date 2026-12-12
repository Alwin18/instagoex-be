package reel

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

func (h *Handler) Feed(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	limit := pagination.ParseLimit(c.Query("limit"), 10, 30)
	items, meta, err := h.svc.Feed(c.UserContext(), uid, c.Query("mode"), c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Reels berhasil diambil", items, meta)
}

func (h *Handler) Create(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	var req CreateReelRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	res, err := h.svc.Create(c.UserContext(), uid, req)
	if err != nil {
		return err
	}
	return response.Created(c, "Reels diterbitkan", res)
}

func (h *Handler) Delete(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	rid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID reels tidak valid", nil)
	}
	if err := h.svc.Delete(c.UserContext(), uid, rid); err != nil {
		return err
	}
	return response.OK[any](c, "Reels dihapus", nil)
}

func (h *Handler) Like(c *fiber.Ctx) error   { return h.toggleLike(c, true) }
func (h *Handler) Unlike(c *fiber.Ctx) error { return h.toggleLike(c, false) }

func (h *Handler) toggleLike(c *fiber.Ctx, like bool) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	rid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID reels tidak valid", nil)
	}
	if err := h.svc.SetLike(c.UserContext(), uid, rid, like); err != nil {
		return err
	}
	return response.OK[any](c, "Status suka reels diperbarui", nil)
}

func (h *Handler) Save(c *fiber.Ctx) error   { return h.toggleSave(c, true) }
func (h *Handler) Unsave(c *fiber.Ctx) error { return h.toggleSave(c, false) }

func (h *Handler) toggleSave(c *fiber.Ctx, save bool) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	rid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID reels tidak valid", nil)
	}
	if err := h.svc.SetSave(c.UserContext(), uid, rid, save); err != nil {
		return err
	}
	return response.OK[any](c, "Status simpan reels diperbarui", nil)
}

func (h *Handler) Repost(c *fiber.Ctx) error   { return h.toggleRepost(c, true) }
func (h *Handler) Unrepost(c *fiber.Ctx) error { return h.toggleRepost(c, false) }

func (h *Handler) toggleRepost(c *fiber.Ctx, repost bool) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	rid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID reels tidak valid", nil)
	}
	if err := h.svc.SetRepost(c.UserContext(), uid, rid, repost); err != nil {
		return err
	}
	return response.OK[any](c, "Status repost reels diperbarui", nil)
}

func (h *Handler) ListComments(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	rid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID reels tidak valid", nil)
	}
	limit := pagination.ParseLimit(c.Query("limit"), 20, 50)
	items, meta, err := h.svc.ListComments(c.UserContext(), uid, rid, c.Query("sort"), c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Komentar reels diambil", items, meta)
}

func (h *Handler) AddComment(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	rid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID reels tidak valid", nil)
	}
	var req CreateCommentRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	res, err := h.svc.AddComment(c.UserContext(), uid, rid, req)
	if err != nil {
		return err
	}
	return response.Created(c, "Komentar reels ditambahkan", res)
}
