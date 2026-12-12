package chat

import (
	"context"
	"testing"

	"insta-go/internal/shared/db/sqlc"

	"github.com/google/uuid"
)

type stubTx struct{}

func (s *stubTx) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubURLs struct{}

func (s *stubURLs) PublicURL(k string) string { return "https://cdn.insta-go.id/" + k }

type stubWS struct {
	events []string
}

func (w *stubWS) PublishUsers(_ context.Context, _ []uuid.UUID, event string, _ any) {
	w.events = append(w.events, event)
}
func (w *stubWS) PublishRoom(_ context.Context, _, event string, _ any) {
	w.events = append(w.events, event)
}

type stubChatQuerier struct {
	sqlc.Querier
	isParticipant bool
	participants  []uuid.UUID
	deleteReact   int64
}

func (q *stubChatQuerier) IsConversationParticipant(context.Context, sqlc.IsConversationParticipantParams) (bool, error) {
	return q.isParticipant, nil
}
func (q *stubChatQuerier) GetConversationParticipantIDs(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return q.participants, nil
}
func (q *stubChatQuerier) CreateMessage(_ context.Context, arg sqlc.CreateMessageParams) (sqlc.Message, error) {
	return sqlc.Message{ID: uuid.New(), ConversationID: arg.ConversationID, SenderID: arg.SenderID, MsgType: arg.MsgType, Body: arg.Body}, nil
}
func (q *stubChatQuerier) UpdateConversationLastMessage(context.Context, sqlc.UpdateConversationLastMessageParams) error {
	return nil
}
func (q *stubChatQuerier) UpdateParticipantOnNewMessage(context.Context, sqlc.UpdateParticipantOnNewMessageParams) error {
	return nil
}
func (q *stubChatQuerier) GetMessageByID(_ context.Context, id uuid.UUID) (sqlc.Message, error) {
	return sqlc.Message{ID: id, ConversationID: uuid.New()}, nil
}
func (q *stubChatQuerier) DeleteMessageReaction(context.Context, sqlc.DeleteMessageReactionParams) (int64, error) {
	return q.deleteReact, nil
}
func (q *stubChatQuerier) UpsertMessageReaction(context.Context, sqlc.UpsertMessageReactionParams) error {
	return nil
}

func TestSendMessageAndToggleReactionBroadcast(t *testing.T) {
	sender := uuid.New()
	peer := uuid.New()
	convID := uuid.New()
	ws := &stubWS{}

	q := &stubChatQuerier{
		isParticipant: true,
		participants:  []uuid.UUID{sender, peer},
	}
	svc := NewService(q, &stubTx{}, &stubURLs{}, nil, ws)

	// Reject photo message without media_id
	if _, err := svc.SendMessage(context.Background(), sender, convID, SendMessageRequest{MsgType: "photo"}); err == nil {
		t.Fatal("expected validation error for photo without media_id")
	}

	msg, err := svc.SendMessage(context.Background(), sender, convID, SendMessageRequest{MsgType: "text", Body: "Halo!"})
	if err != nil || msg.Body != "Halo!" {
		t.Fatalf("unexpected send message error: %v", err)
	}
	if len(ws.events) != 1 || ws.events[0] != "message.new" {
		t.Fatalf("expected message.new broadcast, got %v", ws.events)
	}

	// Toggle reaction: first call sets, second removes.
	action1, err := svc.ToggleReaction(context.Background(), peer, msg.ID, "❤️")
	if err != nil || action1 != "set" {
		t.Fatalf("expected reaction set, got %q err=%v", action1, err)
	}
	q.deleteReact = 1
	action2, err := svc.ToggleReaction(context.Background(), peer, msg.ID, "❤️")
	if err != nil || action2 != "removed" {
		t.Fatalf("expected reaction removed, got %q err=%v", action2, err)
	}
}
