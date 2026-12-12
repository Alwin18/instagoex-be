package chat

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
	"insta-go/internal/shared/ws"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/redis/go-redis/v9"
)

type URLResolver interface {
	PublicURL(objectKey string) string
}

type Service struct {
	q        sqlc.Querier
	txRunner db.TxRunner
	urls     URLResolver
	rdb      *redis.Client
	ws       EventBroadcaster
	now      func() time.Time
}

func NewService(q sqlc.Querier, txRunner db.TxRunner, urls URLResolver, rdb *redis.Client, ws EventBroadcaster) *Service {
	return &Service{
		q:        q,
		txRunner: txRunner,
		urls:     urls,
		rdb:      rdb,
		ws:       ws,
		now:      time.Now,
	}
}

func (s *Service) resolvePtr(key string) *string {
	if key == "" {
		return nil
	}
	u := s.urls.PublicURL(key)
	return &u
}

func (s *Service) ListNotes(ctx context.Context, viewerID uuid.UUID) ([]NoteResponse, error) {
	rows, err := s.q.GetFriendsNotes(ctx, viewerID)
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("list notes: %w", err))
	}
	out := make([]NoteResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, NoteResponse{
			UserID:     r.UserID,
			Username:   r.Username,
			AvatarURL:  s.resolvePtr(r.AvatarKey),
			Content:    r.Content,
			MusicTitle: r.MusicTitle,
			ExpiresAt:  r.ExpiresAt,
		})
	}
	return out, nil
}

func (s *Service) UpsertMyNote(ctx context.Context, userID uuid.UUID, req UpsertNoteRequest) (*NoteResponse, error) {
	userRow, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	note, err := s.q.UpsertNote(ctx, sqlc.UpsertNoteParams{
		UserID:     userID,
		Content:    strings.TrimSpace(req.Content),
		MusicTitle: strings.TrimSpace(req.MusicTitle),
	})
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("upsert note: %w", err))
	}
	return &NoteResponse{
		UserID:     note.UserID,
		Username:   userRow.Username,
		Content:    note.Content,
		MusicTitle: note.MusicTitle,
		ExpiresAt:  note.ExpiresAt,
	}, nil
}

func (s *Service) DeleteMyNote(ctx context.Context, userID uuid.UUID) error {
	if err := s.q.DeleteMyNote(ctx, userID); err != nil {
		return apperr.Internal(fmt.Errorf("delete note: %w", err))
	}
	return nil
}

