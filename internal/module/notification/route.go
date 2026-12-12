package notification

import (
	"insta-go/internal/http/middleware"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/fiber/v2"
)

func RegisterRoutes(v1 fiber.Router, h *Handler, jwtMgr *jwtutil.Manager) {
	authMW := middleware.AuthJWT(jwtMgr)

	notifs := v1.Group("/notifications", authMW)
	notifs.Get("/", h.List)
	notifs.Post("/mark-read", h.MarkRead)

	reqs := v1.Group("/follow-requests", authMW)
	reqs.Get("/", h.ListFollowRequests)
	reqs.Post("/:id/accept", h.AcceptFollowRequest)
	reqs.Post("/:id/reject", h.RejectFollowRequest)
}
