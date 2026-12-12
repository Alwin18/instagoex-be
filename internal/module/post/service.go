package post

import (
	"context"
	"errors"
	"fmt"
	"strconv"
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
	"github.com/jackc/pgx/v5/pgtype"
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

func (s *Service) HomeFeed(ctx context.Context, viewerID uuid.UUID, cursor string, limit int) ([]PostResponse, *response.CursorMeta, error) {
	cursorTime, cursorID, err := pagination.Decode(cursor)
	if err != nil {
		return nil, nil, err
	}

	rows, err := s.q.GetHomeFeedPosts(ctx, sqlc.GetHomeFeedPostsParams{
		UserID:     viewerID,
		Limit:      int32(limit + 1),
		CursorTime: db.ToPGTimestamptz(cursorTime),
		CursorID:   db.ToPGUUID(cursorID),
	})
	if err != nil {
		return nil, nil, apperr.Internal(fmt.Errorf("get home feed: %w", err))
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	postIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		postIDs = append(postIDs, r.ID)
	}

	mediaMap, topCommentMap, err := s.loadPostExtras(ctx, postIDs)
	if err != nil {
		return nil, nil, err
	}

	items := make([]PostResponse, 0, len(rows))
	var nextCursor string
	for _, r := range rows {
		var catPtr *string
		if r.Category != nil {
			v := string(*r.Category)
			catPtr = &v
		}
		items = append(items, PostResponse{
			ID: r.ID,
			Author: AuthorSummary{
				ID:             r.AuthorID,
				Username:       r.Username,
				FullName:       r.FullName,
				AvatarURL:      s.resolvePtr(r.AvatarKey),
				HasActiveStory: r.HasActiveStory,
				HasUnseenStory: r.HasUnseenStory,
				IsCloseFriend:  r.IsCloseFriend,
			},
			Location:        r.Location,
			Caption:         r.Caption,
			Hashtags:        nonNilSlice(r.Hashtags),
			Category:        catPtr,
			MusicTitle:      r.MusicTitle,
			FilterID:        r.FilterID,
			FilterIntensity: r.FilterIntensity,
			Media:           nonNilMedia(mediaMap[r.ID]),
			LikesCount:      r.LikesCount,
			CommentsCount:   r.CommentsCount,
			SharesCount:     r.SharesCount,
			RepostsCount:    r.RepostsCount,
			HideLikeCount:   r.HideLikeCount,
			IsLiked:         r.IsLiked,
			IsSaved:         r.IsSaved,
			IsReposted:      r.IsReposted,
			TopComment:      topCommentMap[r.ID],
			CreatedAt:       r.CreatedAt,
		})
		nextCursor = pagination.Encode(r.CreatedAt, r.ID)
	}

	meta := &response.CursorMeta{HasMore: hasMore, Limit: limit}
	if hasMore {
		meta.NextCursor = nextCursor
	}
	return items, meta, nil
}

func (s *Service) Create(ctx context.Context, authorID uuid.UUID, req CreatePostRequest) (*PostResponse, error) {
	mediaIDs := make([]uuid.UUID, 0, len(req.MediaItems))
	seenMedia := make(map[uuid.UUID]struct{}, len(req.MediaItems))
	for _, m := range req.MediaItems {
		if _, dup := seenMedia[m.MediaID]; dup {
			return nil, apperr.Validation("Media duplikat tidak diperbolehkan", nil)
		}
		seenMedia[m.MediaID] = struct{}{}
		mediaIDs = append(mediaIDs, m.MediaID)
	}

	readyIDs, err := s.q.GetReadyOwnedMediaIDs(ctx, sqlc.GetReadyOwnedMediaIDsParams{
		OwnerID: authorID,
		Column2: mediaIDs,
	})
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("verify post media: %w", err))
	}
	if len(readyIDs) != len(mediaIDs) {
		return nil, apperr.Validation("Sebagian media belum siap atau bukan milik Anda", map[string][]string{
			"media_items": {"Media tidak valid atau belum selesai diproses"},
		})
	}

	tags := normalizeHashtags(req.Hashtags)
	filterID := strings.TrimSpace(req.FilterID)
	if filterID == "" {
		filterID = "original"
	}
	filterIntensity := int16(100)
	if req.FilterIntensity != nil {
		filterIntensity = *req.FilterIntensity
	}
	audience := sqlc.ContentAudienceAll
	if req.Audience == string(sqlc.ContentAudienceCloseFriends) {
		audience = sqlc.ContentAudienceCloseFriends
	}
	status := sqlc.PostStatusPublished
	if req.Status == string(sqlc.PostStatusDraft) {
		status = sqlc.PostStatusDraft
	}
	var catPtr *sqlc.ExploreCategory
	if req.Category != nil && *req.Category != "" {
		cat := sqlc.ExploreCategory(*req.Category)
		catPtr = &cat
	}

	var postID uuid.UUID
	err = s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		created, err := q.CreatePost(txCtx, sqlc.CreatePostParams{
			AuthorID:        authorID,
			Caption:         strings.TrimSpace(req.Caption),
			Hashtags:        tags,
			Category:        catPtr,
			Location:        strings.TrimSpace(req.Location),
			MusicTitle:      strings.TrimSpace(req.MusicTitle),
			FilterID:        filterID,
			FilterIntensity: filterIntensity,
			Audience:        audience,
			HideLikeCount:   req.HideLikeCount,
			Status:          status,
		})
		if err != nil {
			return apperr.Internal(fmt.Errorf("create post: %w", err))
		}
		postID = created.ID

		for i, m := range req.MediaItems {
			if err := q.CreatePostMedia(txCtx, sqlc.CreatePostMediaParams{
				PostID:    postID,
				MediaID:   m.MediaID,
				SortOrder: int16(i),
				AltText:   strings.TrimSpace(m.AltText),
			}); err != nil {
				return apperr.Internal(fmt.Errorf("insert post media: %w", err))
			}
		}

		if status == sqlc.PostStatusPublished {
			if len(tags) > 0 {
				if err := q.IncrementHashtags(txCtx, tags); err != nil {
					return apperr.Internal(fmt.Errorf("increment hashtags: %w", err))
				}
			}
			if err := q.AdjustUserCounters(txCtx, sqlc.AdjustUserCountersParams{
				ID:         authorID,
				PostsDelta: 1,
			}); err != nil {
				return apperr.Internal(fmt.Errorf("increment posts_count: %w", err))
			}
		}

		for _, uid := range req.TaggedUserIDs {
			if err := q.InsertPostUserTag(txCtx, sqlc.InsertPostUserTagParams{
				PostID: postID, UserID: uid, Role: sqlc.PostTagRoleTagged,
			}); err != nil {
				return apperr.Internal(fmt.Errorf("insert tagged user: %w", err))
			}
			if uid != authorID && status == sqlc.PostStatusPublished {
				_ = q.CreateEventNotification(txCtx, sqlc.CreateEventNotificationParams{
					RecipientID: uid,
					ActorID:     authorID,
					NotifType:   sqlc.NotificationTypeMention,
					PostID:      db.ToPGUUIDVal(postID),
				})
			}
		}
		for _, uid := range req.CollaboratorIDs {
			if err := q.InsertPostUserTag(txCtx, sqlc.InsertPostUserTagParams{
				PostID: postID, UserID: uid, Role: sqlc.PostTagRoleCollaborator,
			}); err != nil {
				return apperr.Internal(fmt.Errorf("insert collaborator: %w", err))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return s.GetDetail(ctx, authorID, postID)
}

func (s *Service) GetDetail(ctx context.Context, viewerID, postID uuid.UUID) (*PostResponse, error) {
	row, err := s.q.GetPostDetail(ctx, sqlc.GetPostDetailParams{UserID: viewerID, ID: postID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("Postingan tidak ditemukan")
		}
		return nil, apperr.Internal(fmt.Errorf("get post detail: %w", err))
	}

	if err := enforcePostVisibility(viewerID, row); err != nil {
		return nil, err
	}

	mediaMap, topMap, err := s.loadPostExtras(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return nil, err
	}

	var catPtr *string
	if row.Category != nil {
		v := string(*row.Category)
		catPtr = &v
	}

	return &PostResponse{
		ID: row.ID,
		Author: AuthorSummary{
			ID:            row.AuthorID,
			Username:      row.Username,
			FullName:      row.FullName,
			AvatarURL:     s.resolvePtr(row.AvatarKey),
			IsCloseFriend: row.IsCloseFriend,
		},
		Location:        row.Location,
		Caption:         row.Caption,
		Hashtags:        nonNilSlice(row.Hashtags),
		Category:        catPtr,
		MusicTitle:      row.MusicTitle,
		FilterID:        row.FilterID,
		FilterIntensity: row.FilterIntensity,
		Media:           nonNilMedia(mediaMap[row.ID]),
		LikesCount:      row.LikesCount,
		CommentsCount:   row.CommentsCount,
		SharesCount:     row.SharesCount,
		RepostsCount:    row.RepostsCount,
		HideLikeCount:   row.HideLikeCount,
		IsLiked:         row.IsLiked,
		IsSaved:         row.IsSaved,
		IsReposted:      row.IsReposted,
		TopComment:      topMap[row.ID],
		CreatedAt:       row.CreatedAt,
	}, nil
}

func (s *Service) Delete(ctx context.Context, userID, postID uuid.UUID) error {
	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		deleted, err := q.SoftDeletePost(txCtx, sqlc.SoftDeletePostParams{ID: postID, AuthorID: userID})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.NotFound("Postingan tidak ditemukan atau bukan milik Anda")
			}
			return apperr.Internal(fmt.Errorf("soft delete post: %w", err))
		}
		if deleted.Status == sqlc.PostStatusPublished {
			if err := q.AdjustUserCounters(txCtx, sqlc.AdjustUserCountersParams{ID: userID, PostsDelta: -1}); err != nil {
				return apperr.Internal(err)
			}
			if len(deleted.Hashtags) > 0 {
				if err := q.DecrementHashtags(txCtx, deleted.Hashtags); err != nil {
					return apperr.Internal(err)
				}
			}
		}
		return nil
	})
}

