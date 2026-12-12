package user

import (
	"insta-go/internal/http/middleware"
	apperr "insta-go/internal/shared/errors"
	"insta-go/internal/shared/pagination"
	"insta-go/internal/shared/response"
	"insta-go/internal/shared/validator"

	"github.com/gofiber/fiber/v2"
)

// Handler exposes /users/me and /users/:username HTTP endpoints.
type Handler struct {
	svc *Service
	val *validator.Validator
}

// NewHandler constructs a user Handler.
func NewHandler(svc *Service, val *validator.Validator) *Handler {
	return &Handler{svc: svc, val: val}
}

// GetMe handles GET /api/v1/users/me.
func (h *Handler) GetMe(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	res, err := h.svc.GetMe(c.UserContext(), uid)
	if err != nil {
		return err
	}
	return response.OK(c, "Profil berhasil diambil", res)
}

// GetOther handles GET /api/v1/users/:username.
func (h *Handler) GetOther(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	res, err := h.svc.GetOtherProfile(c.UserContext(), uid, c.Params("username"))
	if err != nil {
		return err
	}
	return response.OK(c, "Profil berhasil diambil", res)
}

// UpdateMe handles PATCH /api/v1/users/me.
func (h *Handler) UpdateMe(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	var req UpdateProfileRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	res, err := h.svc.UpdateMe(c.UserContext(), uid, req)
	if err != nil {
		return err
	}
	return response.OK(c, "Profil berhasil diperbarui", res)
}

// UpdatePrivacy handles PATCH /api/v1/users/me/privacy.
func (h *Handler) UpdatePrivacy(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	var req UpdatePrivacyRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	if err := h.svc.UpdatePrivacy(c.UserContext(), uid, *req.IsPrivate); err != nil {
		return err
	}
	return response.OK[any](c, "Pengaturan privasi diperbarui", nil)
}

// ListCloseFriends handles GET /api/v1/users/me/close-friends.
func (h *Handler) ListCloseFriends(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	res, err := h.svc.ListCloseFriends(c.UserContext(), uid)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar teman dekat", res)
}

// ReplaceCloseFriends handles PUT /api/v1/users/me/close-friends.
func (h *Handler) ReplaceCloseFriends(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	var req UpdateCloseFriendsRequest
	if err := c.BodyParser(&req); err != nil {
		return apperr.Validation("Format JSON tidak valid", nil)
	}
	if err := h.val.Struct(&req); err != nil {
		return err
	}
	if err := h.svc.ReplaceCloseFriends(c.UserContext(), uid, req.FriendIDs); err != nil {
		return err
	}
	return response.OK[any](c, "Daftar teman dekat diperbarui", nil)
}

// ListBlocked handles GET /api/v1/users/me/blocked.
func (h *Handler) ListBlocked(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	res, err := h.svc.ListBlocked(c.UserContext(), uid)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar akun terblokir", res)
}

// ListMyPosts handles GET /api/v1/users/me/posts.
func (h *Handler) ListMyPosts(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	limit := pagination.ParseLimit(c.Query("limit"), 18, 50)
	items, meta, err := h.svc.ListProfilePosts(c.UserContext(), uid, "", true, c.Query("tab"), c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Konten profil berhasil diambil", items, meta)
}

// ListOtherPosts handles GET /api/v1/users/:username/posts.
func (h *Handler) ListOtherPosts(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	limit := pagination.ParseLimit(c.Query("limit"), 18, 50)
	items, meta, err := h.svc.ListProfilePosts(c.UserContext(), uid, c.Params("username"), false, c.Query("tab"), c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Konten profil berhasil diambil", items, meta)
}

// ListSaved handles GET /api/v1/users/me/saved.
func (h *Handler) ListSaved(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	limit := pagination.ParseLimit(c.Query("limit"), 18, 50)
	items, meta, err := h.svc.ListSaved(c.UserContext(), uid, c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Koleksi tersimpan", items, meta)
}

// Follow handles POST /api/v1/users/:username/follow.
func (h *Handler) Follow(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	res, err := h.svc.Follow(c.UserContext(), uid, c.Params("username"))
	if err != nil {
		return err
	}
	return response.OK(c, "Berhasil memproses ikuti", res)
}

// Unfollow handles DELETE /api/v1/users/:username/follow.
func (h *Handler) Unfollow(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	res, err := h.svc.Unfollow(c.UserContext(), uid, c.Params("username"))
	if err != nil {
		return err
	}
	return response.OK(c, "Berhenti mengikuti", res)
}

// Block handles POST /api/v1/users/:username/block.
func (h *Handler) Block(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	if err := h.svc.Block(c.UserContext(), uid, c.Params("username")); err != nil {
		return err
	}
	return response.OK[any](c, "Pengguna diblokir", nil)
}

// Unblock handles DELETE /api/v1/users/:username/block.
func (h *Handler) Unblock(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	if err := h.svc.Unblock(c.UserContext(), uid, c.Params("username")); err != nil {
		return err
	}
	return response.OK[any](c, "Blokir pengguna dibuka", nil)
}
