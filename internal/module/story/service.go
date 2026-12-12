package story

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"insta-go/internal/shared/constants"
	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"
	apperr "insta-go/internal/shared/errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type URLResolver interface {
	PublicURL(objectKey string) string
}

type storedPollOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Service struct {
	q        sqlc.Querier
	txRunner db.TxRunner
	urls     URLResolver
	now      func() time.Time
}

func NewService(q sqlc.Querier, txRunner db.TxRunner, urls URLResolver) *Service {
	return &Service{q: q, txRunner: txRunner, urls: urls, now: time.Now}
}

func (s *Service) resolvePtr(key string) *string {
	if key == "" {
		return nil
	}
	u := s.urls.PublicURL(key)
	return &u
}

func (s *Service) Feed(ctx context.Context, viewerID uuid.UUID) ([]StoryFeedUser, error) {
	rows, err := s.q.GetStoriesFeed(ctx, viewerID)
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("get stories feed: %w", err))
	}

	out := make([]StoryFeedUser, 0, len(rows))
	for _, r := range rows {
		out = append(out, StoryFeedUser{
			UserID:        r.UserID,
			Username:      r.Username,
			AvatarURL:     s.resolvePtr(r.AvatarKey),
			HasUnseen:     r.HasUnseen,
			IsCloseFriend: r.IsCloseFriend,
			LatestAt:      r.LatestAt,
		})
	}
	return out, nil
}

func (s *Service) GetUserStories(ctx context.Context, viewerID uuid.UUID, targetUsername string) ([]StorySegmentResponse, error) {
	target, err := s.q.GetUserByUsername(ctx, strings.TrimSpace(targetUsername))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("Pengguna tidak ditemukan")
		}
		return nil, apperr.Internal(fmt.Errorf("find story author: %w", err))
	}

	if err := s.ensureCanViewUser(ctx, viewerID, target.ID, target.IsPrivate); err != nil {
		return nil, err
	}

	rows, err := s.q.GetUserActiveStories(ctx, sqlc.GetUserActiveStoriesParams{
		ViewerID: viewerID,
		Username: target.Username,
	})
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("get user active stories: %w", err))
	}

	raw := make([]rawSegment, 0, len(rows))
	for _, r := range rows {
		raw = append(raw, rawSegment{
			ID: r.ID, MusicTitle: r.MusicTitle, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt,
			MediaKey: r.MediaKey, MimeType: r.MimeType, IsLiked: r.IsLiked,
			PollID: r.PollID, PollQuestion: r.PollQuestion, PollOptions: r.PollOptions,
		})
	}
	return s.hydrateSegments(ctx, viewerID, raw)
}