func (s *Service) SetLike(ctx context.Context, userID, postID uuid.UUID, like bool) error {
	postRow, err := s.ensureAccessiblePost(ctx, userID, postID)
	if err != nil {
		return err
	}

	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		var delta int32
		if like {
			n, err := q.InsertPostLike(txCtx, sqlc.InsertPostLikeParams{PostID: postID, UserID: userID})
			if err != nil {
				return apperr.Internal(fmt.Errorf("insert post like: %w", err))
			}
			if n > 0 {
				delta = 1
			}
			if postRow.AuthorID != userID {
				_ = q.UpsertToggleNotification(txCtx, sqlc.UpsertToggleNotificationParams{
					RecipientID: postRow.AuthorID,
					ActorID:     userID,
					NotifType:   sqlc.NotificationTypeLike,
					PostID:      db.ToPGUUIDVal(postID),
				})
			}
		} else {
			n, err := q.DeletePostLike(txCtx, sqlc.DeletePostLikeParams{PostID: postID, UserID: userID})
			if err != nil {
				return apperr.Internal(fmt.Errorf("delete post like: %w", err))
			}
			if n > 0 {
				delta = -1
			}
			if postRow.AuthorID != userID {
				_ = q.DeleteToggleNotification(txCtx, sqlc.DeleteToggleNotificationParams{
					RecipientID: postRow.AuthorID,
					ActorID:     userID,
					NotifType:   sqlc.NotificationTypeLike,
					PostID:      db.ToPGUUIDVal(postID),
				})
			}
		}
		if delta != 0 {
			return q.AdjustPostCounts(txCtx, sqlc.AdjustPostCountsParams{ID: postID, LikesDelta: delta})
		}
		return nil
	})
}

