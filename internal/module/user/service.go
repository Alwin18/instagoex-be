package user

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"insta-go/internal/shared/constants"
	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"
	apperr "insta-go/internal/shared/errors"
	"insta-go/internal/shared/pagination"
	"insta-go/internal/shared/response"
)

// URLResolver converts stored MinIO object keys into browser-accessible URLs.
type URLResolver interface {
	PublicURL(objectKey string) string
}

// Service manages user profiles, privacy, close friends, follow, block, and profile content tabs.
type Service struct {
	q        sqlc.Querier
	txRunner db.TxRunner
	urls     URLResolver
}

// NewService constructs a user Service.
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

// GetMe returns the authenticated user's own profile.
func (s *Service) GetMe(ctx context.Context, userID uuid.UUID) (*OwnProfileResponse, error) {
	row, err := s.q.GetUserProfileOwn(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("Pengguna tidak ditemukan")
		}
		return nil, apperr.Internal(fmt.Errorf("get own profile: %w", err))
	}

	return &OwnProfileResponse{
		ID:             row.ID,
		Username:       row.Username,
		FullName:       row.FullName,
		Email:          row.Email,
		Bio:            row.Bio,
		Website:        row.Website,
		AvatarURL:      s.resolvePtr(row.AvatarKey),
		IsPrivate:      row.IsPrivate,
		IsVerified:     row.IsVerified,
		PostsCount:     row.PostsCount,
		FollowersCount: row.FollowersCount,
		FollowingCount: row.FollowingCount,
		HasActiveStory: row.HasActiveStory,
	}, nil
}

// GetOtherProfile returns another user's public/relational profile.
func (s *Service) GetOtherProfile(ctx context.Context, viewerID uuid.UUID, username string) (*OtherProfileResponse, error) {
	row, err := s.q.GetUserProfileOther(ctx, sqlc.GetUserProfileOtherParams{
		FollowerID: viewerID,
		Lower:      strings.TrimSpace(username),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("Pengguna tidak ditemukan")
		}
		return nil, apperr.Internal(fmt.Errorf("get other profile: %w", err))
	}

	if row.IsBlocked {
		return nil, apperr.Forbidden(constants.ErrCodeUserBlocked, "Pengguna ini tidak dapat diakses")
	}

	canView := !row.IsPrivate || row.IsFollowing || row.ID == viewerID
	return &OtherProfileResponse{
		ID:                   row.ID,
		Username:             row.Username,
		FullName:             row.FullName,
		Bio:                  row.Bio,
		Website:              row.Website,
		AvatarURL:            s.resolvePtr(row.AvatarKey),
		IsPrivate:            row.IsPrivate,
		IsVerified:           row.IsVerified,
		PostsCount:           row.PostsCount,
		FollowersCount:       row.FollowersCount,
		FollowingCount:       row.FollowingCount,
		IsFollowing:          row.IsFollowing,
		IsFollowedBy:         row.IsFollowedBy,
		FollowRequestPending: row.FollowRequestPending,
		IsBlocked:            false,
		IsCloseFriend:        row.IsCloseFriend,
		CanViewPosts:         canView,
		HasActiveStory:       row.HasActiveStory && canView,
		HasUnseenStory:       row.HasUnseenStory && canView,
	}, nil
}

// UpdateMe updates editable profile fields and avatar for userID.
func (s *Service) UpdateMe(ctx context.Context, userID uuid.UUID, req UpdateProfileRequest) (*OwnProfileResponse, error) {
	var fullName, username, bio, website *string
	if req.FullName != nil {
		v := strings.TrimSpace(*req.FullName)
		fullName = &v
	}
	if req.Username != nil {
		v := strings.ToLower(strings.TrimSpace(*req.Username))
		username = &v
	}
	if req.Bio != nil {
		v := strings.TrimSpace(*req.Bio)
		bio = &v
	}
	if req.Website != nil {
		v := strings.TrimSpace(*req.Website)
		website = &v
	}

	if !req.ClearAvatar && req.AvatarMediaID != nil {
		readyIDs, err := s.q.GetReadyOwnedMediaIDs(ctx, sqlc.GetReadyOwnedMediaIDsParams{
			OwnerID: userID,
			Column2: []uuid.UUID{*req.AvatarMediaID},
		})
		if err != nil {
			return nil, apperr.Internal(fmt.Errorf("verify avatar media: %w", err))
		}
		if len(readyIDs) == 0 {
			return nil, apperr.Validation("Media avatar belum siap atau bukan milik Anda", map[string][]string{
				"avatar_media_id": {"Media avatar tidak valid"},
			})
		}
	}

	_, err := s.q.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{
		ID:            userID,
		FullName:      fullName,
		Username:      username,
		Bio:           bio,
		Website:       website,
		ClearAvatar:   req.ClearAvatar,
		AvatarMediaID: db.ToPGUUID(req.AvatarMediaID),
	})
	if err != nil {
		if c, ok := db.UniqueConstraint(err); ok && c == "users_username_key" {
			return nil, apperr.Conflict(constants.ErrCodeConflictUsername, "Username sudah digunakan", map[string][]string{
				"username": {"Username sudah terdaftar"},
			})
		}
		return nil, apperr.Internal(fmt.Errorf("update profile: %w", err))
	}

	return s.GetMe(ctx, userID)
}

