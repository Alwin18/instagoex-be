package ws

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"insta-go/internal/shared/constants"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const (
	pubSubChannel = "insta-go:ws:events"
	presenceTTL   = 60 * time.Second
	pingInterval  = 30 * time.Second
)

type envelope struct {
	Targets []uuid.UUID `json:"targets,omitempty"`
	Room    string      `json:"room,omitempty"`
	Event   string      `json:"event"`
	Payload any         `json:"payload"`
}

type clientIncoming struct {
	Event   string          `json:"event"`
	Payload json.RawMessage `json:"payload"`
}

type client struct {
	userID uuid.UUID
	conn   *websocket.Conn
	rooms  map[string]struct{}
	mu     sync.Mutex
}

func (c *client) sendJSON(v any) error {
	if c.conn == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return c.conn.WriteJSON(v)
}

// Hub manages WebSocket connections, presence TTL in Redis, and Redis Pub/Sub fanout.
type Hub struct {
	mu     sync.RWMutex
	users  map[uuid.UUID]map[*client]struct{}
	rooms  map[string]map[*client]struct{}
	rdb    *redis.Client
	jwtMgr *jwtutil.Manager
	log    *zap.Logger
}

// NewHub constructs a shared WebSocket Hub.
func NewHub(rdb *redis.Client, jwtMgr *jwtutil.Manager, log *zap.Logger) *Hub {
	return &Hub{
		users:  make(map[uuid.UUID]map[*client]struct{}),
		rooms:  make(map[string]map[*client]struct{}),
		rdb:    rdb,
		jwtMgr: jwtMgr,
		log:    log,
	}
}

// Start subscribes to Redis Pub/Sub events until ctx is canceled.
func (h *Hub) Start(ctx context.Context) {
	if h.rdb == nil {
		return
	}
	sub := h.rdb.Subscribe(ctx, pubSubChannel)
	ch := sub.Channel()

	go func() {
		defer func() { _ = sub.Close() }()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				var env envelope
				if err := json.Unmarshal([]byte(msg.Payload), &env); err != nil {
					continue
				}
				h.deliverLocal(env)
			}
		}
	}()
}

// PublishUsers broadcasts an event to all connections belonging to userIDs.
func (h *Hub) PublishUsers(ctx context.Context, userIDs []uuid.UUID, event string, payload any) {
	env := envelope{Targets: userIDs, Event: event, Payload: payload}
	h.publish(ctx, env)
}

// PublishRoom broadcasts an event to every socket subscribed to room.
func (h *Hub) PublishRoom(ctx context.Context, room, event string, payload any) {
	env := envelope{Room: room, Event: event, Payload: payload}
	h.publish(ctx, env)
}

func (h *Hub) publish(ctx context.Context, env envelope) {
	if h.rdb != nil {
		raw, err := json.Marshal(env)
		if err == nil {
			if err := h.rdb.Publish(ctx, pubSubChannel, string(raw)).Err(); err == nil {
				return
			}
		}
	}
	h.deliverLocal(env)
}

func (h *Hub) deliverLocal(env envelope) {
	msg := map[string]any{"event": env.Event, "payload": env.Payload}

	h.mu.RLock()
	var targets []*client
	for _, uid := range env.Targets {
		for cl := range h.users[uid] {
			targets = append(targets, cl)
		}
	}
	if env.Room != "" {
		for cl := range h.rooms[env.Room] {
			targets = append(targets, cl)
		}
	}
	h.mu.RUnlock()

	for _, cl := range targets {
		if err := cl.sendJSON(msg); err != nil {
			h.log.Debug("ws write failed", zap.Error(err))
		}
	}
}

// UpgradeMiddleware authenticates the WebSocket handshake via ?token= or Authorization header.
func (h *Hub) UpgradeMiddleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if !websocket.IsWebSocketUpgrade(c) {
			return fiber.ErrUpgradeRequired
		}

		token := c.Query("token")
		if token == "" {
			auth := c.Get("Authorization")
			if len(auth) > 7 && auth[:7] == "Bearer " {
				token = auth[7:]
			}
		}
		claims, err := h.jwtMgr.ParseAccessToken(token)
		if err != nil {
			return fiber.ErrUnauthorized
		}
		c.Locals(string(constants.ContextKeyUserID), claims.UserID)
		return c.Next()
	}
}

