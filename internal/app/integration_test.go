package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"insta-go/config"
	"insta-go/internal/app"
	apphttp "insta-go/internal/http"
	"insta-go/internal/http/middleware"
	"insta-go/internal/module/chat"
	"insta-go/internal/module/notification"
	"insta-go/internal/module/post"
	"insta-go/internal/module/user"
	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"
	jwtutil "insta-go/internal/shared/jwt"
	"insta-go/internal/shared/validator"
	"insta-go/internal/shared/ws"
	"insta-go/internal/worker"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"go.uber.org/zap"
)

type noopStorage struct{}

func (noopStorage) PublicURL(objectKey string) string {
	if objectKey == "" {
		return ""
	}
	return "http://localhost:9000/insta-go/" + objectKey
}

func setupIntegrationDB(t *testing.T) (*pgxpool.Pool, *sqlc.Queries, *db.TxManager) {
	t.Helper()
	_ = godotenv.Load("../../.env")

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping DB integration tests")
	}

	cfg := &config.Config{
		DatabaseURL:      dbURL,
		MaxDBConnections: 16,
		MinDBConnections: 2,
		DBMaxIdleTime:    5 * time.Minute,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		t.Skipf("postgres unavailable (%v); skipping DB integration tests", err)
	}
	t.Cleanup(pool.Close)

	return pool, sqlc.New(pool), db.NewTxManager(pool)
}

func createTestUser(t *testing.T, ctx context.Context, q *sqlc.Queries, pool *pgxpool.Pool, prefix string, isPrivate bool) uuid.UUID {
	t.Helper()
	suffix := uuid.New().String()[:8]
	username := fmt.Sprintf("%s_%s", prefix, suffix)
	email := fmt.Sprintf("%s_%s@itest.local", prefix, suffix)

	u, err := q.CreateUser(ctx, sqlc.CreateUserParams{
		Username:     username,
		Email:        email,
		FullName:     "Test " + suffix,
		PasswordHash: "$argon2id$v=19$m=65536,t=1,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
	})
	if err != nil {
		t.Fatalf("createTestUser failed: %v", err)
	}
	if isPrivate {
		if _, err := pool.Exec(ctx, `UPDATE users SET is_private = TRUE WHERE id = $1`, u.ID); err != nil {
			t.Fatalf("set private failed: %v", err)
		}
	}

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, u.ID)
	})
	return u.ID
}

func createReadyMedia(t *testing.T, ctx context.Context, q *sqlc.Queries, pool *pgxpool.Pool, ownerID uuid.UUID, kind sqlc.MediaKind) uuid.UUID {
	t.Helper()
	id := uuid.New()
	key := fmt.Sprintf("itest/%s/%s.jpg", ownerID, id)
	_, err := q.CreateMediaAsset(ctx, sqlc.CreateMediaAssetParams{
		ID:        id,
		OwnerID:   ownerID,
		Kind:      kind,
		MimeType:  "image/jpeg",
		RawKey:    key,
		Width:     1080,
		Height:    1080,
		SizeBytes: 1024,
	})
	if err != nil {
		t.Fatalf("CreateMediaAsset failed: %v", err)
	}
	if _, err := q.MarkMediaAssetReady(ctx, sqlc.MarkMediaAssetReadyParams{
		ID:           id,
		OwnerID:      ownerID,
		ProcessedKey: &key,
		SizeBytes:    1024,
	}); err != nil {
		t.Fatalf("MarkMediaAssetReady failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM media_assets WHERE id = $1`, id)
	})
	return id
}