func (s *Service) Create(ctx context.Context, authorID uuid.UUID, req CreateStoryRequest) (*StorySegmentResponse, error) {
	readyIDs, err := s.q.GetReadyOwnedMediaIDs(ctx, sqlc.GetReadyOwnedMediaIDsParams{
		OwnerID: authorID,
		Column2: []uuid.UUID{req.MediaID},
	})
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("verify story media: %w", err))
	}
	if len(readyIDs) == 0 {
		return nil, apperr.Validation("Media story belum siap atau bukan milik Anda", map[string][]string{
			"media_id": {"Media tidak valid"},
		})
	}

	asset, err := s.q.GetMediaAssetByID(ctx, req.MediaID)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	audience := sqlc.ContentAudienceAll
	if req.Audience == string(sqlc.ContentAudienceCloseFriends) {
		audience = sqlc.ContentAudienceCloseFriends
	}

	var pollJSON []byte
	var opts []storedPollOption
	if req.Poll != nil {
		opts = make([]storedPollOption, 0, len(req.Poll.Options))
		for i, label := range req.Poll.Options {
			opts = append(opts, storedPollOption{
				ID:    fmt.Sprintf("opt_%d", i+1),
				Label: strings.TrimSpace(label),
			})
		}
		pollJSON, err = json.Marshal(opts)
		if err != nil {
			return nil, apperr.Internal(err)
		}
	}

	var created sqlc.Story
	var pollRow sqlc.StoryPoll
	err = s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		var err error
		created, err = q.CreateStory(txCtx, sqlc.CreateStoryParams{
			AuthorID:   authorID,
			MediaID:    req.MediaID,
			MusicTitle: strings.TrimSpace(req.MusicTitle),
			Audience:   audience,
		})
		if err != nil {
			return apperr.Internal(fmt.Errorf("create story: %w", err))
		}
		if req.Poll != nil {
			pollRow, err = q.CreateStoryPoll(txCtx, sqlc.CreateStoryPollParams{
				StoryID:  created.ID,
				Question: strings.TrimSpace(req.Poll.Question),
				Options:  pollJSON,
			})
			if err != nil {
				return apperr.Internal(fmt.Errorf("create story poll: %w", err))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	key := asset.RawKey
	if asset.ProcessedKey != nil && *asset.ProcessedKey != "" {
		key = *asset.ProcessedKey
	}

	res := &StorySegmentResponse{
		ID:         created.ID,
		MediaURL:   s.urls.PublicURL(key),
		MediaType:  mediaTypeFromMime(asset.MimeType),
		MusicTitle: created.MusicTitle,
		CreatedAt:  created.CreatedAt,
		ExpiresAt:  created.ExpiresAt,
	}
	if req.Poll != nil {
		pollOpts := make([]PollOptionResponse, 0, len(opts))
		for _, o := range opts {
			pollOpts = append(pollOpts, PollOptionResponse{ID: o.ID, Label: o.Label})
		}
		res.Poll = &StoryPollResponse{
			ID:       pollRow.ID,
			Question: pollRow.Question,
			Options:  pollOpts,
		}
	}
	return res, nil
}

func (s *Service) MarkViewed(ctx context.Context, viewerID, storyID uuid.UUID) error {
	if _, err := s.ensureAccessibleActiveStory(ctx, viewerID, storyID); err != nil {
		return err
	}
	if err := s.q.UpsertStoryView(ctx, sqlc.UpsertStoryViewParams{StoryID: storyID, ViewerID: viewerID}); err != nil {
		return apperr.Internal(fmt.Errorf("mark story viewed: %w", err))
	}
	return nil
}

func (s *Service) SetLike(ctx context.Context, viewerID, storyID uuid.UUID, liked bool) error {
	if _, err := s.ensureAccessibleActiveStory(ctx, viewerID, storyID); err != nil {
		return err
	}
	if err := s.q.SetStoryLike(ctx, sqlc.SetStoryLikeParams{
		StoryID:  storyID,
		ViewerID: viewerID,
		Liked:    liked,
	}); err != nil {
		return apperr.Internal(fmt.Errorf("set story like: %w", err))
	}
	return nil
}

func (s *Service) VotePoll(ctx context.Context, viewerID, storyID uuid.UUID, optionID string) (*StoryPollResponse, error) {
	if _, err := s.ensureAccessibleActiveStory(ctx, viewerID, storyID); err != nil {
		return nil, err
	}

	poll, err := s.q.GetStoryPollByStoryID(ctx, storyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("Polling tidak ditemukan pada story ini")
		}
		return nil, apperr.Internal(err)
	}

	var opts []storedPollOption
	if err := json.Unmarshal(poll.Options, &opts); err != nil {
		return nil, apperr.Internal(fmt.Errorf("decode poll options: %w", err))
	}

	validOpt := false
	for _, o := range opts {
		if o.ID == optionID {
			validOpt = true
			break
		}
	}
	if !validOpt {
		return nil, apperr.Validation("Opsi polling tidak valid", map[string][]string{
			"option_id": {"Opsi tidak ditemukan"},
		})
	}

	if err := s.q.UpsertStoryPollVote(ctx, sqlc.UpsertStoryPollVoteParams{
		PollID:   poll.ID,
		UserID:   viewerID,
		OptionID: optionID,
	}); err != nil {
		return nil, apperr.Internal(fmt.Errorf("save poll vote: %w", err))
	}

	return s.buildPollResponse(ctx, poll.ID, poll.Question, opts, &optionID)
}