// HandleConn runs the WebSocket read/heartbeat loop for an authenticated client.
func (h *Hub) HandleConn(c *websocket.Conn) {
	uid, _ := c.Locals(string(constants.ContextKeyUserID)).(uuid.UUID)
	if uid == uuid.Nil {
		_ = c.Close()
		return
	}

	cl := &client{
		userID: uid,
		conn:   c,
		rooms:  make(map[string]struct{}),
	}
	h.register(cl)
	defer h.unregister(cl)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Refresh presence and send periodic ping frames.
	go func() {
		ticker := time.NewTicker(pingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				h.refreshPresence(ctx, uid)
				if err := cl.sendJSON(map[string]any{"event": "ping"}); err != nil {
					_ = c.Close()
					return
				}
			}
		}
	}()

	for {
		var in clientIncoming
		if err := c.ReadJSON(&in); err != nil {
			break
		}
		h.handleClientEvent(ctx, cl, in)
	}
}

func (h *Hub) handleClientEvent(ctx context.Context, cl *client, in clientIncoming) {
	switch in.Event {
	case "room.join":
		var p struct {
			Room string `json:"room"`
		}
		if json.Unmarshal(in.Payload, &p) == nil && p.Room != "" {
			h.joinRoom(cl, p.Room)
		}
	case "room.leave":
		var p struct {
			Room string `json:"room"`
		}
		if json.Unmarshal(in.Payload, &p) == nil && p.Room != "" {
			h.leaveRoom(cl, p.Room)
		}
	case "typing":
		var p struct {
			ConversationID uuid.UUID `json:"conversation_id"`
			IsTyping       bool      `json:"is_typing"`
		}
		if json.Unmarshal(in.Payload, &p) == nil && p.ConversationID != uuid.Nil {
			h.PublishRoom(ctx, "conversation:"+p.ConversationID.String(), "typing", map[string]any{
				"conversation_id": p.ConversationID,
				"user_id":         cl.userID,
				"is_typing":       p.IsTyping,
			})
		}
	case "live.heart":
		var p struct {
			LiveID uuid.UUID `json:"live_id"`
		}
		if json.Unmarshal(in.Payload, &p) == nil && p.LiveID != uuid.Nil {
			h.PublishRoom(ctx, "live:"+p.LiveID.String(), "live.heart", map[string]any{
				"live_id":     p.LiveID,
				"burst_count": 1,
			})
		}
	}
}

func (h *Hub) register(cl *client) {
	h.mu.Lock()
	if h.users[cl.userID] == nil {
		h.users[cl.userID] = make(map[*client]struct{})
	}
	firstConn := len(h.users[cl.userID]) == 0
	h.users[cl.userID][cl] = struct{}{}
	h.mu.Unlock()

	if firstConn {
		h.refreshPresence(context.Background(), cl.userID)
	}
}

func (h *Hub) unregister(cl *client) {
	h.mu.Lock()
	for room := range cl.rooms {
		if set := h.rooms[room]; set != nil {
			delete(set, cl)
			if len(set) == 0 {
				delete(h.rooms, room)
			}
		}
	}
	var lastConn bool
	if set := h.users[cl.userID]; set != nil {
		delete(set, cl)
		if len(set) == 0 {
			delete(h.users, cl.userID)
			lastConn = true
		}
	}
	h.mu.Unlock()

	if lastConn && h.rdb != nil {
		_ = h.rdb.Del(context.Background(), PresenceKey(cl.userID)).Err()
	}
	_ = cl.conn.Close()
}

func (h *Hub) joinRoom(cl *client, room string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[room] == nil {
		h.rooms[room] = make(map[*client]struct{})
	}
	h.rooms[room][cl] = struct{}{}
	cl.rooms[room] = struct{}{}
}

func (h *Hub) leaveRoom(cl *client, room string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if set := h.rooms[room]; set != nil {
		delete(set, cl)
		if len(set) == 0 {
			delete(h.rooms, room)
		}
	}
	delete(cl.rooms, room)
}

func (h *Hub) refreshPresence(ctx context.Context, uid uuid.UUID) {
	if h.rdb != nil {
		_ = h.rdb.Set(ctx, PresenceKey(uid), "1", presenceTTL).Err()
	}
}

// PresenceKey returns the Redis key storing online status TTL for userID.
func PresenceKey(uid uuid.UUID) string {
	return "presence:" + uid.String()
}
