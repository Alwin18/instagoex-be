package reel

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
	"insta-go/internal/shared/pagination"
	"insta-go/internal/shared/response"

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
}

func NewService(q sqlc.Querier, txRunner db.TxRunner, urls URLResolver) *Service {
	return &Service{q: q, txRunner: txRunner, urls: urls}
}

func (s *Service) resolvePtr(key string) *string {
	if key == "" {
		return nil
	}
	u := s.urls.PublicURL(key)
	return &u
}

func (s *Service) Feed(ctx context.Context, viewerID uuid.UUID, mode, cursor string, limit int) ([]ReelResponse, *response.CursorMeta, error) {
	if mode == "" {
		mode = "all"
	}
	if mode != "all" && mode != "friends" {
		return nil, nil, apperr.Validation("Parameter mode tidak valid (all|friends)", nil)
	}

	cursorTime, cursorID, err := pagination.Decode(cursor)
	if err != nil {
		return nil, nil, err
	}

	fetchLimit := int32(limit + 1)
	items := make([]ReelResponse, 0, limit)
	var hasMore bool
	var nextCursor string

	if mode == "friends" {
		rows, err := s.q.GetReelsFeedFriends(ctx, sqlc.GetReelsFeedFriendsParams{
			Limit:      fetchLimit,
			ViewerID:   viewerID,
			CursorTime: db.ToPGTimestamptz(cursorTime),
			CursorID:   db.ToPGUUID(cursorID),
		})
		if err != nil {
			return nil, nil, apperr.Internal(fmt.Errorf("get friends reels: %w", err))
		}
		hasMore = len(rows) > limit
		if hasMore {
			rows = rows[:limit]
		}
		for _, r := range rows {
			items = append(items, s.mapFeedItem(
				r.ID, r.AuthorID, r.Username, r.FullName, r.AvatarKey,
				r.VideoKey, r.PosterKey, r.Caption, r.Category, r.AudioTitle,
				r.LikesCount, r.CommentsCount, r.SharesCount, r.RepostsCount,
				r.IsLiked, r.IsSaved, r.IsReposted, r.IsFollowingAuthor, r.CreatedAt,
			))
			nextCursor = pagination.Encode(r.CreatedAt, r.ID)
		}
	} else {
		rows, err := s.q.GetReelsFeedAll(ctx, sqlc.GetReelsFeedAllParams{
			Limit:      fetchLimit,
			ViewerID:   viewerID,
			CursorTime: db.ToPGTimestamptz(cursorTime),
			CursorID:   db.ToPGUUID(cursorID),
		})
		if err != nil {
			return nil, nil, apperr.Internal(fmt.Errorf("get all reels: %w", err))
		}
		hasMore = len(rows) > limit
		if hasMore {
			rows = rows[:limit]
		}
		for _, r := range rows {
			items = append(items, s.mapFeedItem(
				r.ID, r.AuthorID, r.Username, r.FullName, r.AvatarKey,
				r.VideoKey, r.PosterKey, r.Caption, r.Category, r.AudioTitle,
				r.LikesCount, r.CommentsCount, r.SharesCount, r.RepostsCount,
				r.IsLiked, r.IsSaved, r.IsReposted, r.IsFollowingAuthor, r.CreatedAt,
			))
			nextCursor = pagination.Encode(r.CreatedAt, r.ID)
		}
	}

	meta := &response.CursorMeta{HasMore: hasMore, Limit: limit}
	if hasMore {
		meta.NextCursor = nextCursor
	}
	return items, meta, nil
}

func (s *Service) Create(ctx context.Context, authorID uuid.UUID, req CreateReelRequest) (*ReelResponse, error) {
	readyIDs, err := s.q.GetReadyOwnedMediaIDs(ctx, sqlc.GetReadyOwnedMediaIDsParams{
		OwnerID: authorID,
		Column2: []uuid.UUID{req.MediaID},
	})
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("verify reel media: %w", err))
	}
	if len(readyIDs) == 0 {
		return nil, apperr.Validation("Media video belum siap atau bukan milik Anda", map[string][]string{
			"media_id": {"Media tidak valid"},
		})
	}

	var catPtr *sqlc.ExploreCategory
	if req.Category != nil && *req.Category != "" {
		c := sqlc.ExploreCategory(*req.Category)
		catPtr = &c
	}

	created, err := s.q.CreateReel(ctx, sqlc.CreateReelParams{
		AuthorID:   authorID,
		MediaID:    req.MediaID,
		Caption:    strings.TrimSpace(req.Caption),
		Category:   catPtr,
		AudioTitle: strings.TrimSpace(req.AudioTitle),
	})
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("create reel: %w", err))
	}

	detail, err := s.q.GetReelDetail(ctx, sqlc.GetReelDetailParams{ViewerID: authorID, ReelID: created.ID})
	if err != nil {
		return nil, apperr.Internal(err)
	}
	res := s.mapFeedItem(
		detail.ID, detail.AuthorID, detail.Username, detail.FullName, detail.AvatarKey,
		detail.VideoKey, detail.PosterKey, detail.Caption, detail.Category, detail.AudioTitle,
		detail.LikesCount, detail.CommentsCount, detail.SharesCount, detail.RepostsCount,
		detail.IsLiked, detail.IsSaved, detail.IsReposted, detail.IsFollowingAuthor, detail.CreatedAt,
	)
	return &res, nil
}

