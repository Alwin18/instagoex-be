package post

import (
	"insta-go/internal/http/middleware"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/fiber/v2"
)

func RegisterRoutes(v1 fiber.Router, h *Handler, jwtMgr *jwtutil.Manager) {
	authMW := middleware.AuthJWT(jwtMgr)

	v1.Get("/feed/posts", authMW, h.HomeFeed)

	posts := v1.Group("/posts", authMW)
	posts.Post("/", h.Create)
	posts.Get("/:id", h.GetDetail)
	posts.Delete("/:id", h.Delete)
	posts.Post("/:id/like", h.Like)
	posts.Delete("/:id/like", h.Unlike)
	posts.Post("/:id/save", h.Save)
	posts.Delete("/:id/save", h.Unsave)
	posts.Post("/:id/repost", h.Repost)
	posts.Delete("/:id/repost", h.Unrepost)
	posts.Post("/:id/share", h.Share)
	posts.Get("/:id/comments", h.ListComments)
	posts.Post("/:id/comments", h.AddComment)

	comments := v1.Group("/comments", authMW)
	comments.Post("/:id/like", h.LikeComment)
	comments.Delete("/:id/like", h.UnlikeComment)
	comments.Patch("/:id/pin", h.PinComment)
	comments.Delete("/:id", h.DeleteComment)
}
