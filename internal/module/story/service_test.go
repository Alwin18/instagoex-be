package story

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"insta-go/internal/shared/db/sqlc"
)

type stubTx struct{}

func (s *stubTx) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubURLs struct{}

func (s *stubURLs) PublicURL(k string) string { return "https://cdn.serambi.id/" + k }

type stubStoryQuerier struct {
	sqlc.Querier
	story         sqlc.Story
	poll          sqlc.StoryPoll
	savedVoteOpt  string
	createdMsg    sqlc.CreateMessageParams
	replyBucket   []sqlc.UpsertConversationParticipantParams
	authorUser    sqlc.User
	isFollowing   bool
}

func (q *stubStoryQuerier) GetStoryByID(context.Context, uuid.UUID) (sqlc.Story, error) {
	return q.story, nil
}
func (q *stubStoryQuerier) GetUserByID(context.Context, uuid.UUID) (sqlc.User, error) {
	return q.authorUser, nil
}
func (q *stubStoryQuerier) HasBlockBetween(context.Context, sqlc.HasBlockBetweenParams) (bool, error) {
	return false, nil
}
func (q *stubStoryQuerier) IsFollowing(context.Context, sqlc.IsFollowingParams) (bool, error) {
	return q.isFollowing, nil
}
func (q *stubStoryQuerier) GetStoryPollByStoryID(context.Context, uuid.UUID) (sqlc.StoryPoll, error) {
	return q.poll, nil
}
func (q *stubStoryQuerier) UpsertStoryPollVote(_ context.Context, arg sqlc.UpsertStoryPollVoteParams) error {
	q.savedVoteOpt = arg.OptionID
	return nil
}
func (q *stubStoryQuerier) CountPollVotesByOption(context.Context, uuid.UUID) ([]sqlc.CountPollVotesByOptionRow, error) {
	return []sqlc.CountPollVotesByOptionRow{{OptionID: q.savedVoteOpt, VotesCount: 1}}, nil
}
func (q *stubStoryQuerier) UpsertDirectConversation(context.Context, *string) (uuid.UUID, error) {
	return uuid.New(), nil
}
func (q *stubStoryQuerier) UpsertConversationParticipant(_ context.Context, arg sqlc.UpsertConversationParticipantParams) error {
	q.replyBucket = append(q.replyBucket, arg)
	return nil
}
func (q *stubStoryQuerier) CreateMessage(_ context.Context, arg sqlc.CreateMessageParams) (sqlc.Message, error) {
	q.createdMsg = arg
	return sqlc.Message{ID: uuid.New()}, nil
}
func (q *stubStoryQuerier) UpdateConversationLastMessage(context.Context, sqlc.UpdateConversationLastMessageParams) error {
	return nil
}
func (q *stubStoryQuerier) UpdateParticipantOnNewMessage(context.Context, sqlc.UpdateParticipantOnNewMessageParams) error {
	return nil
}

func TestVotePollAndExpiredGuard(t *testing.T) {
	author := uuid.New()
	viewer := uuid.New()
	sid := uuid.New()
	pid := uuid.New()

	optsBytes, _ := json.Marshal([]storedPollOption{
		{ID: "opt_1", Label: "Kopi Tubruk"},
		{ID: "opt_2", Label: "Kopi Susu"},
	})
	q := &stubStoryQuerier{
		story: sqlc.Story{
			ID: sid, AuthorID: author, Audience: sqlc.ContentAudienceAll,
			ExpiresAt: time.Now().Add(time.Hour),
		},
		authorUser: sqlc.User{ID: author, Username: "tari"},
		poll:       sqlc.StoryPoll{ID: pid, StoryID: sid, Question: "Pilih?", Options: optsBytes},
	}
	svc := NewService(q, &stubTx{}, &stubURLs{})

	// Reject unknown option_id
	if _, err := svc.VotePoll(context.Background(), viewer, sid, "opt_99"); err == nil {
		t.Fatal("expected validation error for unknown option_id")
	}

	res, err := svc.VotePoll(context.Background(), viewer, sid, "opt_1")
	if err != nil || res.Options[0].VotesCount != 1 {
		t.Fatalf("expected 1 vote on opt_1, got err=%v res=%+v", err, res)
	}

	// Expired story is rejected even if archived=false
	q.story.ExpiresAt = time.Now().Add(-time.Minute)
	if _, err := svc.VotePoll(context.Background(), viewer, sid, "opt_1"); err == nil {
		t.Fatal("expected not found for expired story")
	}
}

func TestReplyStoryRoutesToDM(t *testing.T) {
	author := uuid.New()
	sender := uuid.New()
	sid := uuid.New()

	q := &stubStoryQuerier{
		story:      sqlc.Story{ID: sid, AuthorID: author, Audience: sqlc.ContentAudienceAll, ExpiresAt: time.Now().Add(time.Hour)},
		authorUser: sqlc.User{ID: author, Username: "tari"},
	}
	svc := NewService(q, &stubTx{}, &stubURLs{})

	if err := svc.Reply(context.Background(), sender, sid, "Keren!"); err != nil {
		t.Fatalf("unexpected reply error: %v", err)
	}
	if q.createdMsg.MsgType != sqlc.MessageTypeStoryReply || !q.createdMsg.StoryID.Valid {
		t.Fatalf("expected story_reply message with story_id, got %+v", q.createdMsg)
	}
	if len(q.replyBucket) != 2 || q.replyBucket[1].Bucket != sqlc.ConversationBucketRequests {
		t.Fatalf("expected requests bucket when author does not follow sender, got %+v", q.replyBucket)
	}
}