func (s *Service) SetSave(ctx context.Context, userID, postID uuid.UUID, save bool) error {
	if _, err := s.ensureAccessiblePost(ctx, userID, postID); err != nil {
		return err
	}
	if save {
		_, err := s.q.InsertPostSave(ctx, sqlc.InsertPostSaveParams{PostID: postID, UserID: userID})
		return err
	}
	_, err := s.q.DeletePostSave(ctx, sqlc.DeletePostSaveParams{PostID: postID, UserID: userID})
	return err
}

func (s *Service) SetRepost(ctx context.Context, userID, postID uuid.UUID, repost bool) error {
	postRow, err := s.ensureAccessiblePost(ctx, userID, postID)
	if err != nil {
		return err
	}

	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		var delta int32
		if repost {
			n, err := q.InsertPostRepost(txCtx, sqlc.InsertPostRepostParams{PostID: postID, UserID: userID})
			if err != nil {
				return apperr.Internal(err)
			}
			if n > 0 {
				delta = 1
			}
			if postRow.AuthorID != userID {
				_ = q.UpsertToggleNotification(txCtx, sqlc.UpsertToggleNotificationParams{
					RecipientID: postRow.AuthorID,
					ActorID:     userID,
					NotifType:   sqlc.NotificationTypeRepost,
					PostID:      db.ToPGUUIDVal(postID),
				})
			}
		} else {
			n, err := q.DeletePostRepost(txCtx, sqlc.DeletePostRepostParams{PostID: postID, UserID: userID})
			if err != nil {
				return apperr.Internal(err)
			}
			if n > 0 {
				delta = -1
			}
			if postRow.AuthorID != userID {
				_ = q.DeleteToggleNotification(txCtx, sqlc.DeleteToggleNotificationParams{
					RecipientID: postRow.AuthorID,
					ActorID:     userID,
					NotifType:   sqlc.NotificationTypeRepost,
					PostID:      db.ToPGUUIDVal(postID),
				})
			}
		}
		if delta != 0 {
			return q.AdjustPostCounts(txCtx, sqlc.AdjustPostCountsParams{ID: postID, RepostsDelta: delta})
		}
		return nil
	})
}

