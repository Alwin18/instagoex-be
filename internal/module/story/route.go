package story

import (
	"insta-go/internal/http/middleware"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/fiber/v2"
)

func RegisterRoutes(v1 fiber.Router, h *Handler, jwtMgr *jwtutil.Manager) {
	authMW := middleware.AuthJWT(jwtMgr)

	stories := v1.Group("/stories", authMW)
	stories.Get("/feed", h.Feed)
	stories.Post("/", h.Create)
	stories.Get("/:username", h.GetUserStories)
	stories.Post("/:id/view", h.MarkViewed)
	stories.Post("/:id/like", h.Like)
	stories.Delete("/:id/like", h.Unlike)
	stories.Post("/:id/vote", h.VotePoll)
	stories.Post("/:id/reply", h.Reply)

	// Static /users/me/highlights registered before /:username/highlights.
	v1.Get("/users/me/highlights", authMW, h.ListMyHighlights)
	v1.Get("/users/:username/highlights", authMW, h.ListUserHighlights)

	highlights := v1.Group("/highlights", authMW)
	highlights.Post("/", h.CreateHighlight)
	highlights.Get("/:id", h.GetHighlightStories)
}