func TestIntegrationFollowRequestConcurrencyAndAtomicity(t *testing.T) {
	pool, q, txMgr := setupIntegrationDB(t)
	ctx := context.Background()

	targetID := createTestUser(t, ctx, q, pool, "it_target", true)
	requesterID := createTestUser(t, ctx, q, pool, "it_req", false)

	userSvc := user.NewService(q, txMgr, noopStorage{})
	notifSvc := notification.NewService(q, txMgr, noopStorage{})

	targetRow, err := q.GetUserByID(ctx, targetID)
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}

	followRes, err := userSvc.Follow(ctx, requesterID, targetRow.Username)
	if err != nil || followRes == nil || followRes.Status != "requested" {
		t.Fatalf("expected requested status, got %+v err=%v", followRes, err)
	}

	reqs, _, err := notifSvc.ListFollowRequests(ctx, targetID, "", 10)
	if err != nil || len(reqs) != 1 {
		t.Fatalf("expected 1 pending follow request, got %d err=%v", len(reqs), err)
	}
	reqID := reqs[0].RequestID

	// Race 6 goroutines trying to accept the exact same follow request simultaneously.
	var acceptedCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := notifSvc.AcceptFollowRequest(ctx, targetID, reqID); err == nil {
				acceptedCount.Add(1)
			}
		}()
	}
	wg.Wait()

	if acceptedCount.Load() != 1 {
		t.Fatalf("expected exactly 1 goroutine to succeed accepting follow request, got %d", acceptedCount.Load())
	}

	tAfter, _ := q.GetUserByID(ctx, targetID)
	rAfter, _ := q.GetUserByID(ctx, requesterID)
	if tAfter.FollowersCount != 1 || rAfter.FollowingCount != 1 {
		t.Fatalf("expected followers=1 following=1, got followers=%d following=%d", tAfter.FollowersCount, rAfter.FollowingCount)
	}
}

func TestIntegrationPostCountersAndCursorPagination(t *testing.T) {
	pool, q, txMgr := setupIntegrationDB(t)
	ctx := context.Background()

	authorID := createTestUser(t, ctx, q, pool, "it_author", false)
	mediaID := createReadyMedia(t, ctx, q, pool, authorID, sqlc.MediaKindPostImage)
	postSvc := post.NewService(q, txMgr, noopStorage{})

	// Create 3 posts sequentially for deterministic keyset cursor ordering.
	createdIDs := make([]uuid.UUID, 0, 3)
	for i := 0; i < 3; i++ {
		created, err := postSvc.Create(ctx, authorID, post.CreatePostRequest{
			MediaItems: []post.CreatePostMediaInput{{MediaID: mediaID, AltText: "test"}},
			Caption:    fmt.Sprintf("Post #%d", i),
			Audience:   "all",
			Status:     "published",
		})
		if err != nil {
			t.Fatalf("create post %d: %v", i, err)
		}
		createdIDs = append(createdIDs, created.ID)
		time.Sleep(5 * time.Millisecond)
	}
	t.Cleanup(func() {
		for _, pid := range createdIDs {
			_, _ = pool.Exec(context.Background(), `DELETE FROM posts WHERE id = $1`, pid)
		}
	})

	// Race 8 users liking/unliking + commenting on the newest post concurrently.
	likers := make([]uuid.UUID, 8)
	for i := range likers {
		likers[i] = createTestUser(t, ctx, q, pool, fmt.Sprintf("it_l%d", i), false)
	}

	targetPostID := createdIDs[2]
	var wg sync.WaitGroup
	for i, uid := range likers {
		wg.Add(1)
		go func(idx int, userID uuid.UUID) {
			defer wg.Done()
			if err := postSvc.SetLike(ctx, userID, targetPostID, true); err != nil {
				t.Errorf("SetLike true(%d): %v", idx, err)
			}
			// Idempotent double-like should not double-count.
			if err := postSvc.SetLike(ctx, userID, targetPostID, true); err != nil {
				t.Errorf("SetLike repeat(%d): %v", idx, err)
			}
			if idx%2 == 0 {
				if err := postSvc.SetLike(ctx, userID, targetPostID, false); err != nil {
					t.Errorf("SetLike false(%d): %v", idx, err)
				}
			}
			if _, err := postSvc.AddComment(ctx, userID, targetPostID, post.CreateCommentRequest{
				Content: fmt.Sprintf("Komentar ke-%d", idx),
			}); err != nil {
				t.Errorf("AddComment(%d): %v", idx, err)
			}
		}(i, uid)
	}
	wg.Wait()

	if err := postSvc.SetRepost(ctx, likers[0], targetPostID, true); err != nil {
		t.Fatalf("SetRepost: %v", err)
	}

	detail, err := postSvc.GetDetail(ctx, likers[0], targetPostID)
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if detail.LikesCount != 4 {
		t.Fatalf("expected LikesCount=4 after 8 likes - 4 unlikes, got %d", detail.LikesCount)
	}
	if detail.CommentsCount != 8 {
		t.Fatalf("expected CommentsCount=8, got %d", detail.CommentsCount)
	}
	if !detail.IsReposted {
		t.Fatalf("expected IsReposted=true for reposting user")
	}

	// Verify keyset cursor pagination across 2 pages of size 2 for author's home feed.
	page1, meta1, err := postSvc.HomeFeed(ctx, authorID, "", 2)
	if err != nil {
		t.Fatalf("HomeFeed page1: %v", err)
	}
	if len(page1) != 2 || !meta1.HasMore || meta1.NextCursor == "" {
		t.Fatalf("expected 2 items + HasMore=true on page1, got len=%d hasMore=%v", len(page1), meta1.HasMore)
	}
	page2, meta2, err := postSvc.HomeFeed(ctx, authorID, meta1.NextCursor, 2)
	if err != nil {
		t.Fatalf("HomeFeed page2: %v", err)
	}
	if len(page2) != 1 || meta2.HasMore {
		t.Fatalf("expected 1 remaining item + HasMore=false on page2, got len=%d hasMore=%v", len(page2), meta2.HasMore)
	}
	if page2[0].ID != createdIDs[0] {
		t.Fatalf("expected oldest post %s on page2, got %s", createdIDs[0], page2[0].ID)
	}
}