func (s *Service) Reply(ctx context.Context, senderID, storyID uuid.UUID, content string) error {
	storyRow, err := s.ensureAccessibleActiveStory(ctx, senderID, storyID)
	if err != nil {
		return err
	}
	if storyRow.AuthorID == senderID {
		return apperr.Validation("Tidak dapat membalas story sendiri ke DM", nil)
	}

	body := strings.TrimSpace(content)
	if body == "" {
		return apperr.Validation("Pesan balasan wajib diisi", nil)
	}

	pair := db.OrderedUUIDPair(senderID, storyRow.AuthorID)
	pairKey := pair[0].String() + ":" + pair[1].String()
	now := s.now().UTC()

	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		convID, err := q.UpsertDirectConversation(txCtx, &pairKey)
		if err != nil {
			return apperr.Internal(fmt.Errorf("upsert direct conversation: %w", err))
		}

		recipientFollowsSender, err := q.IsFollowing(txCtx, sqlc.IsFollowingParams{
			FollowerID:  storyRow.AuthorID,
			FollowingID: senderID,
		})
		if err != nil {
			return apperr.Internal(err)
		}
		recipientBucket := sqlc.ConversationBucketRequests
		if recipientFollowsSender {
			recipientBucket = sqlc.ConversationBucketPrimary
		}

		if err := q.UpsertConversationParticipant(txCtx, sqlc.UpsertConversationParticipantParams{
			ConversationID: convID, UserID: senderID, Bucket: sqlc.ConversationBucketPrimary,
		}); err != nil {
			return apperr.Internal(err)
		}
		if err := q.UpsertConversationParticipant(txCtx, sqlc.UpsertConversationParticipantParams{
			ConversationID: convID, UserID: storyRow.AuthorID, Bucket: recipientBucket,
		}); err != nil {
			return apperr.Internal(err)
		}

		msg, err := q.CreateMessage(txCtx, sqlc.CreateMessageParams{
			ConversationID: convID,
			SenderID:       senderID,
			MsgType:        sqlc.MessageTypeStoryReply,
			Body:           body,
			StoryID:        db.ToPGUUIDVal(storyID),
		})
		if err != nil {
			return apperr.Internal(fmt.Errorf("create story reply message: %w", err))
		}

		ts := pgtype.Timestamptz{Time: now, Valid: true}
		if err := q.UpdateConversationLastMessage(txCtx, sqlc.UpdateConversationLastMessageParams{
			ID:            convID,
			LastMessageID: db.ToPGUUIDVal(msg.ID),
			LastMessageAt: ts,
		}); err != nil {
			return apperr.Internal(err)
		}
		if err := q.UpdateParticipantOnNewMessage(txCtx, sqlc.UpdateParticipantOnNewMessageParams{
			ConversationID: convID, UserID: senderID, LastMessageAt: ts, UnreadDelta: 0,
		}); err != nil {
			return apperr.Internal(err)
		}
		if err := q.UpdateParticipantOnNewMessage(txCtx, sqlc.UpdateParticipantOnNewMessageParams{
			ConversationID: convID, UserID: storyRow.AuthorID, LastMessageAt: ts, UnreadDelta: 1,
		}); err != nil {
			return apperr.Internal(err)
		}
		return nil
	})
}

func (s *Service) ListHighlights(ctx context.Context, viewerID uuid.UUID, targetUsername string, isSelf bool) ([]HighlightSummary, error) {
	targetID := viewerID
	if !isSelf {
		target, err := s.q.GetUserByUsername(ctx, strings.TrimSpace(targetUsername))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.NotFound("Pengguna tidak ditemukan")
			}
			return nil, apperr.Internal(err)
		}
		if err := s.ensureCanViewUser(ctx, viewerID, target.ID, target.IsPrivate); err != nil {
			return nil, err
		}
		targetID = target.ID
	}

	rows, err := s.q.GetUserHighlights(ctx, targetID)
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("list highlights: %w", err))
	}

	out := make([]HighlightSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, HighlightSummary{
			ID:           r.ID,
			Title:        r.Title,
			CoverURL:     s.resolvePtr(r.CoverKey),
			StoriesCount: r.StoriesCount,
		})
	}
	return out, nil
}

