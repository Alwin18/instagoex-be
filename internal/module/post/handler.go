package post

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

func (h *Handler) HomeFeed(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	limit := pagination.ParseLimit(c.Query("limit"), 10, 30)
	items, meta, err := h.svc.HomeFeed(c.UserContext(), uid, c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Berhasil mengambil feed", items, meta)
}

func (h *Handler) Create(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	var req CreatePostRequest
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
	return response.Created(c, "Postingan berhasil dibuat", res)
}

func (h *Handler) GetDetail(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	postID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID postingan tidak valid", nil)
	}
	res, err := h.svc.GetDetail(c.UserContext(), uid, postID)
	if err != nil {
		return err
	}
	return response.OK(c, "Detail postingan", res)
}

func (h *Handler) Delete(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	postID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID postingan tidak valid", nil)
	}
	if err := h.svc.Delete(c.UserContext(), uid, postID); err != nil {
		return err
	}
	return response.OK[any](c, "Postingan dihapus", nil)
}

func (h *Handler) Like(c *fiber.Ctx) error   { return h.toggleLike(c, true) }
func (h *Handler) Unlike(c *fiber.Ctx) error { return h.toggleLike(c, false) }

func (h *Handler) toggleLike(c *fiber.Ctx, like bool) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	postID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID postingan tidak valid", nil)
	}
	if err := h.svc.SetLike(c.UserContext(), uid, postID, like); err != nil {
		return err
	}
	return response.OK[any](c, "Status suka diperbarui", nil)
}

func (h *Handler) Save(c *fiber.Ctx) error   { return h.toggleSave(c, true) }
func (h *Handler) Unsave(c *fiber.Ctx) error { return h.toggleSave(c, false) }

func (h *Handler) toggleSave(c *fiber.Ctx, save bool) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	postID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID postingan tidak valid", nil)
	}
	if err := h.svc.SetSave(c.UserContext(), uid, postID, save); err != nil {
		return err
	}
	return response.OK[any](c, "Status simpan diperbarui", nil)
}

func (h *Handler) Repost(c *fiber.Ctx) error   { return h.toggleRepost(c, true) }
func (h *Handler) Unrepost(c *fiber.Ctx) error { return h.toggleRepost(c, false) }

func (h *Handler) toggleRepost(c *fiber.Ctx, repost bool) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	postID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID postingan tidak valid", nil)
	}
	if err := h.svc.SetRepost(c.UserContext(), uid, postID, repost); err != nil {
		return err
	}
	return response.OK[any](c, "Status repost diperbarui", nil)
}

func (h *Handler) Share(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	postID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID postingan tidak valid", nil)
	}
	if err := h.svc.RecordShare(c.UserContext(), uid, postID); err != nil {
		return err
	}
	return response.OK[any](c, "Bagikan dicatat", nil)
}

func (h *Handler) ListComments(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	postID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID postingan tidak valid", nil)
	}
	limit := pagination.ParseLimit(c.Query("limit"), 20, 50)
	items, meta, err := h.svc.ListComments(c.UserContext(), uid, postID, c.Query("sort"), c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Komentar berhasil diambil", items, meta)
}

func (h *Handler) AddComment(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	postID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID postingan tidak valid", nil)
	}
	var req CreateCommentRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	res, err := h.svc.AddComment(c.UserContext(), uid, postID, req)
	if err != nil {
		return err
	}
	return response.Created(c, "Komentar ditambahkan", res)
}

func (h *Handler) LikeComment(c *fiber.Ctx) error   { return h.toggleCommentLike(c, true) }
func (h *Handler) UnlikeComment(c *fiber.Ctx) error { return h.toggleCommentLike(c, false) }

func (h *Handler) toggleCommentLike(c *fiber.Ctx, like bool) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	commentID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID komentar tidak valid", nil)
	}
	if err := h.svc.SetCommentLike(c.UserContext(), uid, commentID, like); err != nil {
		return err
	}
	return response.OK[any](c, "Status suka komentar diperbarui", nil)
}

func (h *Handler) PinComment(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	commentID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID komentar tidak valid", nil)
	}
	var req PinCommentRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	if err := h.svc.PinComment(c.UserContext(), uid, commentID, *req.IsPinned); err != nil {
		return err
	}
	return response.OK[any](c, "Status sematan komentar diperbarui", nil)
}

func (h *Handler) DeleteComment(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	commentID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID komentar tidak valid", nil)
	}
	if err := h.svc.DeleteComment(c.UserContext(), uid, commentID); err != nil {
		return err
	}
	return response.OK[any](c, "Komentar dihapus", nil)
}
