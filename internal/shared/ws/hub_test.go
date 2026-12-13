package ws

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func TestHubConcurrentMembershipAndUpgradeMiddleware(t *testing.T) {
	jwtMgr := jwtutil.NewManager("integration_secret_key_12345", 15*time.Minute, 24*time.Hour)
	hub := NewHub(nil, jwtMgr, zap.NewNop())

	userA := uuid.New()
	userB := uuid.New()

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			cl := &client{userID: userA, rooms: make(map[string]struct{})}
			if idx%2 == 1 {
				cl.userID = userB
			}
			hub.joinRoom(cl, "live:room-1")
			hub.PublishUsers(context.Background(), []uuid.UUID{userA, userB}, "message.new", map[string]string{"ok": "1"})
			hub.PublishRoom(context.Background(), "live:room-1", "live.heart", map[string]int{"burst_count": 1})
			hub.leaveRoom(cl, "live:room-1")
		}(i)
	}
	wg.Wait()

	hub.mu.RLock()
	roomSize := len(hub.rooms["live:room-1"])
	hub.mu.RUnlock()
	if roomSize != 0 {
		t.Fatalf("expected room to be empty after all clients left, got %d", roomSize)
	}

	if got := PresenceKey(userA); got != "presence:"+userA.String() {
		t.Fatalf("unexpected PresenceKey: %s", got)
	}

	// Verify UpgradeMiddleware enforces WebSocket upgrade header before JWT parsing.
	app := fiber.New()
	app.Use("/ws", hub.UpgradeMiddleware())
	app.Get("/ws", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	if resp.StatusCode != fiber.StatusUpgradeRequired {
		t.Fatalf("expected 426 Upgrade Required for non-WS request, got %d", resp.StatusCode)
	}
}