// UpdatePrivacy updates account privacy flag.
func (s *Service) UpdatePrivacy(ctx context.Context, userID uuid.UUID, isPrivate bool) error {
	if _, err := s.q.UpdateUserPrivacy(ctx, sqlc.UpdateUserPrivacyParams{
		ID:        userID,
		IsPrivate: isPrivate,
	}); err != nil {
		return apperr.Internal(fmt.Errorf("update privacy: %w", err))
	}
	return nil
}

// ListCloseFriends returns userID's curated Close Friends list.
func (s *Service) ListCloseFriends(ctx context.Context, userID uuid.UUID) ([]UserListItem, error) {
	rows, err := s.q.ListCloseFriends(ctx, userID)
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("list close friends: %w", err))
	}
	out := make([]UserListItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, UserListItem{
			ID:        r.ID,
			Username:  r.Username,
			FullName:  r.FullName,
			AvatarURL: s.resolvePtr(r.AvatarKey),
		})
	}
	return out, nil
}

// ReplaceCloseFriends replaces userID's Close Friends list atomically.
func (s *Service) ReplaceCloseFriends(ctx context.Context, userID uuid.UUID, friendIDs []uuid.UUID) error {
	seen := make(map[uuid.UUID]struct{}, len(friendIDs))
	deduped := make([]uuid.UUID, 0, len(friendIDs))
	for _, fid := range friendIDs {
		if fid == userID {
			continue
		}
		if _, ok := seen[fid]; !ok {
			seen[fid] = struct{}{}
			deduped = append(deduped, fid)
		}
	}

	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		if err := q.DeleteAllCloseFriends(txCtx, userID); err != nil {
			return apperr.Internal(fmt.Errorf("clear close friends: %w", err))
		}
		if len(deduped) > 0 {
			if err := q.InsertCloseFriendsBatch(txCtx, sqlc.InsertCloseFriendsBatchParams{
				UserID:  userID,
				Column2: deduped,
			}); err != nil {
				return apperr.Internal(fmt.Errorf("insert close friends: %w", err))
			}
		}
		return nil
	})
}

// ListBlocked returns users blocked by userID.
func (s *Service) ListBlocked(ctx context.Context, userID uuid.UUID) ([]UserListItem, error) {
	rows, err := s.q.ListBlockedUsers(ctx, userID)
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("list blocked users: %w", err))
	}
	out := make([]UserListItem, 0, len(rows))
	for _, r := range rows {
		blockedAt := r.BlockedAt
		out = append(out, UserListItem{
			ID:        r.ID,
			Username:  r.Username,
			FullName:  r.FullName,
			AvatarURL: s.resolvePtr(r.AvatarKey),
			BlockedAt: &blockedAt,
		})
	}
	return out, nil
}

