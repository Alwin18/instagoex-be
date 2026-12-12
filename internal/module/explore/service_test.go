package explore

import (
	"context"
	"testing"
	"time"

	"insta-go/internal/shared/db/sqlc"

	"github.com/google/uuid"
)

type stubURLs struct{}

func (s *stubURLs) PublicURL(k string) string { return "https://cdn.insta-go.id/" + k }

type stubExploreQuerier struct {
	sqlc.Querier
	exploreArg sqlc.GetExplorePostsParams
	tagQuery   string
}

func (q *stubExploreQuerier) GetExplorePosts(_ context.Context, arg sqlc.GetExplorePostsParams) ([]sqlc.GetExplorePostsRow, error) {
	q.exploreArg = arg
	return []sqlc.GetExplorePostsRow{
		{ID: uuid.New(), CreatedAt: time.Now(), ThumbnailKey: "raw/a.jpg", MediaCount: 2},
	}, nil
}
func (q *stubExploreQuerier) SearchUsers(context.Context, sqlc.SearchUsersParams) ([]sqlc.SearchUsersRow, error) {
	return []sqlc.SearchUsersRow{{ID: uuid.New(), Username: "raka.motret", FullName: "Raka"}}, nil
}
func (q *stubExploreQuerier) SearchHashtags(_ context.Context, arg sqlc.SearchHashtagsParams) ([]sqlc.Hashtag, error) {
	q.tagQuery = arg.Q
	return []sqlc.Hashtag{{Tag: "kopipagi", PostsCount: 12}}, nil
}
func (q *stubExploreQuerier) SearchPosts(context.Context, sqlc.SearchPostsParams) ([]sqlc.SearchPostsRow, error) {
	return nil, nil
}

func TestExploreCategoryAndSearch(t *testing.T) {
	q := &stubExploreQuerier{}
	svc := NewService(q, &stubURLs{})
	uid := uuid.New()

	if _, _, err := svc.Explore(context.Background(), uid, "invalid_cat", "", 24); err == nil {
		t.Fatal("expected validation error for invalid category")
	}

	tiles, _, err := svc.Explore(context.Background(), uid, "kuliner", "", 24)
	if err != nil || len(tiles) != 1 || tiles[0].TileKind != "carousel" {
		t.Fatalf("expected 1 carousel tile, got err=%v tiles=%+v", err, tiles)
	}
	if q.exploreArg.Category == nil || *q.exploreArg.Category != sqlc.ExploreCategoryKuliner {
		t.Fatalf("expected kuliner filter passed to SQLC, got %+v", q.exploreArg.Category)
	}

	// Empty search skips DB queries and returns initialized empty slices.
	emptyRes, _, err := svc.Search(context.Background(), uid, "   ", "all", "", 20)
	if err != nil || len(emptyRes.Users) != 0 || emptyRes.Tags == nil {
		t.Fatalf("expected empty non-nil search response, got err=%v res=%+v", err, emptyRes)
	}

	// Search strips leading # on hashtag queries.
	res, _, err := svc.Search(context.Background(), uid, "#kopi", "tags", "", 20)
	if err != nil || q.tagQuery != "kopi" || len(res.Tags) != 1 {
		t.Fatalf("expected stripped # tag query, got err=%v q=%q", err, q.tagQuery)
	}
}