func (s *Service) Delete(ctx context.Context, userID, reelID uuid.UUID) error {
	affected, err := s.q.SoftDeleteReel(ctx, sqlc.SoftDeleteReelParams{ID: reelID, AuthorID: userID})
	if err != nil {
		return apperr.Internal(fmt.Errorf("delete reel: %w", err))
	}
	if affected == 0 {
		return apperr.NotFound("Reels tidak ditemukan atau bukan milik Anda")
	}
	return nil
}

func (s *Service) SetLike(ctx context.Context, userID, reelID uuid.UUID, like bool) error {
	detail, err := s.ensureAccessibleReel(ctx, userID, reelID)
	if err != nil {
		return err
	}
	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		var delta int32
		if like {
			n, err := q.InsertReelLike(txCtx, sqlc.InsertReelLikeParams{ReelID: reelID, UserID: userID})
			if err != nil {
				return apperr.Internal(err)
			}
			if n > 0 {
				delta = 1
			}
			if detail.AuthorID != userID {
				_ = q.UpsertToggleNotification(txCtx, sqlc.UpsertToggleNotificationParams{
					RecipientID: detail.AuthorID,
					ActorID:     userID,
					NotifType:   sqlc.NotificationTypeLike,
					ReelID:      db.ToPGUUIDVal(reelID),
				})
			}
		} else {
			n, err := q.DeleteReelLike(txCtx, sqlc.DeleteReelLikeParams{ReelID: reelID, UserID: userID})
			if err != nil {
				return apperr.Internal(err)
			}
			if n > 0 {
				delta = -1
			}
			if detail.AuthorID != userID {
				_ = q.DeleteToggleNotification(txCtx, sqlc.DeleteToggleNotificationParams{
					RecipientID: detail.AuthorID,
					ActorID:     userID,
					NotifType:   sqlc.NotificationTypeLike,
					ReelID:      db.ToPGUUIDVal(reelID),
				})
			}
		}
		if delta != 0 {
			return q.AdjustReelCounts(txCtx, sqlc.AdjustReelCountsParams{ID: reelID, LikesDelta: delta})
		}
		return nil
	})
}

func (s *Service) SetSave(ctx context.Context, userID, reelID uuid.UUID, save bool) error {
	if _, err := s.ensureAccessibleReel(ctx, userID, reelID); err != nil {
		return err
	}
	if save {
		_, err := s.q.InsertReelSave(ctx, sqlc.InsertReelSaveParams{ReelID: reelID, UserID: userID})
		return err
	}
	_, err := s.q.DeleteReelSave(ctx, sqlc.DeleteReelSaveParams{ReelID: reelID, UserID: userID})
	return err
}

func (s *Service) SetRepost(ctx context.Context, userID, reelID uuid.UUID, repost bool) error {
	detail, err := s.ensureAccessibleReel(ctx, userID, reelID)
	if err != nil {
		return err
	}
	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		var delta int32
		if repost {
			n, err := q.InsertReelRepost(txCtx, sqlc.InsertReelRepostParams{ReelID: reelID, UserID: userID})
			if err != nil {
				return apperr.Internal(err)
			}
			if n > 0 {
				delta = 1
			}
			if detail.AuthorID != userID {
				_ = q.UpsertToggleNotification(txCtx, sqlc.UpsertToggleNotificationParams{
					RecipientID: detail.AuthorID,
					ActorID:     userID,
					NotifType:   sqlc.NotificationTypeRepost,
					ReelID:      db.ToPGUUIDVal(reelID),
				})
			}
		} else {
			n, err := q.DeleteReelRepost(txCtx, sqlc.DeleteReelRepostParams{ReelID: reelID, UserID: userID})
			if err != nil {
				return apperr.Internal(err)
			}
			if n > 0 {
				delta = -1
			}
			if detail.AuthorID != userID {
				_ = q.DeleteToggleNotification(txCtx, sqlc.DeleteToggleNotificationParams{
					RecipientID: detail.AuthorID,
					ActorID:     userID,
					NotifType:   sqlc.NotificationTypeRepost,
					ReelID:      db.ToPGUUIDVal(reelID),
				})
			}
		}
		if delta != 0 {
			return q.AdjustReelCounts(txCtx, sqlc.AdjustReelCountsParams{ID: reelID, RepostsDelta: delta})
		}
		return nil
	})
}