func (s *Service) RecordShare(ctx context.Context, userID, postID uuid.UUID) error {
	if _, err := s.ensureAccessiblePost(ctx, userID, postID); err != nil {
		return err
	}
	return s.q.AdjustPostCounts(ctx, sqlc.AdjustPostCountsParams{ID: postID, SharesDelta: 1})
}

func (s *Service) ListComments(ctx context.Context, viewerID, postID uuid.UUID, sortMode, cursor string, limit int) ([]CommentResponse, *response.CursorMeta, error) {
	postRow, err := s.ensureAccessiblePost(ctx, viewerID, postID)
	if err != nil {
		return nil, nil, err
	}
	if sortMode == "" {
		sortMode = "top"
	}

	pinnedFlag, likesCursor, cursorTime, cursorID, err := decodeCommentCursor(cursor)
	if err != nil {
		return nil, nil, err
	}

	fetchLimit := int32(limit + 1)
	type commentRow struct {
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
	var baseRows []commentRow

	switch sortMode {
	case "newest":
		rows, err := s.q.GetPostCommentsNewest(ctx, sqlc.GetPostCommentsNewestParams{
			UserID:       viewerID,
			PostID:       db.ToPGUUIDVal(postID),
			Limit:        fetchLimit,
			CursorPinned: pinnedFlag,
			CursorTime:   db.ToPGTimestamptz(cursorTime),
			CursorID:     db.ToPGUUID(cursorID),
		})
		if err != nil {
			return nil, nil, apperr.Internal(fmt.Errorf("list newest comments: %w", err))
		}
		for _, r := range rows {
			baseRows = append(baseRows, commentRow{r.ID, r.AuthorID, r.Content, r.GifUrl, r.IsPinned, r.LikesCount, r.CreatedAt, r.Username, r.AvatarKey, r.IsLiked})
		}
	case "top":
		rows, err := s.q.GetPostCommentsTop(ctx, sqlc.GetPostCommentsTopParams{
			UserID:       viewerID,
			PostID:       db.ToPGUUIDVal(postID),
			Limit:        fetchLimit,
			CursorPinned: pinnedFlag,
			CursorLikes:  likesCursor,
			CursorTime:   db.ToPGTimestamptz(cursorTime),
			CursorID:     db.ToPGUUID(cursorID),
		})
		if err != nil {
			return nil, nil, apperr.Internal(fmt.Errorf("list top comments: %w", err))
		}
		for _, r := range rows {
			baseRows = append(baseRows, commentRow{r.ID, r.AuthorID, r.Content, r.GifUrl, r.IsPinned, r.LikesCount, r.CreatedAt, r.Username, r.AvatarKey, r.IsLiked})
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
		replies, err := s.q.GetCommentRepliesBatch(ctx, sqlc.GetCommentRepliesBatchParams{
			UserID:  viewerID,
			Column2: parentIDs,
		})
		if err != nil {
			return nil, nil, apperr.Internal(fmt.Errorf("load comment replies: %w", err))
		}
		for _, rep := range replies {
			pid := db.FromPGUUID(rep.ParentID)
			if pid == nil {
				continue
			}
			replyMap[*pid] = append(replyMap[*pid], CommentReplyResponse{
				ID:         rep.ID,
				Username:   rep.Username,
				AvatarURL:  s.resolvePtr(rep.AvatarKey),
				IsCreator:  rep.AuthorID == postRow.AuthorID,
				Content:    rep.Content,
				GifURL:     rep.GifUrl,
				LikesCount: rep.LikesCount,
				IsLiked:    rep.IsLiked,
				CreatedAt:  rep.CreatedAt,
			})
		}
	}

	out := make([]CommentResponse, 0, len(baseRows))
	var nextCursor string
	for _, c := range baseRows {
		repList := replyMap[c.ID]
		if repList == nil {
			repList = []CommentReplyResponse{}
		}
		out = append(out, CommentResponse{
			ID:         c.ID,
			Username:   c.Username,
			AvatarURL:  s.resolvePtr(c.AvatarKey),
			IsCreator:  c.AuthorID == postRow.AuthorID,
			IsPinned:   c.IsPinned,
			Content:    c.Content,
			GifURL:     c.GifURL,
			LikesCount: c.LikesCount,
			IsLiked:    c.IsLiked,
			Replies:    repList,
			CreatedAt:  c.CreatedAt,
		})
		nextCursor = encodeCommentCursor(c.IsPinned, c.LikesCount, c.CreatedAt, c.ID)
	}

	meta := &response.CursorMeta{HasMore: hasMore, Limit: limit}
	if hasMore {
		meta.NextCursor = nextCursor
	}
	return out, meta, nil
}

func (s *Service) AddComment(ctx context.Context, authorID, postID uuid.UUID, req CreateCommentRequest) (*CommentResponse, error) {
	content := strings.TrimSpace(req.Content)
	if content == "" && (req.GifURL == nil || strings.TrimSpace(*req.GifURL) == "") {
		return nil, apperr.Validation("Komentar atau GIF wajib diisi", map[string][]string{
			"content": {"Komentar tidak boleh kosong"},
		})
	}

	postRow, err := s.ensureAccessiblePost(ctx, authorID, postID)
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
		pPostID := db.FromPGUUID(parent.PostID)
		if pPostID == nil || *pPostID != postID || parent.ParentID.Valid {
			return nil, apperr.Validation("Balasan hanya boleh ditujukan ke komentar utama di post yang sama", nil)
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
			PostID:   db.ToPGUUIDVal(postID),
			AuthorID: authorID,
			ParentID: db.ToPGUUID(req.ParentID),
			Content:  content,
			GifUrl:   req.GifURL,
		})
		if err != nil {
			return apperr.Internal(fmt.Errorf("create comment: %w", err))
		}
		if err := q.AdjustPostCounts(txCtx, sqlc.AdjustPostCountsParams{ID: postID, CommentsDelta: 1}); err != nil {
			return apperr.Internal(err)
		}
		if postRow.AuthorID != authorID {
			_ = q.CreateEventNotification(txCtx, sqlc.CreateEventNotificationParams{
				RecipientID: postRow.AuthorID,
				ActorID:     authorID,
				NotifType:   sqlc.NotificationTypeComment,
				PostID:      db.ToPGUUIDVal(postID),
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
		IsCreator:  authorID == postRow.AuthorID,
		IsPinned:   created.IsPinned,
		Content:    created.Content,
		GifURL:     created.GifUrl,
		LikesCount: created.LikesCount,
		Replies:    []CommentReplyResponse{},
		CreatedAt:  created.CreatedAt,
	}, nil
}

func (s *Service) SetCommentLike(ctx context.Context, userID, commentID uuid.UUID, like bool) error {
	cRow, err := s.q.GetCommentByID(ctx, commentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Komentar tidak ditemukan")
		}
		return apperr.Internal(err)
	}

	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		var delta int32
		if like {
			n, err := q.InsertCommentLike(txCtx, sqlc.InsertCommentLikeParams{CommentID: commentID, UserID: userID})
			if err != nil {
				return apperr.Internal(err)
			}
			if n > 0 {
				delta = 1
			}
			if cRow.AuthorID != userID {
				_ = q.UpsertToggleNotification(txCtx, sqlc.UpsertToggleNotificationParams{
					RecipientID: cRow.AuthorID,
					ActorID:     userID,
					NotifType:   sqlc.NotificationTypeLike,
					PostID:      cRow.PostID,
					ReelID:      cRow.ReelID,
					CommentID:   db.ToPGUUIDVal(commentID),
				})
			}
		} else {
			n, err := q.DeleteCommentLike(txCtx, sqlc.DeleteCommentLikeParams{CommentID: commentID, UserID: userID})
			if err != nil {
				return apperr.Internal(err)
			}
			if n > 0 {
				delta = -1
			}
			if cRow.AuthorID != userID {
				_ = q.DeleteToggleNotification(txCtx, sqlc.DeleteToggleNotificationParams{
					RecipientID: cRow.AuthorID,
					ActorID:     userID,
					NotifType:   sqlc.NotificationTypeLike,
					PostID:      cRow.PostID,
					ReelID:      cRow.ReelID,
					CommentID:   db.ToPGUUIDVal(commentID),
				})
			}
		}
		if delta != 0 {
			return q.AdjustCommentLikesCount(txCtx, sqlc.AdjustCommentLikesCountParams{ID: commentID, LikesCount: delta})
		}
		return nil
	})
}

