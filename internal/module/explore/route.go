package explore

import (
	"insta-go/internal/http/middleware"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/fiber/v2"
)

func RegisterRoutes(v1 fiber.Router, h *Handler, jwtMgr *jwtutil.Manager) {
	authMW := middleware.AuthJWT(jwtMgr)
	v1.Get("/explore", authMW, h.Explore)
	v1.Get("/search", authMW, h.Search)
}
