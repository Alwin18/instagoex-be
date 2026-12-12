package live

import (
	"context"
	"errors"
	"testing"
	"time"

	"insta-go/internal/shared/db/sqlc"
	apperr "insta-go/internal/shared/errors"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type stubTx struct{}

func (s *stubTx) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubURLs struct{}

func (s *stubURLs) PublicURL(k string) string { return "https://cdn.insta-go.id/" + k }

type stubRoomWS struct {
	events []string
}

func (w *stubRoomWS) PublishRoom(_ context.Context, _, event string, _ any) {
	w.events = append(w.events, event)
}

type stubLiveQuerier struct {
	sqlc.Querier
	hostID     uuid.UUID
	createErr  error
	stream     sqlc.LiveStream
	ended      bool
	unpinned   bool
	pinnedCall bool
	comment    sqlc.LiveComment
}

func (q *stubLiveQuerier) GetUserByID(context.Context, uuid.UUID) (sqlc.User, error) {
	return sqlc.User{ID: q.hostID, Username: "tari"}, nil
}
func (q *stubLiveQuerier) CreateLiveStream(_ context.Context, arg sqlc.CreateLiveStreamParams) (sqlc.LiveStream, error) {
	if q.createErr != nil {
		return sqlc.LiveStream{}, q.createErr
	}
	return sqlc.LiveStream{ID: uuid.New(), HostID: arg.HostID, Title: arg.Title, PlaybackUrl: arg.PlaybackUrl, Status: sqlc.LiveStreamStatusLive}, nil
}
func (q *stubLiveQuerier) GetLiveStreamByID(context.Context, uuid.UUID) (sqlc.LiveStream, error) {
	return q.stream, nil
}
func (q *stubLiveQuerier) GetLiveCommentByID(context.Context, uuid.UUID) (sqlc.LiveComment, error) {
	return q.comment, nil
}
func (q *stubLiveQuerier) UnpinLiveComments(context.Context, uuid.UUID) error {
	q.unpinned = true
	return nil
}
func (q *stubLiveQuerier) SetLiveCommentPinned(context.Context, sqlc.SetLiveCommentPinnedParams) (sqlc.LiveComment, error) {
	q.pinnedCall = true
	return sqlc.LiveComment{}, nil
}
func (q *stubLiveQuerier) EndLiveStream(context.Context, sqlc.EndLiveStreamParams) (sqlc.LiveStream, error) {
	q.ended = true
	return sqlc.LiveStream{ID: q.stream.ID, Status: sqlc.LiveStreamStatusEnded}, nil
}

func TestStartLiveConflictAndHostPinning(t *testing.T) {
	hostID := uuid.New()
	otherID := uuid.New()
	liveID := uuid.New()
	cid := uuid.New()

	ws := &stubRoomWS{}
	q := &stubLiveQuerier{
		hostID:  hostID,
		stream:  sqlc.LiveStream{ID: liveID, HostID: hostID, Status: sqlc.LiveStreamStatusLive},
		comment: sqlc.LiveComment{ID: cid, LiveID: liveID},
	}
	jwtMgr := jwtutil.NewManager("test-secret-minimum-16-chars", 15*time.Minute, 7*24*time.Hour)
	svc := NewService(q, &stubTx{}, &stubURLs{}, jwtMgr, ws)

	res, err := svc.Start(context.Background(), hostID, "Sesi Pagi")
	if err != nil || res.StreamToken == "" || res.PlaybackURL == "" {
		t.Fatalf("unexpected start live error: %v res=%+v", err, res)
	}

	// Duplicate active live stream maps to 409 conflict.
	q.createErr = &pgconn.PgError{Code: "23505", ConstraintName: "uq_live_streams_active_host"}
	_, err = svc.Start(context.Background(), hostID, "Sesi 2")
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != 409 {
		t.Fatalf("expected 409 conflict on active host, got %v", err)
	}

	// Non-host cannot pin live comments; host can.
	if err := svc.PinComment(context.Background(), otherID, liveID, cid, true); err == nil {
		t.Fatal("expected forbidden for non-host")
	}
	if err := svc.PinComment(context.Background(), hostID, liveID, cid, true); err != nil || !q.unpinned || !q.pinnedCall {
		t.Fatalf("expected host pin success, got err=%v", err)
	}

	// End broadcasts live.ended.
	if err := svc.End(context.Background(), hostID, liveID); err != nil || !q.ended {
		t.Fatalf("unexpected end error: %v", err)
	}
	if len(ws.events) != 1 || ws.events[0] != "live.ended" {
		t.Fatalf("expected live.ended broadcast, got %v", ws.events)
	}
}
