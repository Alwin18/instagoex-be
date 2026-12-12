package user

import (
	"insta-go/internal/http/middleware"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/fiber/v2"
)

// RegisterRoutes mounts /users/me* routes before parameterized /users/:username* routes.
func RegisterRoutes(v1 fiber.Router, h *Handler, jwtMgr *jwtutil.Manager) {
	g := v1.Group("/users", middleware.AuthJWT(jwtMgr))

	// Static /users/me routes MUST be registered before /:username.
	g.Get("/me", h.GetMe)
	g.Patch("/me", h.UpdateMe)
	g.Patch("/me/privacy", h.UpdatePrivacy)
	g.Get("/me/close-friends", h.ListCloseFriends)
	g.Put("/me/close-friends", h.ReplaceCloseFriends)
	g.Get("/me/blocked", h.ListBlocked)
	g.Get("/me/posts", h.ListMyPosts)
	g.Get("/me/saved", h.ListSaved)

	g.Get("/:username", h.GetOther)
	g.Get("/:username/posts", h.ListOtherPosts)
	g.Post("/:username/follow", h.Follow)
	g.Delete("/:username/follow", h.Unfollow)
	g.Post("/:username/block", h.Block)
	g.Delete("/:username/block", h.Unblock)
}
