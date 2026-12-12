package live

import (
	"insta-go/internal/http/middleware"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/fiber/v2"
)

func RegisterRoutes(v1 fiber.Router, h *Handler, jwtMgr *jwtutil.Manager) {
	g := v1.Group("/live", middleware.AuthJWT(jwtMgr))
	g.Post("/start", h.Start)
	g.Post("/:id/end", h.End)
	g.Get("/:id", h.GetDetail)
	g.Post("/:id/comments", h.AddComment)
	g.Patch("/:id/comments/:comment_id/pin", h.PinComment)
	g.Post("/:id/like", h.Like)
}