func (s *Service) ListComments(ctx context.Context, viewerID, reelID uuid.UUID, sortMode, cursor string, limit int) ([]CommentResponse, *response.CursorMeta, error) {
	detail, err := s.ensureAccessibleReel(ctx, viewerID, reelID)
	if err != nil {
		return nil, nil, err
	}
	if sortMode == "" {
		sortMode = "top"
	}
	pinnedFlag, likesCursor, cursorTime, cursorID, err := pagination.DecodeComment(cursor)
	if err != nil {
		return nil, nil, err
	}

	fetchLimit := int32(limit + 1)
	type rowItem struct {
		ID         uuid.UUID
		AuthorID   uuid.UUID
		Content    string
		GifURL     *string
		IsPinned   bool
		LikesCount int32
		CreatedAt  time.Time
		Username   string
		AvatarKey  string
		IsLiked    bool
	}
	var baseRows []rowItem

	switch sortMode {
	case "newest":
		rows, err := s.q.GetReelCommentsNewest(ctx, sqlc.GetReelCommentsNewestParams{
			Limit:        fetchLimit,
			ViewerID:     viewerID,
			ReelID:       reelID,
			CursorPinned: pinnedFlag,
			CursorTime:   db.ToPGTimestamptz(cursorTime),
			CursorID:     db.ToPGUUID(cursorID),
		})
		if err != nil {
			return nil, nil, apperr.Internal(err)
		}
		for _, r := range rows {
			baseRows = append(baseRows, rowItem{r.ID, r.AuthorID, r.Content, r.GifUrl, r.IsPinned, r.LikesCount, r.CreatedAt, r.Username, r.AvatarKey, r.IsLiked})
		}
	case "top":
		rows, err := s.q.GetReelCommentsTop(ctx, sqlc.GetReelCommentsTopParams{
			Limit:        fetchLimit,
			ViewerID:     viewerID,
			ReelID:       reelID,
			CursorPinned: pinnedFlag,
			CursorLikes:  likesCursor,
			CursorTime:   db.ToPGTimestamptz(cursorTime),
			CursorID:     db.ToPGUUID(cursorID),
		})
		if err != nil {
			return nil, nil, apperr.Internal(err)
		}
		for _, r := range rows {
			baseRows = append(baseRows, rowItem{r.ID, r.AuthorID, r.Content, r.GifUrl, r.IsPinned, r.LikesCount, r.CreatedAt, r.Username, r.AvatarKey, r.IsLiked})
		}
	default:
		return nil, nil, apperr.Validation("Parameter sort tidak valid (top|newest)", nil)
	}

	hasMore := len(baseRows) > limit
	if hasMore {
		baseRows = baseRows[:limit]
	}

	parentIDs := make([]uuid.UUID, 0, len(baseRows))
	for _, c := range baseRows {
		parentIDs = append(parentIDs, c.ID)
	}
	replyMap := make(map[uuid.UUID][]CommentReplyResponse)
	if len(parentIDs) > 0 {
		replies, err := s.q.GetCommentRepliesBatch(ctx, sqlc.GetCommentRepliesBatchParams{UserID: viewerID, Column2: parentIDs})
		if err != nil {
			return nil, nil, apperr.Internal(err)
		}
		for _, rep := range replies {
			pid := db.FromPGUUID(rep.ParentID)
			if pid == nil {
				continue
			}
			replyMap[*pid] = append(replyMap[*pid], CommentReplyResponse{
				ID: rep.ID, Username: rep.Username, AvatarURL: s.resolvePtr(rep.AvatarKey),
				IsCreator: rep.AuthorID == detail.AuthorID, Content: rep.Content, GifURL: rep.GifUrl,
				LikesCount: rep.LikesCount, IsLiked: rep.IsLiked, CreatedAt: rep.CreatedAt,
			})
		}
	}

	out := make([]CommentResponse, 0, len(baseRows))
	var nextCursor string
	for _, c := range baseRows {
		reps := replyMap[c.ID]
		if reps == nil {
			reps = []CommentReplyResponse{}
		}
		out = append(out, CommentResponse{
			ID: c.ID, Username: c.Username, AvatarURL: s.resolvePtr(c.AvatarKey),
			IsCreator: c.AuthorID == detail.AuthorID, IsPinned: c.IsPinned,
			Content: c.Content, GifURL: c.GifURL, LikesCount: c.LikesCount,
			IsLiked: c.IsLiked, Replies: reps, CreatedAt: c.CreatedAt,
		})
		nextCursor = pagination.EncodeComment(c.IsPinned, c.LikesCount, c.CreatedAt, c.ID)
	}

	meta := &response.CursorMeta{HasMore: hasMore, Limit: limit}
	if hasMore {
		meta.NextCursor = nextCursor
	}
	return out, meta, nil
}

