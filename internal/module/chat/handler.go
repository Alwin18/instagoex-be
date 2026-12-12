package chat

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

func (h *Handler) ListNotes(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	res, err := h.svc.ListNotes(c.UserContext(), uid)
	if err != nil {
		return err
	}
	return response.OK(c, "Catatan aktif", res)
}

func (h *Handler) UpsertMyNote(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	var req UpsertNoteRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	res, err := h.svc.UpsertMyNote(c.UserContext(), uid, req)
	if err != nil {
		return err
	}
	return response.OK(c, "Catatan diperbarui", res)
}

func (h *Handler) DeleteMyNote(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	if err := h.svc.DeleteMyNote(c.UserContext(), uid); err != nil {
		return err
	}
	return response.OK[any](c, "Catatan dihapus", nil)
}

func (h *Handler) ListConversations(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	limit := pagination.ParseLimit(c.Query("limit"), 20, 50)
	items, meta, err := h.svc.ListConversations(c.UserContext(), uid, c.Query("tab"), c.Query("q"), c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Daftar percakapan", items, meta)
}

func (h *Handler) OpenDirect(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	var req OpenDirectRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	convID, err := h.svc.OpenDirectConversation(c.UserContext(), uid, req.RecipientID)
	if err != nil {
		return err
	}
	return response.OK(c, "Ruang chat siap", fiber.Map{"conversation_id": convID})
}

func (h *Handler) ListMessages(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	convID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID percakapan tidak valid", nil)
	}
	limit := pagination.ParseLimit(c.Query("limit"), 30, 50)
	items, meta, err := h.svc.ListMessages(c.UserContext(), uid, convID, c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Histori pesan", items, meta)
}

func (h *Handler) SendMessage(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	convID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID percakapan tidak valid", nil)
	}
	var req SendMessageRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	res, err := h.svc.SendMessage(c.UserContext(), uid, convID, req)
	if err != nil {
		return err
	}
	return response.Created(c, "Pesan terkirim", res)
}

func (h *Handler) MarkRead(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	convID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID percakapan tidak valid", nil)
	}
	if err := h.svc.MarkRead(c.UserContext(), uid, convID); err != nil {
		return err
	}
	return response.OK[any](c, "Pesan ditandai dibaca", nil)
}

func (h *Handler) ToggleReaction(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	msgID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperr.Validation("ID pesan tidak valid", nil)
	}
	var req ReactionRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	action, err := h.svc.ToggleReaction(c.UserContext(), uid, msgID, req.Emoji)
	if err != nil {
		return err
	}
	return response.OK(c, "Reaksi diperbarui", fiber.Map{"action": action})
}

func (h *Handler) BatchShare(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	var req BatchShareRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	sent, err := h.svc.BatchShare(c.UserContext(), uid, req)
	if err != nil {
		return err
	}
	return response.Created(c, "Konten dibagikan", fiber.Map{"sent_count": sent})
}
