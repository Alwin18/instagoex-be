package explore

import (
	"insta-go/internal/http/middleware"
	apperr "insta-go/internal/shared/errors"
	"insta-go/internal/shared/pagination"
	"insta-go/internal/shared/response"

	"github.com/gofiber/fiber/v2"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Explore(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	limit := pagination.ParseLimit(c.Query("limit"), 24, 60)
	items, meta, err := h.svc.Explore(c.UserContext(), uid, c.Query("category"), c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Explore berhasil diambil", items, meta)
}

func (h *Handler) Search(c *fiber.Ctx) error {
	uid, err := middleware.MustUserID(c)
	if err != nil {
		return apperr.Unauthorized("", "Sesi tidak valid")
	}
	limit := pagination.ParseLimit(c.Query("limit"), 20, 50)
	res, meta, err := h.svc.Search(c.UserContext(), uid, c.Query("q"), c.Query("type"), c.Query("cursor"), limit)
	if err != nil {
		return err
	}
	return response.OKList(c, "Hasil pencarian", res, meta)
}
