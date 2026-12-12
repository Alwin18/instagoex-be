package live

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"insta-go/internal/shared/constants"
	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"
	apperr "insta-go/internal/shared/errors"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type URLResolver interface {
	PublicURL(objectKey string) string
}

type Service struct {
	q        sqlc.Querier
	txRunner db.TxRunner
	urls     URLResolver
	jwtMgr   *jwtutil.Manager
	ws       RoomBroadcaster
	now      func() time.Time
}

func NewService(q sqlc.Querier, txRunner db.TxRunner, urls URLResolver, jwtMgr *jwtutil.Manager, ws RoomBroadcaster) *Service {
	return &Service{q: q, txRunner: txRunner, urls: urls, jwtMgr: jwtMgr, ws: ws, now: time.Now}
}

func (s *Service) resolvePtr(key string) *string {
	if key == "" {
		return nil
	}
	u := s.urls.PublicURL(key)
	return &u
}

func (s *Service) Start(ctx context.Context, hostID uuid.UUID, title string) (*StartLiveResponse, error) {
	userRow, err := s.q.GetUserByID(ctx, hostID)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	streamID := uuid.New()
	playbackURL := fmt.Sprintf("/hls/%s/index.m3u8", streamID.String())
	whipURL := fmt.Sprintf("/whip/%s", streamID.String())

	created, err := s.q.CreateLiveStream(ctx, sqlc.CreateLiveStreamParams{
		HostID:      hostID,
		Title:       strings.TrimSpace(title),
		PlaybackUrl: playbackURL,
	})
	if err != nil {
		if c, ok := db.UniqueConstraint(err); ok && c == "uq_live_streams_active_host" {
			return nil, apperr.Conflict("CONFLICT_LIVE_ACTIVE", "Anda sudah memiliki siaran langsung aktif", nil)
		}
		return nil, apperr.Internal(fmt.Errorf("create live stream: %w", err))
	}

	streamToken, err := s.jwtMgr.SignAccessToken(hostID, userRow.Username, s.now().UTC())
	if err != nil {
		return nil, apperr.Internal(err)
	}

	return &StartLiveResponse{
		LiveID:        created.ID,
		WhipIngestURL: whipURL,
		StreamToken:   streamToken,
		PlaybackURL:   created.PlaybackUrl,
	}, nil
}

func (s *Service) End(ctx context.Context, hostID, liveID uuid.UUID) error {
	ended, err := s.q.EndLiveStream(ctx, sqlc.EndLiveStreamParams{ID: liveID, HostID: hostID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Siaran aktif tidak ditemukan atau bukan milik Anda")
		}
		return apperr.Internal(fmt.Errorf("end live stream: %w", err))
	}

	if s.ws != nil {
		s.ws.PublishRoom(ctx, "live:"+liveID.String(), "live.ended", map[string]any{
			"live_id":  liveID,
			"ended_at": ended.EndedAt,
		})
	}
	return nil
}

func (s *Service) GetDetail(ctx context.Context, liveID uuid.UUID) (*LiveDetailResponse, error) {
	detail, err := s.q.GetLiveStreamDetail(ctx, liveID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("Siaran langsung tidak ditemukan")
		}
		return nil, apperr.Internal(fmt.Errorf("get live detail: %w", err))
	}

	commentRows, err := s.q.GetRecentLiveComments(ctx, sqlc.GetRecentLiveCommentsParams{
		LiveID: liveID,
		Limit:  50,
	})
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("get live comments: %w", err))
	}

	var pinned *LiveCommentResponse
	recent := make([]LiveCommentResponse, 0, len(commentRows))
	for _, c := range commentRows {
		item := LiveCommentResponse{
			ID:        c.ID,
			Username:  c.Username,
			AvatarURL: s.resolvePtr(c.AvatarKey),
			Content:   c.Content,
			IsPinned:  c.IsPinned,
			CreatedAt: c.CreatedAt,
		}
		if c.IsPinned && pinned == nil {
			cp := item
			pinned = &cp
		}
		recent = append(recent, item)
	}

	return &LiveDetailResponse{
		ID: detail.ID,
		Host: HostSummary{
			ID:        detail.HostID,
			Username:  detail.HostUsername,
			FullName:  detail.HostFullName,
			AvatarURL: s.resolvePtr(detail.HostAvatarKey),
		},
		Title:          detail.Title,
		PlaybackURL:    detail.PlaybackUrl,
		Status:         string(detail.Status),
		ViewerCount:    detail.ViewerCount,
		PinnedComment:  pinned,
		RecentComments: recent,
		StartedAt:      detail.StartedAt,
	}, nil
}

func (s *Service) AddComment(ctx context.Context, authorID, liveID uuid.UUID, content string) (*LiveCommentResponse, error) {
	ls, err := s.q.GetLiveStreamByID(ctx, liveID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("Siaran langsung tidak ditemukan")
		}
		return nil, apperr.Internal(err)
	}
	if ls.Status != sqlc.LiveStreamStatusLive {
		return nil, apperr.Validation("Siaran langsung sudah berakhir", nil)
	}

	userRow, err := s.q.GetUserByID(ctx, authorID)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	created, err := s.q.CreateLiveComment(ctx, sqlc.CreateLiveCommentParams{
		LiveID:   liveID,
		AuthorID: authorID,
		Content:  strings.TrimSpace(content),
	})
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("create live comment: %w", err))
	}

	res := &LiveCommentResponse{
		ID:        created.ID,
		Username:  userRow.Username,
		Content:   created.Content,
		IsPinned:  created.IsPinned,
		CreatedAt: created.CreatedAt,
	}

	if s.ws != nil {
		s.ws.PublishRoom(ctx, "live:"+liveID.String(), "live.comment", map[string]any{
			"live_id": liveID,
			"comment": res,
		})
	}
	return res, nil
}

func (s *Service) PinComment(ctx context.Context, hostID, liveID, commentID uuid.UUID, pinned bool) error {
	ls, err := s.q.GetLiveStreamByID(ctx, liveID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Siaran langsung tidak ditemukan")
		}
		return apperr.Internal(err)
	}
	if ls.HostID != hostID {
		return apperr.Forbidden(constants.ErrCodeForbidden, "Hanya host yang dapat menyematkan komentar live")
	}

	lc, err := s.q.GetLiveCommentByID(ctx, commentID)
	if err != nil || lc.LiveID != liveID {
		return apperr.NotFound("Komentar live tidak ditemukan")
	}

	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		if pinned {
			if err := q.UnpinLiveComments(txCtx, liveID); err != nil {
				return apperr.Internal(err)
			}
		}
		_, err := q.SetLiveCommentPinned(txCtx, sqlc.SetLiveCommentPinnedParams{
			ID:       commentID,
			IsPinned: pinned,
		})
		return err
	})
}

func (s *Service) SendHeart(ctx context.Context, liveID uuid.UUID) error {
	ls, err := s.q.GetLiveStreamByID(ctx, liveID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Siaran langsung tidak ditemukan")
		}
		return apperr.Internal(err)
	}
	if ls.Status != sqlc.LiveStreamStatusLive {
		return apperr.Validation("Siaran langsung sudah berakhir", nil)
	}
	if s.ws != nil {
		s.ws.PublishRoom(ctx, "live:"+liveID.String(), "live.heart", map[string]any{
			"live_id":     liveID,
			"burst_count": 1,
		})
	}
	return nil
}