func TestIntegrationDirectPairKeyIdempotency(t *testing.T) {
	pool, q, txMgr := setupIntegrationDB(t)
	ctx := context.Background()

	userA := createTestUser(t, ctx, q, pool, "it_chata", false)
	userB := createTestUser(t, ctx, q, pool, "it_chatb", false)
	chatSvc := chat.NewService(q, txMgr, noopStorage{}, nil, nil)

	const workers = 10
	convIDs := make([]uuid.UUID, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			from, to := userA, userB
			if idx%2 == 1 {
				from, to = userB, userA
			}
			id, err := chatSvc.OpenDirectConversation(ctx, from, to)
			if err != nil {
				t.Errorf("OpenDirectConversation(%d): %v", idx, err)
				return
			}
			convIDs[idx] = id
		}(i)
	}
	wg.Wait()

	first := convIDs[0]
	if first == uuid.Nil {
		t.Fatal("expected valid conversation UUID")
	}
	for i, id := range convIDs {
		if id != first {
			t.Fatalf("worker %d returned different conversation_id %s vs %s", i, id, first)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM conversations WHERE id = $1`, first)
	})
}

func TestIntegrationExpiryCleanupPreservesHighlights(t *testing.T) {
	pool, q, _ := setupIntegrationDB(t)
	ctx := context.Background()

	userID := createTestUser(t, ctx, q, pool, "it_exp", false)
	mediaID := createReadyMedia(t, ctx, q, pool, userID, sqlc.MediaKindStoryMedia)

	// Insert an expired story (must be archived, NOT deleted) and an expired note (must be deleted).
	storyID := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO stories (id, author_id, media_id, audience, archived, expires_at)
		 VALUES ($1, $2, $3, 'all', FALSE, NOW() - INTERVAL '1 hour')`,
		storyID, userID, mediaID,
	)
	if err != nil {
		t.Fatalf("insert expired story: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM stories WHERE id = $1`, storyID)
	})

	if _, err := pool.Exec(ctx,
		`INSERT INTO notes (user_id, content, expires_at) VALUES ($1, 'expired note', NOW() - INTERVAL '1 hour')`,
		userID,
	); err != nil {
		t.Fatalf("insert expired note: %v", err)
	}

	h := worker.NewExpiryHandler(q, zap.NewNop())
	if err := h.RunOnce(ctx); err != nil {
		t.Fatalf("ExpiryHandler.RunOnce: %v", err)
	}

	var archived bool
	if err := pool.QueryRow(ctx, `SELECT archived FROM stories WHERE id = $1`, storyID).Scan(&archived); err != nil {
		t.Fatalf("query story archived: %v", err)
	}
	if !archived {
		t.Fatalf("expected expired story to be archived=true")
	}

	var noteCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM notes WHERE user_id = $1`, userID).Scan(&noteCount); err != nil {
		t.Fatalf("query note count: %v", err)
	}
	if noteCount != 0 {
		t.Fatalf("expected expired note to be deleted, found %d", noteCount)
	}
}

func TestIntegrationAuthHTTPFlow(t *testing.T) {
	pool, q, txMgr := setupIntegrationDB(t)

	val, err := validator.New()
	if err != nil {
		t.Fatalf("validator.New: %v", err)
	}
	jwtMgr := jwtutil.NewManager("integration_secret_key_12345", 15*time.Minute, 24*time.Hour)
	log := zap.NewNop()

	f := fiber.New(fiber.Config{ErrorHandler: middleware.NewErrorHandler(log)})
	f.Use(middleware.RequestID())

	hub := ws.NewHub(nil, jwtMgr, log)
	apphttp.RegisterRoutes(f, apphttp.Deps{
		Querier:   q,
		TxRunner:  txMgr,
		JWTMgr:    jwtMgr,
		WSHub:     hub,
		Validator: val,
		Logger:    log,
		PingDB: func(c *fiber.Ctx) error {
			return pool.Ping(c.UserContext())
		},
	})

	// Ensure unused import guard for app package symbol clarity.
	_ = (*app.App)(nil)

	suffix := uuid.New().String()[:8]
	username := "it_http_" + suffix
	email := username + "@itest.local"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE username = $1`, username)
	})

	doJSON := func(method, path string, body any, bearer string) (int, map[string]any) {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := f.Test(req, -1)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		defer func() { _ = resp.Body.Close() }()
		var parsed map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&parsed)
		return resp.StatusCode, parsed
	}

	// 1. Health check
	code, health := doJSON(http.MethodGet, "/health", nil, "")
	if code != 200 || health["success"] != true {
		t.Fatalf("health check failed: code=%d body=%v", code, health)
	}

	// 2. Register
	code, regResp := doJSON(http.MethodPost, "/api/v1/auth/register", map[string]string{
		"full_name": "Test HTTP",
		"username":  username,
		"email":     email,
		"password":  "SecretPass123",
	}, "")
	if code != 201 || regResp["success"] != true {
		t.Fatalf("register failed: code=%d body=%v", code, regResp)
	}
	regData := regResp["data"].(map[string]any)
	accessToken := regData["access_token"].(string)
	refreshToken := regData["refresh_token"].(string)

	// 3. Get /users/me
	code, meResp := doJSON(http.MethodGet, "/api/v1/users/me", nil, accessToken)
	if code != 200 {
		t.Fatalf("GET /users/me failed: code=%d body=%v", code, meResp)
	}
	if meResp["data"].(map[string]any)["username"] != username {
		t.Fatalf("expected username %s, got %v", username, meResp)
	}

	// 4. Refresh token rotation
	code, refResp := doJSON(http.MethodPost, "/api/v1/auth/refresh-token", map[string]string{
		"refresh_token": refreshToken,
	}, "")
	if code != 200 || refResp["success"] != true {
		t.Fatalf("refresh failed: code=%d body=%v", code, refResp)
	}
	newAccess := refResp["data"].(map[string]any)["access_token"].(string)

	// 5. PATCH /users/me with new access token
	code, patchResp := doJSON(http.MethodPatch, "/api/v1/users/me", map[string]any{
		"bio": "Halo dari integrasi Go!",
	}, newAccess)
	if code != 200 || patchResp["data"].(map[string]any)["bio"] != "Halo dari integrasi Go!" {
		t.Fatalf("PATCH /users/me failed: code=%d body=%v", code, patchResp)
	}
}