// Follow creates a direct follow or a pending follow request for private targets.
func (s *Service) Follow(ctx context.Context, viewerID uuid.UUID, targetUsername string) (*FollowActionResponse, error) {
	target, err := s.q.GetUserByUsername(ctx, strings.TrimSpace(targetUsername))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("Pengguna tidak ditemukan")
		}
		return nil, apperr.Internal(fmt.Errorf("find target user: %w", err))
	}
	if target.ID == viewerID {
		return nil, apperr.Validation("Tidak dapat mengikuti akun sendiri", nil)
	}

	blocked, err := s.q.HasBlockBetween(ctx, sqlc.HasBlockBetweenParams{BlockerID: viewerID, BlockedID: target.ID})
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("check block: %w", err))
	}
	if blocked {
		return nil, apperr.Forbidden(constants.ErrCodeUserBlocked, "Tidak dapat mengikuti pengguna ini")
	}

	status := "following"
	err = s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		if err := q.LockUsersOrdered(txCtx, db.OrderedUUIDPair(viewerID, target.ID)); err != nil {
			return apperr.Internal(fmt.Errorf("lock users: %w", err))
		}

		already, err := q.IsFollowing(txCtx, sqlc.IsFollowingParams{FollowerID: viewerID, FollowingID: target.ID})
		if err != nil {
			return apperr.Internal(fmt.Errorf("check following: %w", err))
		}
		if already {
			status = "following"
			return nil
		}

		if target.IsPrivate {
			if _, err := q.UpsertFollowRequest(txCtx, sqlc.UpsertFollowRequestParams{
				RequesterID: viewerID,
				TargetID:    target.ID,
			}); err != nil {
				return apperr.Internal(fmt.Errorf("upsert follow request: %w", err))
			}
			_ = q.UpsertToggleNotification(txCtx, sqlc.UpsertToggleNotificationParams{
				RecipientID: target.ID,
				ActorID:     viewerID,
				NotifType:   sqlc.NotificationTypeFollowRequest,
			})
			status = "requested"
			return nil
		}

		inserted, err := q.CreateUserFollow(txCtx, sqlc.CreateUserFollowParams{
			FollowerID:  viewerID,
			FollowingID: target.ID,
		})
		if err != nil {
			return apperr.Internal(fmt.Errorf("create follow: %w", err))
		}
		if inserted > 0 {
			if err := q.AdjustUserCounters(txCtx, sqlc.AdjustUserCountersParams{
				ID:             target.ID,
				FollowersDelta: 1,
			}); err != nil {
				return apperr.Internal(fmt.Errorf("inc followers count: %w", err))
			}
			if err := q.AdjustUserCounters(txCtx, sqlc.AdjustUserCountersParams{
				ID:             viewerID,
				FollowingDelta: 1,
			}); err != nil {
				return apperr.Internal(fmt.Errorf("inc following count: %w", err))
			}
			_ = q.UpsertToggleNotification(txCtx, sqlc.UpsertToggleNotificationParams{
				RecipientID: target.ID,
				ActorID:     viewerID,
				NotifType:   sqlc.NotificationTypeFollow,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &FollowActionResponse{Status: status}, nil
}

// Unfollow removes an active follow or cancels a pending follow request.
func (s *Service) Unfollow(ctx context.Context, viewerID uuid.UUID, targetUsername string) (*FollowActionResponse, error) {
	target, err := s.q.GetUserByUsername(ctx, strings.TrimSpace(targetUsername))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("Pengguna tidak ditemukan")
		}
		return nil, apperr.Internal(fmt.Errorf("find target user: %w", err))
	}
	if target.ID == viewerID {
		return &FollowActionResponse{Status: "none"}, nil
	}

	err = s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		if err := q.LockUsersOrdered(txCtx, db.OrderedUUIDPair(viewerID, target.ID)); err != nil {
			return apperr.Internal(fmt.Errorf("lock users: %w", err))
		}

		deleted, err := q.DeleteUserFollow(txCtx, sqlc.DeleteUserFollowParams{
			FollowerID:  viewerID,
			FollowingID: target.ID,
		})
		if err != nil {
			return apperr.Internal(fmt.Errorf("delete follow: %w", err))
		}
		if deleted > 0 {
			if err := q.AdjustUserCounters(txCtx, sqlc.AdjustUserCountersParams{
				ID:             target.ID,
				FollowersDelta: -1,
			}); err != nil {
				return apperr.Internal(fmt.Errorf("dec followers count: %w", err))
			}
			if err := q.AdjustUserCounters(txCtx, sqlc.AdjustUserCountersParams{
				ID:             viewerID,
				FollowingDelta: -1,
			}); err != nil {
				return apperr.Internal(fmt.Errorf("dec following count: %w", err))
			}
		}

		if _, err := q.DeleteFollowRequestByPair(txCtx, sqlc.DeleteFollowRequestByPairParams{
			RequesterID: viewerID,
			TargetID:    target.ID,
		}); err != nil {
			return apperr.Internal(fmt.Errorf("delete pending request: %w", err))
		}

		_ = q.DeleteToggleNotification(txCtx, sqlc.DeleteToggleNotificationParams{
			RecipientID: target.ID,
			ActorID:     viewerID,
			NotifType:   sqlc.NotificationTypeFollow,
		})
		_ = q.DeleteToggleNotification(txCtx, sqlc.DeleteToggleNotificationParams{
			RecipientID: target.ID,
			ActorID:     viewerID,
			NotifType:   sqlc.NotificationTypeFollowRequest,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &FollowActionResponse{Status: "none"}, nil
}

// Block adds a user block and strips follows, follow requests, and close-friend links in both directions.
func (s *Service) Block(ctx context.Context, viewerID uuid.UUID, targetUsername string) error {
	target, err := s.q.GetUserByUsername(ctx, strings.TrimSpace(targetUsername))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Pengguna tidak ditemukan")
		}
		return apperr.Internal(fmt.Errorf("find target user: %w", err))
	}
	if target.ID == viewerID {
		return apperr.Validation("Tidak dapat memblokir akun sendiri", nil)
	}

	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		if err := q.LockUsersOrdered(txCtx, db.OrderedUUIDPair(viewerID, target.ID)); err != nil {
			return apperr.Internal(fmt.Errorf("lock users: %w", err))
		}
		if _, err := q.InsertUserBlock(txCtx, sqlc.InsertUserBlockParams{
			BlockerID: viewerID,
			BlockedID: target.ID,
		}); err != nil {
			return apperr.Internal(fmt.Errorf("insert block: %w", err))
		}

		if err := removeFollowEdge(txCtx, q, viewerID, target.ID); err != nil {
			return err
		}
		if err := removeFollowEdge(txCtx, q, target.ID, viewerID); err != nil {
			return err
		}
		_, _ = q.DeleteFollowRequestByPair(txCtx, sqlc.DeleteFollowRequestByPairParams{RequesterID: viewerID, TargetID: target.ID})
		_, _ = q.DeleteFollowRequestByPair(txCtx, sqlc.DeleteFollowRequestByPairParams{RequesterID: target.ID, TargetID: viewerID})
		_ = q.DeleteCloseFriendPair(txCtx, sqlc.DeleteCloseFriendPairParams{UserID: viewerID, FriendID: target.ID})
		return nil
	})
}

