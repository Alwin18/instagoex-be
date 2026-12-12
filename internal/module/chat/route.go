package chat

import (
	"insta-go/internal/http/middleware"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/fiber/v2"
)

func RegisterRoutes(v1 fiber.Router, h *Handler, jwtMgr *jwtutil.Manager) {
	authMW := middleware.AuthJWT(jwtMgr)

	notes := v1.Group("/notes", authMW)
	notes.Get("/", h.ListNotes)
	notes.Put("/me", h.UpsertMyNote)
	notes.Delete("/me", h.DeleteMyNote)

	convs := v1.Group("/conversations", authMW)
	convs.Get("/", h.ListConversations)
	convs.Post("/direct", h.OpenDirect)
	convs.Get("/:id/messages", h.ListMessages)
	convs.Post("/:id/messages", h.SendMessage)
	convs.Post("/:id/read", h.MarkRead)

	msgs := v1.Group("/messages", authMW)
	msgs.Post("/batch-share", h.BatchShare)
	msgs.Post("/:id/reactions", h.ToggleReaction)
}
