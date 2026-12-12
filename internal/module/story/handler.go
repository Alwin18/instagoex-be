package story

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

func (h *Handler) Feed(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	res, err := h.svc.Feed(c.UserContext(), uid)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar story aktif", res)
}

func (h *Handler) GetUserStories(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	res, err := h.svc.GetUserStories(c.UserContext(), uid, c.Params("username"))
	if err != nil {
		return err
	}
	return response.OK(c, "Segmen story", res)
}

func (h *Handler) Create(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	var req CreateStoryRequest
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
	return response.Created(c, "Story berhasil diterbitkan", res)
}

func (h *Handler) MarkViewed(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	sid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID story tidak valid", nil)
	}
	if err := h.svc.MarkViewed(c.UserContext(), uid, sid); err != nil {
		return err
	}
	return response.OK[any](c, "Story ditandai dilihat", nil)
}

func (h *Handler) Like(c *fiber.Ctx) error   { return h.toggleLike(c, true) }
func (h *Handler) Unlike(c *fiber.Ctx) error { return h.toggleLike(c, false) }

func (h *Handler) toggleLike(c *fiber.Ctx, liked bool) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	sid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID story tidak valid", nil)
	}
	if err := h.svc.SetLike(c.UserContext(), uid, sid, liked); err != nil {
		return err
	}
	return response.OK[any](c, "Status suka story diperbarui", nil)
}

func (h *Handler) VotePoll(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	sid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID story tidak valid", nil)
	}
	var req VotePollRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	res, err := h.svc.VotePoll(c.UserContext(), uid, sid, req.OptionID)
	if err != nil {
		return err
	}
	return response.OK(c, "Suara polling disimpan", res)
}

func (h *Handler) Reply(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	sid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID story tidak valid", nil)
	}
	var req ReplyStoryRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	if err := h.svc.Reply(c.UserContext(), uid, sid, req.Content); err != nil {
		return err
	}
	return response.Created[any](c, "Balasan story dikirim", nil)
}

func (h *Handler) ListMyHighlights(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	res, err := h.svc.ListHighlights(c.UserContext(), uid, "", true)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar sorotan", res)
}

func (h *Handler) ListUserHighlights(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	res, err := h.svc.ListHighlights(c.UserContext(), uid, c.Params("username"), false)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar sorotan", res)
}

func (h *Handler) GetHighlightStories(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	hlID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID sorotan tidak valid", nil)
	}
	res, err := h.svc.GetHighlightStories(c.UserContext(), uid, hlID)
	if err != nil {
		return err
	}
	return response.OK(c, "Isi sorotan", res)
}

func (h *Handler) CreateHighlight(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	var req CreateHighlightRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	res, err := h.svc.CreateHighlight(c.UserContext(), uid, req)
	if err != nil {
		return err
	}
	return response.Created(c, "Sorotan dibuat", res)
}