func removeFollowEdge(ctx context.Context, q sqlc.Querier, followerID, followingID uuid.UUID) error {
	deleted, err := q.DeleteUserFollow(ctx, sqlc.DeleteUserFollowParams{
		FollowerID:  followerID,
		FollowingID: followingID,
	})
	if err != nil {
		return apperr.Internal(fmt.Errorf("delete follow on block: %w", err))
	}
	if deleted > 0 {
		if err := q.AdjustUserCounters(ctx, sqlc.AdjustUserCountersParams{ID: followingID, FollowersDelta: -1}); err != nil {
			return apperr.Internal(err)
		}
		if err := q.AdjustUserCounters(ctx, sqlc.AdjustUserCountersParams{ID: followerID, FollowingDelta: -1}); err != nil {
			return apperr.Internal(err)
		}
	}
	return nil
}

// Unblock removes a block created by viewerID.
func (s *Service) Unblock(ctx context.Context, viewerID uuid.UUID, targetUsername string) error {
	target, err := s.q.GetUserByUsername(ctx, strings.TrimSpace(targetUsername))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Pengguna tidak ditemukan")
		}
		return apperr.Internal(fmt.Errorf("find target user: %w", err))
	}
	if _, err := s.q.DeleteUserBlock(ctx, sqlc.DeleteUserBlockParams{
		BlockerID: viewerID,
		BlockedID: target.ID,
	}); err != nil {
		return apperr.Internal(fmt.Errorf("delete block: %w", err))
	}
	return nil
}

