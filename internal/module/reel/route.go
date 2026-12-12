package reel

import (
	"insta-go/internal/http/middleware"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/fiber/v2"
)

func RegisterRoutes(v1 fiber.Router, h *Handler, jwtMgr *jwtutil.Manager) {
	g := v1.Group("/reels", middleware.AuthJWT(jwtMgr))
	g.Get("/feed", h.Feed)
	g.Post("/", h.Create)
	g.Delete("/:id", h.Delete)
	g.Post("/:id/like", h.Like)
	g.Delete("/:id/like", h.Unlike)
	g.Post("/:id/save", h.Save)
	g.Delete("/:id/save", h.Unsave)
	g.Post("/:id/repost", h.Repost)
	g.Delete("/:id/repost", h.Unrepost)
	g.Get("/:id/comments", h.ListComments)
	g.Post("/:id/comments", h.AddComment)
}