func (s *Service) AddComment(ctx context.Context, authorID, reelID uuid.UUID, req CreateCommentRequest) (*CommentResponse, error) {
	content := strings.TrimSpace(req.Content)
	if content == "" && (req.GifURL == nil || strings.TrimSpace(*req.GifURL) == "") {
		return nil, apperr.Validation("Komentar atau GIF wajib diisi", nil)
	}

	detail, err := s.ensureAccessibleReel(ctx, authorID, reelID)
	if err != nil {
		return nil, err
	}

	if req.ParentID != nil {
		parent, err := s.q.GetCommentByID(ctx, *req.ParentID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.NotFound("Komentar induk tidak ditemukan")
			}
			return nil, apperr.Internal(err)
		}
		pReelID := db.FromPGUUID(parent.ReelID)
		if pReelID == nil || *pReelID != reelID || parent.ParentID.Valid {
			return nil, apperr.Validation("Balasan hanya boleh ditujukan ke komentar utama di reel yang sama", nil)
		}
	}

	userRow, err := s.q.GetUserByID(ctx, authorID)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	var created sqlc.CreateCommentRow
	err = s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		var err error
		created, err = q.CreateComment(txCtx, sqlc.CreateCommentParams{
			ReelID:   db.ToPGUUIDVal(reelID),
			AuthorID: authorID,
			ParentID: db.ToPGUUID(req.ParentID),
			Content:  content,
			GifUrl:   req.GifURL,
		})
		if err != nil {
			return apperr.Internal(fmt.Errorf("create reel comment: %w", err))
		}
		if err := q.AdjustReelCounts(txCtx, sqlc.AdjustReelCountsParams{ID: reelID, CommentsDelta: 1}); err != nil {
			return apperr.Internal(err)
		}
		if detail.AuthorID != authorID {
			_ = q.CreateEventNotification(txCtx, sqlc.CreateEventNotificationParams{
				RecipientID: detail.AuthorID,
				ActorID:     authorID,
				NotifType:   sqlc.NotificationTypeComment,
				ReelID:      db.ToPGUUIDVal(reelID),
				CommentID:   db.ToPGUUIDVal(created.ID),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &CommentResponse{
		ID:         created.ID,
		Username:   userRow.Username,
		IsCreator:  authorID == detail.AuthorID,
		IsPinned:   created.IsPinned,
		Content:    created.Content,
		GifURL:     created.GifUrl,
		LikesCount: created.LikesCount,
		Replies:    []CommentReplyResponse{},
		CreatedAt:  created.CreatedAt,
	}, nil
}

func (s *Service) ensureAccessibleReel(ctx context.Context, viewerID, reelID uuid.UUID) (sqlc.GetReelDetailRow, error) {
	detail, err := s.q.GetReelDetail(ctx, sqlc.GetReelDetailParams{ViewerID: viewerID, ReelID: reelID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.GetReelDetailRow{}, apperr.NotFound("Reels tidak ditemukan")
		}
		return sqlc.GetReelDetailRow{}, apperr.Internal(err)
	}
	if detail.IsBlocked {
		return sqlc.GetReelDetailRow{}, apperr.Forbidden(constants.ErrCodeUserBlocked, "Konten tidak dapat diakses")
	}
	if detail.AuthorID != viewerID && detail.IsPrivate && !detail.IsFollowingAuthor {
		return sqlc.GetReelDetailRow{}, apperr.Forbidden(constants.ErrCodeAccountPrivate, "Akun ini bersifat privat")
	}
	return detail, nil
}

func (s *Service) mapFeedItem(
	id, authorID uuid.UUID, username, fullName, avatarKey, videoKey, posterKey, caption string,
	category *sqlc.ExploreCategory, audioTitle string,
	likes, comments, shares, reposts int32,
	isLiked, isSaved, isReposted, isFollowing bool, createdAt time.Time,
) ReelResponse {
	var catPtr *string
	if category != nil {
		v := string(*category)
		catPtr = &v
	}
	return ReelResponse{
		ID: id,
		Author: AuthorSummary{
			ID:        authorID,
			Username:  username,
			FullName:  fullName,
			AvatarURL: s.resolvePtr(avatarKey),
		},
		VideoURL:          s.urls.PublicURL(videoKey),
		PosterURL:         s.resolvePtr(posterKey),
		Caption:           caption,
		Category:          catPtr,
		AudioTitle:        audioTitle,
		LikesCount:        likes,
		CommentsCount:     comments,
		SharesCount:       shares,
		RepostsCount:      reposts,
		IsLiked:           isLiked,
		IsSaved:           isSaved,
		IsReposted:        isReposted,
		IsFollowingAuthor: isFollowing,
		CreatedAt:         createdAt,
	}
}