// ListProfilePosts returns paginated grid tiles for own or another user's profile tabs.
func (s *Service) ListProfilePosts(ctx context.Context, viewerID uuid.UUID, username string, isSelf bool, tab, cursor string, limit int) ([]ProfilePostTile, *response.CursorMeta, error) {
	cursorTime, cursorID, err := pagination.Decode(cursor)
	if err != nil {
		return nil, nil, err
	}

	targetID := viewerID
	includeCF := true

	if !isSelf {
		prof, err := s.GetOtherProfile(ctx, viewerID, username)
		if err != nil {
			return nil, nil, err
		}
		if !prof.CanViewPosts {
			return nil, nil, apperr.Forbidden(constants.ErrCodeAccountPrivate, "Akun ini bersifat privat")
		}
		targetID = prof.ID
		includeCF = prof.ID == viewerID || prof.IsCloseFriend
	}

	if tab == "" {
		tab = "grid"
	}
	fetchLimit := int32(limit + 1)

	switch tab {
	case "grid", "draft":
		if tab == "draft" && targetID != viewerID {
			return nil, nil, apperr.Forbidden(constants.ErrCodeForbidden, "Draft hanya dapat dilihat oleh pemilik akun")
		}
		status := sqlc.PostStatusPublished
		if tab == "draft" {
			status = sqlc.PostStatusDraft
		}
		rows, err := s.q.GetUserGridPosts(ctx, sqlc.GetUserGridPostsParams{
			Limit:               fetchLimit,
			TargetID:            targetID,
			PostStatus:          status,
			IncludeCloseFriends: includeCF,
			CursorTime:          db.ToPGTimestamptz(cursorTime),
			CursorID:            db.ToPGUUID(cursorID),
		})
		if err != nil {
			return nil, nil, apperr.Internal(fmt.Errorf("get user grid posts: %w", err))
		}
		return s.buildTilePage(rows, limit, func(r sqlc.GetUserGridPostsRow) (uuid.UUID, string, int64, int32, int32, time.Time) {
			return r.ID, r.ThumbnailKey, r.MediaCount, r.LikesCount, r.CommentsCount, r.CreatedAt
		})
	case "tagged":
		rows, err := s.q.GetUserTaggedPosts(ctx, sqlc.GetUserTaggedPostsParams{
			Limit:      fetchLimit,
			TargetID:   targetID,
			ViewerID:   viewerID,
			CursorTime: db.ToPGTimestamptz(cursorTime),
			CursorID:   db.ToPGUUID(cursorID),
		})
		if err != nil {
			return nil, nil, apperr.Internal(fmt.Errorf("get tagged posts: %w", err))
		}
		return s.buildTilePage(rows, limit, func(r sqlc.GetUserTaggedPostsRow) (uuid.UUID, string, int64, int32, int32, time.Time) {
			return r.ID, r.ThumbnailKey, r.MediaCount, r.LikesCount, r.CommentsCount, r.SortTime
		})
	case "repost":
		rows, err := s.q.GetUserRepostedPosts(ctx, sqlc.GetUserRepostedPostsParams{
			Limit:      fetchLimit,
			TargetID:   targetID,
			ViewerID:   viewerID,
			CursorTime: db.ToPGTimestamptz(cursorTime),
			CursorID:   db.ToPGUUID(cursorID),
		})
		if err != nil {
			return nil, nil, apperr.Internal(fmt.Errorf("get reposted posts: %w", err))
		}
		return s.buildTilePage(rows, limit, func(r sqlc.GetUserRepostedPostsRow) (uuid.UUID, string, int64, int32, int32, time.Time) {
			return r.ID, r.ThumbnailKey, r.MediaCount, r.LikesCount, r.CommentsCount, r.SortTime
		})
	case "reels":
		// shortcut: reels module and query added in Fase 3.1.
		return []ProfilePostTile{}, &response.CursorMeta{HasMore: false, Limit: limit}, nil
	default:
		return nil, nil, apperr.Validation("Parameter tab tidak valid", map[string][]string{
			"tab": {"Pilihan tab: grid, reels, repost, tagged, draft"},
		})
	}
}

// ListSaved returns the authenticated user's saved posts collection.
func (s *Service) ListSaved(ctx context.Context, userID uuid.UUID, cursor string, limit int) ([]ProfilePostTile, *response.CursorMeta, error) {
	cursorTime, cursorID, err := pagination.Decode(cursor)
	if err != nil {
		return nil, nil, err
	}

	rows, err := s.q.GetUserSavedPosts(ctx, sqlc.GetUserSavedPostsParams{
		Limit:      int32(limit + 1),
		ViewerID:   userID,
		CursorTime: db.ToPGTimestamptz(cursorTime),
		CursorID:   db.ToPGUUID(cursorID),
	})
	if err != nil {
		return nil, nil, apperr.Internal(fmt.Errorf("get saved posts: %w", err))
	}

	return s.buildTilePage(rows, limit, func(r sqlc.GetUserSavedPostsRow) (uuid.UUID, string, int64, int32, int32, time.Time) {
		return r.ID, r.ThumbnailKey, r.MediaCount, r.LikesCount, r.CommentsCount, r.SortTime
	})
}

func (s *Service) buildTilePage[T any](
	rows []T,
	limit int,
	extract func(T) (id uuid.UUID, key string, mediaCount int64, likes, comments int32, sortTime time.Time),
) ([]ProfilePostTile, *response.CursorMeta, error) {
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	items := make([]ProfilePostTile, 0, len(rows))
	var nextCursor string
	for _, r := range rows {
		id, key, mediaCount, likes, comments, sortTime := extract(r)
		kind := "photo"
		if mediaCount > 1 {
			kind = "carousel"
		}
		items = append(items, ProfilePostTile{
			ID:            id,
			TileKind:      kind,
			ThumbnailURL:  s.urls.PublicURL(key),
			LikesCount:    likes,
			CommentsCount: comments,
			CreatedAt:     sortTime,
		})
		nextCursor = pagination.Encode(sortTime, id)
	}

	meta := &response.CursorMeta{HasMore: hasMore, Limit: limit}
	if hasMore {
		meta.NextCursor = nextCursor
	}
	return items, meta, nil
}