func (s *Service) ListConversations(ctx context.Context, viewerID uuid.UUID, tab, query, cursor string, limit int) ([]ConversationResponse, *response.CursorMeta, error) {
	if tab == "" {
		tab = "primary"
	}
	if tab != "primary" && tab != "general" && tab != "requests" {
		return nil, nil, apperr.Validation("Parameter tab tidak valid (primary|general|requests)", nil)
	}

	cursorTime, cursorID, err := pagination.Decode(cursor)
	if err != nil {
		return nil, nil, err
	}

	rows, err := s.q.GetConversationsInbox(ctx, sqlc.GetConversationsInboxParams{
		Limit:      int32(limit + 1),
		ViewerID:   viewerID,
		Bucket:     sqlc.ConversationBucket(tab),
		Q:          strings.TrimSpace(query),
		CursorTime: db.ToPGTimestamptz(cursorTime),
		CursorID:   db.ToPGUUID(cursorID),
	})
	if err != nil {
		return nil, nil, apperr.Internal(fmt.Errorf("list conversations: %w", err))
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	onlineMap := make(map[uuid.UUID]bool, len(rows))
	if s.rdb != nil && len(rows) > 0 {
		keys := make([]string, len(rows))
		for i, r := range rows {
			keys[i] = ws.PresenceKey(r.PeerID)
		}
		if vals, err := s.rdb.MGet(ctx, keys...).Result(); err == nil {
			for i, v := range vals {
				onlineMap[rows[i].PeerID] = v != nil
			}
		}
	}

	items := make([]ConversationResponse, 0, len(rows))
	var nextCursor string
	for _, r := range rows {
		var lastAt time.Time
		if r.LastMessageAt.Valid {
			lastAt = r.LastMessageAt.Time
		}
		items = append(items, ConversationResponse{
			ID: r.ID,
			Peer: ConversationPeer{
				ID:             r.PeerID,
				Username:       r.PeerUsername,
				FullName:       r.PeerFullName,
				AvatarURL:      s.resolvePtr(r.PeerAvatarKey),
				IsOnline:       onlineMap[r.PeerID],
				HasActiveStory: r.PeerHasActiveStory,
			},
			LastMessagePreview: previewForMessage(r.LastMsgType, r.LastMsgBody),
			LastMessageAt:      lastAt,
			UnreadCount:        r.UnreadCount,
			Bucket:             string(r.Bucket),
		})
		nextCursor = pagination.Encode(lastAt, r.ID)
	}

	meta := &response.CursorMeta{HasMore: hasMore, Limit: limit}
	if hasMore {
		meta.NextCursor = nextCursor
	}
	return items, meta, nil
}

func (s *Service) OpenDirectConversation(ctx context.Context, senderID, recipientID uuid.UUID) (uuid.UUID, error) {
	if senderID == recipientID {
		return uuid.Nil, apperr.Validation("Tidak dapat membuat ruang chat dengan diri sendiri", nil)
	}
	blocked, err := s.q.HasBlockBetween(ctx, sqlc.HasBlockBetweenParams{BlockerID: senderID, BlockedID: recipientID})
	if err != nil {
		return uuid.Nil, apperr.Internal(err)
	}
	if blocked {
		return uuid.Nil, apperr.Forbidden(constants.ErrCodeUserBlocked, "Tidak dapat mengirim pesan ke pengguna ini")
	}

	pair := db.OrderedUUIDPair(senderID, recipientID)
	pairKey := pair[0].String() + ":" + pair[1].String()

	var convID uuid.UUID
	err = s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		var err error
		convID, err = q.UpsertDirectConversation(txCtx, &pairKey)
		if err != nil {
			return apperr.Internal(fmt.Errorf("upsert direct conversation: %w", err))
		}
		recipientFollows, err := q.IsFollowing(txCtx, sqlc.IsFollowingParams{FollowerID: recipientID, FollowingID: senderID})
		if err != nil {
			return apperr.Internal(err)
		}
		recBucket := sqlc.ConversationBucketRequests
		if recipientFollows {
			recBucket = sqlc.ConversationBucketPrimary
		}
		if err := q.UpsertConversationParticipant(txCtx, sqlc.UpsertConversationParticipantParams{
			ConversationID: convID, UserID: senderID, Bucket: sqlc.ConversationBucketPrimary,
		}); err != nil {
			return apperr.Internal(err)
		}
		if err := q.UpsertConversationParticipant(txCtx, sqlc.UpsertConversationParticipantParams{
			ConversationID: convID, UserID: recipientID, Bucket: recBucket,
		}); err != nil {
			return apperr.Internal(err)
		}
		return nil
	})
	return convID, err
}

func (s *Service) ListMessages(ctx context.Context, viewerID, convID uuid.UUID, cursor string, limit int) ([]MessageResponse, *response.CursorMeta, error) {
	ok, err := s.q.IsConversationParticipant(ctx, sqlc.IsConversationParticipantParams{
		ConversationID: convID, UserID: viewerID,
	})
	if err != nil {
		return nil, nil, apperr.Internal(err)
	}
	if !ok {
		return nil, nil, apperr.Forbidden(constants.ErrCodeForbidden, "Anda bukan anggota percakapan ini")
	}

	cursorTime, cursorID, err := pagination.Decode(cursor)
	if err != nil {
		return nil, nil, err
	}

	rows, err := s.q.GetConversationMessages(ctx, sqlc.GetConversationMessagesParams{
		Limit:          int32(limit + 1),
		ConversationID: convID,
		CursorTime:     db.ToPGTimestamptz(cursorTime),
		CursorID:       db.ToPGUUID(cursorID),
	})
	if err != nil {
		return nil, nil, apperr.Internal(fmt.Errorf("list messages: %w", err))
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	msgIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		msgIDs = append(msgIDs, r.ID)
	}
	reactionMap := make(map[uuid.UUID][]ReactionSummary, len(msgIDs))
	if len(msgIDs) > 0 {
		reactRows, err := s.q.GetMessageReactionsBatch(ctx, sqlc.GetMessageReactionsBatchParams{
			ViewerID:   viewerID,
			MessageIds: msgIDs,
		})
		if err != nil {
			return nil, nil, apperr.Internal(err)
		}
		for _, rr := range reactRows {
			reactionMap[rr.MessageID] = append(reactionMap[rr.MessageID], ReactionSummary{
				Emoji: rr.Emoji, Count: rr.Count, UserReacted: rr.UserReacted,
			})
		}
	}

	items := make([]MessageResponse, 0, len(rows))
	var nextCursor string
	for _, r := range rows {
		reacts := reactionMap[r.ID]
		if reacts == nil {
			reacts = []ReactionSummary{}
		}
		items = append(items, MessageResponse{
			ID:           r.ID,
			SenderID:     r.SenderID,
			MsgType:      string(r.MsgType),
			Body:         r.Body,
			MediaURL:     s.resolvePtr(r.MediaKey),
			SharedPostID: db.FromPGUUID(r.SharedPostID),
			SharedReelID: db.FromPGUUID(r.SharedReelID),
			StoryID:      db.FromPGUUID(r.StoryID),
			ReplyToID:    db.FromPGUUID(r.ReplyToID),
			ReplyBody:    r.ReplyBody,
			Reactions:    reacts,
			CreatedAt:    r.CreatedAt,
		})
		nextCursor = pagination.Encode(r.CreatedAt, r.ID)
	}

	meta := &response.CursorMeta{HasMore: hasMore, Limit: limit}
	if hasMore {
		meta.NextCursor = nextCursor
	}
	return items, meta, nil
}