func (s *Service) PinComment(ctx context.Context, userID, commentID uuid.UUID, pinned bool) error {
	cRow, err := s.q.GetCommentByID(ctx, commentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Komentar tidak ditemukan")
		}
		return apperr.Internal(err)
	}
	if cRow.ParentID.Valid {
		return apperr.Validation("Hanya komentar utama yang dapat disematkan", nil)
	}
	if !cRow.PostID.Valid {
		return apperr.Validation("Target komentar tidak valid", nil)
	}

	postID := uuid.UUID(cRow.PostID.Bytes)
	postRow, err := s.q.GetPostByID(ctx, postID)
	if err != nil {
		return apperr.NotFound("Postingan tidak ditemukan")
	}
	if postRow.AuthorID != userID {
		return apperr.Forbidden(constants.ErrCodeForbidden, "Hanya pemilik postingan yang dapat menyematkan komentar")
	}

	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		if pinned {
			if err := q.UnpinPostComments(txCtx, pgtype.UUID{Bytes: postID, Valid: true}); err != nil {
				return apperr.Internal(err)
			}
		}
		_, err := q.SetCommentPinned(txCtx, sqlc.SetCommentPinnedParams{ID: commentID, IsPinned: pinned})
		return err
	})
}

func (s *Service) DeleteComment(ctx context.Context, userID, commentID uuid.UUID) error {
	cRow, err := s.q.GetCommentByID(ctx, commentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Komentar tidak ditemukan")
		}
		return apperr.Internal(err)
	}

	var postAuthorID uuid.UUID
	var postID uuid.UUID
	if cRow.PostID.Valid {
		postID = uuid.UUID(cRow.PostID.Bytes)
		p, err := s.q.GetPostByID(ctx, postID)
		if err != nil {
			return apperr.NotFound("Postingan tidak ditemukan")
		}
		postAuthorID = p.AuthorID
	}
	if cRow.AuthorID != userID && postAuthorID != userID {
		return apperr.Forbidden(constants.ErrCodeForbidden, "Anda tidak berhak menghapus komentar ini")
	}

	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		deletedCount, err := q.SoftDeleteCommentTree(txCtx, commentID)
		if err != nil {
			return apperr.Internal(err)
		}
		if deletedCount > 0 && cRow.PostID.Valid {
			return q.AdjustPostCounts(txCtx, sqlc.AdjustPostCountsParams{
				ID:            postID,
				CommentsDelta: -int32(deletedCount),
			})
		}
		return nil
	})
}