func (s *Service) GetHighlightStories(ctx context.Context, viewerID, highlightID uuid.UUID) ([]StorySegmentResponse, error) {
	hl, err := s.q.GetHighlightByID(ctx, highlightID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("Sorotan tidak ditemukan")
		}
		return nil, apperr.Internal(err)
	}

	owner, err := s.q.GetUserByID(ctx, hl.UserID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if err := s.ensureCanViewUser(ctx, viewerID, owner.ID, owner.IsPrivate); err != nil {
		return nil, err
	}

	rows, err := s.q.GetHighlightStories(ctx, sqlc.GetHighlightStoriesParams{
		ViewerID:    viewerID,
		HighlightID: highlightID,
	})
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("get highlight stories: %w", err))
	}

	raw := make([]rawSegment, 0, len(rows))
	for _, r := range rows {
		raw = append(raw, rawSegment{
			ID: r.ID, MusicTitle: r.MusicTitle, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt,
			MediaKey: r.MediaKey, MimeType: r.MimeType, IsLiked: r.IsLiked,
			PollID: r.PollID, PollQuestion: r.PollQuestion, PollOptions: r.PollOptions,
		})
	}
	return s.hydrateSegments(ctx, viewerID, raw)
}

func (s *Service) CreateHighlight(ctx context.Context, ownerID uuid.UUID, req CreateHighlightRequest) (*HighlightSummary, error) {
	ownedStories, err := s.q.GetOwnedStoryIDs(ctx, sqlc.GetOwnedStoryIDsParams{
		AuthorID: ownerID,
		Column2:  req.StoryIDs,
	})
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if len(ownedStories) != len(req.StoryIDs) {
		return nil, apperr.Validation("Sebagian story tidak ditemukan atau bukan milik Anda", nil)
	}

	if req.CoverMediaID != nil {
		ready, err := s.q.GetReadyOwnedMediaIDs(ctx, sqlc.GetReadyOwnedMediaIDsParams{
			OwnerID: ownerID,
			Column2: []uuid.UUID{*req.CoverMediaID},
		})
		if err != nil {
			return nil, apperr.Internal(err)
		}
		if len(ready) == 0 {
			return nil, apperr.Validation("Media cover belum siap atau bukan milik Anda", nil)
		}
	}

	var hl sqlc.Highlight
	err = s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		var err error
		hl, err = q.CreateHighlight(txCtx, sqlc.CreateHighlightParams{
			UserID:       ownerID,
			Title:        strings.TrimSpace(req.Title),
			CoverMediaID: db.ToPGUUID(req.CoverMediaID),
			SortOrder:    0,
		})
		if err != nil {
			return apperr.Internal(fmt.Errorf("create highlight: %w", err))
		}
		for i, sid := range req.StoryIDs {
			if err := q.InsertHighlightStory(txCtx, sqlc.InsertHighlightStoryParams{
				HighlightID: hl.ID,
				StoryID:     sid,
				SortOrder:   int16(i),
			}); err != nil {
				return apperr.Internal(fmt.Errorf("insert highlight story: %w", err))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &HighlightSummary{
		ID:           hl.ID,
		Title:        hl.Title,
		StoriesCount: int64(len(req.StoryIDs)),
	}, nil
}

func (s *Service) ensureCanViewUser(ctx context.Context, viewerID, targetID uuid.UUID, isPrivate bool) error {
	if viewerID == targetID {
		return nil
	}
	blocked, err := s.q.HasBlockBetween(ctx, sqlc.HasBlockBetweenParams{BlockerID: viewerID, BlockedID: targetID})
	if err != nil {
		return apperr.Internal(err)
	}
	if blocked {
		return apperr.Forbidden(constants.ErrCodeUserBlocked, "Pengguna ini tidak dapat diakses")
	}
	if isPrivate {
		following, err := s.q.IsFollowing(ctx, sqlc.IsFollowingParams{FollowerID: viewerID, FollowingID: targetID})
		if err != nil {
			return apperr.Internal(err)
		}
		if !following {
			return apperr.Forbidden(constants.ErrCodeAccountPrivate, "Akun ini bersifat privat")
		}
	}
	return nil
}

func (s *Service) ensureAccessibleActiveStory(ctx context.Context, viewerID, storyID uuid.UUID) (sqlc.Story, error) {
	st, err := s.q.GetStoryByID(ctx, storyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Story{}, apperr.NotFound("Story tidak ditemukan")
		}
		return sqlc.Story{}, apperr.Internal(err)
	}
	if st.Archived || !st.ExpiresAt.After(s.now().UTC()) {
		return sqlc.Story{}, apperr.NotFound("Story sudah kedaluwarsa")
	}
	if st.AuthorID == viewerID {
		return st, nil
	}

	author, err := s.q.GetUserByID(ctx, st.AuthorID)
	if err != nil {
		return sqlc.Story{}, apperr.Internal(err)
	}
	if err := s.ensureCanViewUser(ctx, viewerID, author.ID, author.IsPrivate); err != nil {
		return sqlc.Story{}, err
	}
	if st.Audience == sqlc.ContentAudienceCloseFriends {
		prof, err := s.q.GetUserProfileOther(ctx, sqlc.GetUserProfileOtherParams{
			FollowerID: viewerID,
			Lower:      author.Username,
		})
		if err != nil {
			return sqlc.Story{}, apperr.Internal(err)
		}
		if !prof.IsCloseFriend {
			return sqlc.Story{}, apperr.Forbidden(constants.ErrCodeForbidden, "Story khusus Teman Dekat")
		}
	}
	return st, nil
}

type rawSegment struct {
	ID           uuid.UUID
	MusicTitle   string
	CreatedAt    time.Time
	ExpiresAt    time.Time
	MediaKey     string
	MimeType     string
	IsLiked      bool
	PollID       pgtype.UUID
	PollQuestion *string
	PollOptions  []byte
}

func (s *Service) hydrateSegments(ctx context.Context, viewerID uuid.UUID, rows []rawSegment) ([]StorySegmentResponse, error) {
	var pollIDs []uuid.UUID
	for _, r := range rows {
		if r.PollID.Valid {
			pollIDs = append(pollIDs, uuid.UUID(r.PollID.Bytes))
		}
	}

	votedMap := make(map[uuid.UUID]string, len(pollIDs))
	if len(pollIDs) > 0 {
		votes, err := s.q.GetUserPollVotesBatch(ctx, sqlc.GetUserPollVotesBatchParams{
			UserID:  viewerID,
			Column2: pollIDs,
		})
		if err != nil {
			return nil, apperr.Internal(err)
		}
		for _, v := range votes {
			votedMap[v.PollID] = v.OptionID
		}
	}

	out := make([]StorySegmentResponse, 0, len(rows))
	for _, r := range rows {
		seg := StorySegmentResponse{
			ID:         r.ID,
			MediaURL:   s.urls.PublicURL(r.MediaKey),
			MediaType:  mediaTypeFromMime(r.MimeType),
			MusicTitle: r.MusicTitle,
			CreatedAt:  r.CreatedAt,
			ExpiresAt:  r.ExpiresAt,
			IsLiked:    r.IsLiked,
		}
		if r.PollID.Valid && r.PollQuestion != nil && len(r.PollOptions) > 0 {
			var opts []storedPollOption
			if err := json.Unmarshal(r.PollOptions, &opts); err == nil {
				pid := uuid.UUID(r.PollID.Bytes)
				var votedPtr *string
				if opt, ok := votedMap[pid]; ok {
					votedPtr = &opt
				}
				pollRes, err := s.buildPollResponse(ctx, pid, *r.PollQuestion, opts, votedPtr)
				if err != nil {
					return nil, err
				}
				seg.Poll = pollRes
			}
		}
		out = append(out, seg)
	}
	return out, nil
}

func (s *Service) buildPollResponse(ctx context.Context, pollID uuid.UUID, question string, opts []storedPollOption, userVoted *string) (*StoryPollResponse, error) {
	tallies, err := s.q.CountPollVotesByOption(ctx, pollID)
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("count poll votes: %w", err))
	}
	counts := make(map[string]int64, len(tallies))
	for _, t := range tallies {
		counts[t.OptionID] = t.VotesCount
	}

	resOpts := make([]PollOptionResponse, 0, len(opts))
	for _, o := range opts {
		resOpts = append(resOpts, PollOptionResponse{
			ID:         o.ID,
			Label:      o.Label,
			VotesCount: counts[o.ID],
		})
	}
	return &StoryPollResponse{
		ID:                pollID,
		Question:          question,
		Options:           resOpts,
		UserVotedOptionID: userVoted,
	}, nil
}

func mediaTypeFromMime(mime string) string {
	if strings.HasPrefix(mime, "video/") {
		return "video"
	}
	return "image"
}