func (s *Service) SendMessage(ctx context.Context, senderID, convID uuid.UUID, req SendMessageRequest) (*MessageResponse, error) {
	ok, err := s.q.IsConversationParticipant(ctx, sqlc.IsConversationParticipantParams{
		ConversationID: convID, UserID: senderID,
	})
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if !ok {
		return nil, apperr.Forbidden(constants.ErrCodeForbidden, "Anda bukan anggota percakapan ini")
	}

	body := strings.TrimSpace(req.Body)
	switch sqlc.MessageType(req.MsgType) {
	case sqlc.MessageTypeText:
		if body == "" {
			return nil, apperr.Validation("Isi pesan wajib diisi", nil)
		}
	case sqlc.MessageTypePhoto, sqlc.MessageTypeVoice:
		if req.MediaID == nil {
			return nil, apperr.Validation("media_id wajib diisi untuk pesan foto/suara", nil)
		}
		ready, err := s.q.GetReadyOwnedMediaIDs(ctx, sqlc.GetReadyOwnedMediaIDsParams{
			OwnerID: senderID, Column2: []uuid.UUID{*req.MediaID},
		})
		if err != nil || len(ready) == 0 {
			return nil, apperr.Validation("Media belum siap atau bukan milik Anda", nil)
		}
	case sqlc.MessageTypePostShare:
		if req.SharedPostID == nil {
			return nil, apperr.Validation("shared_post_id wajib diisi", nil)
		}
	case sqlc.MessageTypeReelShare:
		if req.SharedReelID == nil {
			return nil, apperr.Validation("shared_reel_id wajib diisi", nil)
		}
	}

	participants, err := s.q.GetConversationParticipantIDs(ctx, convID)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	now := s.now().UTC()
	var msg sqlc.Message
	err = s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		var err error
		msg, err = q.CreateMessage(txCtx, sqlc.CreateMessageParams{
			ConversationID: convID,
			SenderID:       senderID,
			MsgType:        sqlc.MessageType(req.MsgType),
			Body:           body,
			MediaID:        db.ToPGUUID(req.MediaID),
			SharedPostID:   db.ToPGUUID(req.SharedPostID),
			SharedReelID:   db.ToPGUUID(req.SharedReelID),
			ReplyToID:      db.ToPGUUID(req.ReplyToID),
		})
		if err != nil {
			return apperr.Internal(fmt.Errorf("create message: %w", err))
		}

		ts := pgtype.Timestamptz{Time: now, Valid: true}
		if err := q.UpdateConversationLastMessage(txCtx, sqlc.UpdateConversationLastMessageParams{
			ID: convID, LastMessageID: db.ToPGUUIDVal(msg.ID), LastMessageAt: ts,
		}); err != nil {
			return apperr.Internal(err)
		}
		for _, pid := range participants {
			var delta int32
			if pid != senderID {
				delta = 1
			}
			if err := q.UpdateParticipantOnNewMessage(txCtx, sqlc.UpdateParticipantOnNewMessageParams{
				ConversationID: convID, UserID: pid, LastMessageAt: ts, UnreadDelta: delta,
			}); err != nil {
				return apperr.Internal(err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	res := &MessageResponse{
		ID:           msg.ID,
		SenderID:     msg.SenderID,
		MsgType:      string(msg.MsgType),
		Body:         msg.Body,
		SharedPostID: db.FromPGUUID(msg.SharedPostID),
		SharedReelID: db.FromPGUUID(msg.SharedReelID),
		ReplyToID:    db.FromPGUUID(msg.ReplyToID),
		Reactions:    []ReactionSummary{},
		CreatedAt:    msg.CreatedAt,
	}

	if s.ws != nil {
		s.ws.PublishUsers(ctx, participants, "message.new", map[string]any{
			"conversation_id": convID,
			"message":         res,
		})
	}
	return res, nil
}

func (s *Service) MarkRead(ctx context.Context, userID, convID uuid.UUID) error {
	if err := s.q.MarkConversationRead(ctx, sqlc.MarkConversationReadParams{
		ConversationID: convID, UserID: userID,
	}); err != nil {
		return apperr.Internal(fmt.Errorf("mark conversation read: %w", err))
	}

	if s.ws != nil {
		if participants, err := s.q.GetConversationParticipantIDs(ctx, convID); err == nil {
			s.ws.PublishUsers(ctx, participants, "message.read", map[string]any{
				"conversation_id": convID,
				"reader_id":       userID,
				"read_at":         s.now().UTC(),
			})
		}
	}
	return nil
}

func (s *Service) ToggleReaction(ctx context.Context, userID, messageID uuid.UUID, emoji string) (string, error) {
	msg, err := s.q.GetMessageByID(ctx, messageID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", apperr.NotFound("Pesan tidak ditemukan")
		}
		return "", apperr.Internal(err)
	}
	ok, err := s.q.IsConversationParticipant(ctx, sqlc.IsConversationParticipantParams{
		ConversationID: msg.ConversationID, UserID: userID,
	})
	if err != nil {
		return "", apperr.Internal(err)
	}
	if !ok {
		return "", apperr.Forbidden(constants.ErrCodeForbidden, "Anda bukan anggota percakapan ini")
	}

	deleted, err := s.q.DeleteMessageReaction(ctx, sqlc.DeleteMessageReactionParams{
		MessageID: messageID, UserID: userID, Emoji: emoji,
	})
	if err != nil {
		return "", apperr.Internal(err)
	}
	action := "removed"
	if deleted == 0 {
		if err := s.q.UpsertMessageReaction(ctx, sqlc.UpsertMessageReactionParams{
			MessageID: messageID, UserID: userID, Emoji: emoji,
		}); err != nil {
			return "", apperr.Internal(err)
		}
		action = "set"
	}

	if s.ws != nil {
		if participants, err := s.q.GetConversationParticipantIDs(ctx, msg.ConversationID); err == nil {
			s.ws.PublishUsers(ctx, participants, "message.reaction", map[string]any{
				"conversation_id": msg.ConversationID,
				"message_id":      messageID,
				"user_id":         userID,
				"emoji":           emoji,
				"action":          action,
			})
		}
	}
	return action, nil
}

func (s *Service) BatchShare(ctx context.Context, senderID uuid.UUID, req BatchShareRequest) (int, error) {
	seen := make(map[uuid.UUID]struct{}, len(req.RecipientIDs))
	sent := 0
	for _, rid := range req.RecipientIDs {
		if rid == senderID {
			continue
		}
		if _, dup := seen[rid]; dup {
			continue
		}
		seen[rid] = struct{}{}

		convID, err := s.OpenDirectConversation(ctx, senderID, rid)
		if err != nil {
			continue
		}
		msgReq := SendMessageRequest{Body: strings.TrimSpace(req.Note)}
		if req.TargetType == "post" {
			msgReq.MsgType = string(sqlc.MessageTypePostShare)
			msgReq.SharedPostID = &req.TargetID
		} else {
			msgReq.MsgType = string(sqlc.MessageTypeReelShare)
			msgReq.SharedReelID = &req.TargetID
		}
		if _, err := s.SendMessage(ctx, senderID, convID, msgReq); err == nil {
			sent++
		}
	}
	return sent, nil
}

func previewForMessage(msgType, body string) string {
	if body != "" {
		return body
	}
	switch msgType {
	case "photo":
		return "Mengirim foto"
	case "voice":
		return "Mengirim pesan suara"
	case "post_share":
		return "Membagikan postingan"
	case "reel_share":
		return "Membagikan reels"
	case "story_reply":
		return "Membalas cerita"
	default:
		return ""
	}
}