func (s *Service) ensureAccessiblePost(ctx context.Context, viewerID, postID uuid.UUID) (sqlc.GetPostDetailRow, error) {
	row, err := s.q.GetPostDetail(ctx, sqlc.GetPostDetailParams{UserID: viewerID, ID: postID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.GetPostDetailRow{}, apperr.NotFound("Postingan tidak ditemukan")
		}
		return sqlc.GetPostDetailRow{}, apperr.Internal(fmt.Errorf("get post detail: %w", err))
	}
	if err := enforcePostVisibility(viewerID, row); err != nil {
		return sqlc.GetPostDetailRow{}, err
	}
	return row, nil
}

func enforcePostVisibility(viewerID uuid.UUID, row sqlc.GetPostDetailRow) error {
	if row.IsBlocked {
		return apperr.Forbidden(constants.ErrCodeUserBlocked, "Konten tidak dapat diakses")
	}
	if row.AuthorID == viewerID {
		return nil
	}
	if row.Status == sqlc.PostStatusDraft {
		return apperr.NotFound("Postingan tidak ditemukan")
	}
	if row.IsPrivate && !row.IsFollowingAuthor {
		return apperr.Forbidden(constants.ErrCodeAccountPrivate, "Akun ini bersifat privat")
	}
	if row.Audience == sqlc.ContentAudienceCloseFriends && !row.IsCloseFriend {
		return apperr.Forbidden(constants.ErrCodeForbidden, "Konten khusus Teman Dekat")
	}
	return nil
}

func (s *Service) loadPostExtras(ctx context.Context, postIDs []uuid.UUID) (map[uuid.UUID][]MediaItem, map[uuid.UUID]*TopCommentPreview, error) {
	mediaMap := make(map[uuid.UUID][]MediaItem, len(postIDs))
	topMap := make(map[uuid.UUID]*TopCommentPreview, len(postIDs))
	if len(postIDs) == 0 {
		return mediaMap, topMap, nil
	}

	mediaRows, err := s.q.GetPostMediaBatch(ctx, postIDs)
	if err != nil {
		return nil, nil, apperr.Internal(fmt.Errorf("batch load post media: %w", err))
	}
	for _, m := range mediaRows {
		mediaMap[m.PostID] = append(mediaMap[m.PostID], MediaItem{
			MediaID: m.MediaID,
			URL:     s.urls.PublicURL(m.MediaKey),
			Width:   m.Width,
			Height:  m.Height,
			AltText: m.AltText,
		})
	}

	topRows, err := s.q.GetTopCommentsBatch(ctx, postIDs)
	if err != nil {
		return nil, nil, apperr.Internal(fmt.Errorf("batch load top comments: %w", err))
	}
	for _, tc := range topRows {
		pid := db.FromPGUUID(tc.PostID)
		if pid != nil {
			topMap[*pid] = &TopCommentPreview{Username: tc.Username, Content: tc.Content}
		}
	}
	return mediaMap, topMap, nil
}

func normalizeHashtags(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, t := range in {
		clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(t)), "#")
		if clean == "" {
			continue
		}
		if _, dup := seen[clean]; !dup {
			seen[clean] = struct{}{}
			out = append(out, clean)
		}
	}
	return out
}

func nonNilSlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nonNilMedia(m []MediaItem) []MediaItem {
	if m == nil {
		return []MediaItem{}
	}
	return m
}

func encodeCommentCursor(pinned bool, likes int32, created time.Time, id uuid.UUID) string {
	return fmt.Sprintf("%t|%d|%s|%s", pinned, likes, created.UTC().Format(time.RFC3339Nano), id.String())
}

func decodeCommentCursor(raw string) (*bool, *int32, *time.Time, *uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil, nil, nil, nil
	}
	parts := strings.Split(raw, "|")
	if len(parts) != 4 {
		return nil, nil, nil, nil, apperr.Validation("Format cursor komentar tidak valid", nil)
	}
	p, err := strconv.ParseBool(parts[0])
	if err != nil {
		return nil, nil, nil, nil, apperr.Validation("Format cursor komentar tidak valid", nil)
	}
	l64, err := strconv.ParseInt(parts[1], 10, 32)
	if err != nil {
		return nil, nil, nil, nil, apperr.Validation("Format cursor komentar tidak valid", nil)
	}
	t, err := time.Parse(time.RFC3339Nano, parts[2])
	if err != nil {
		return nil, nil, nil, nil, apperr.Validation("Format cursor komentar tidak valid", nil)
	}
	id, err := uuid.Parse(parts[3])
	if err != nil {
		return nil, nil, nil, nil, apperr.Validation("Format cursor komentar tidak valid", nil)
	}
	l32 := int32(l64)
	return &p, &l32, &t, &id, nil
}
