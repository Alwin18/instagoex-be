package explore

import (
	"context"
	"fmt"
	"strings"

	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"
	apperr "insta-go/internal/shared/errors"
	"insta-go/internal/shared/pagination"
	"insta-go/internal/shared/response"

	"github.com/google/uuid"
)

type URLResolver interface {
	PublicURL(objectKey string) string
}

var validCategories = map[string]sqlc.ExploreCategory{
	"fotografi":  sqlc.ExploreCategoryFotografi,
	"kuliner":    sqlc.ExploreCategoryKuliner,
	"arsitektur": sqlc.ExploreCategoryArsitektur,
	"kerajinan":  sqlc.ExploreCategoryKerajinan,
	"wisata":     sqlc.ExploreCategoryWisata,
}

type Service struct {
	q    sqlc.Querier
	urls URLResolver
}

func NewService(q sqlc.Querier, urls URLResolver) *Service {
	return &Service{q: q, urls: urls}
}

func (s *Service) resolvePtr(key string) *string {
	if key == "" {
		return nil
	}
	u := s.urls.PublicURL(key)
	return &u
}

func (s *Service) Explore(ctx context.Context, viewerID uuid.UUID, category, cursor string, limit int) ([]ExploreTile, *response.CursorMeta, error) {
	var catPtr *sqlc.ExploreCategory
	catKey := strings.ToLower(strings.TrimSpace(category))
	if catKey != "" && catKey != "all" {
		c, ok := validCategories[catKey]
		if !ok {
			return nil, nil, apperr.Validation("Kategori explore tidak valid", map[string][]string{
				"category": {"Pilihan: all, fotografi, kuliner, arsitektur, kerajinan, wisata"},
			})
		}
		catPtr = &c
	}

	cursorTime, cursorID, err := pagination.Decode(cursor)
	if err != nil {
		return nil, nil, err
	}

	rows, err := s.q.GetExplorePosts(ctx, sqlc.GetExplorePostsParams{
		Limit:      int32(limit + 1),
		ViewerID:   viewerID,
		Category:   catPtr,
		CursorTime: db.ToPGTimestamptz(cursorTime),
		CursorID:   db.ToPGUUID(cursorID),
	})
	if err != nil {
		return nil, nil, apperr.Internal(fmt.Errorf("get explore posts: %w", err))
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	items := make([]ExploreTile, 0, len(rows))
	var nextCursor string
	for _, r := range rows {
		kind := "photo"
		if r.MediaCount > 1 {
			kind = "carousel"
		}
		items = append(items, ExploreTile{
			TargetType:   "post",
			TargetID:     r.ID,
			TileKind:     kind,
			ThumbnailURL: s.urls.PublicURL(r.ThumbnailKey),
			Aspect:       "1:1",
		})
		nextCursor = pagination.Encode(r.CreatedAt, r.ID)
	}

	meta := &response.CursorMeta{HasMore: hasMore, Limit: limit}
	if hasMore {
		meta.NextCursor = nextCursor
	}
	return items, meta, nil
}

func (s *Service) Search(ctx context.Context, viewerID uuid.UUID, keyword, searchType, cursor string, limit int) (*SearchResponse, *response.CursorMeta, error) {
	q := strings.TrimSpace(keyword)
	st := strings.ToLower(strings.TrimSpace(searchType))
	if st == "" {
		st = "all"
	}
	if st != "all" && st != "users" && st != "tags" && st != "posts" {
		return nil, nil, apperr.Validation("Tipe pencarian tidak valid (all|users|tags|posts)", nil)
	}

	res := &SearchResponse{
		Users: []SearchUserResult{},
		Tags:  []SearchTagResult{},
		Posts: []SearchPostResult{},
	}
	meta := &response.CursorMeta{HasMore: false, Limit: limit}
	if q == "" {
		return res, meta, nil
	}

	if st == "all" || st == "users" {
		users, err := s.q.SearchUsers(ctx, sqlc.SearchUsersParams{
			Limit:    int32(limit),
			ViewerID: viewerID,
			Q:        q,
		})
		if err != nil {
			return nil, nil, apperr.Internal(fmt.Errorf("search users: %w", err))
		}
		for _, u := range users {
			res.Users = append(res.Users, SearchUserResult{
				ID:          u.ID,
				Username:    u.Username,
				FullName:    u.FullName,
				AvatarURL:   s.resolvePtr(u.AvatarKey),
				IsFollowing: u.IsFollowing,
			})
		}
	}

	if st == "all" || st == "tags" {
		tagQuery := strings.TrimPrefix(q, "#")
		if tagQuery != "" {
			tags, err := s.q.SearchHashtags(ctx, sqlc.SearchHashtagsParams{
				Limit: int32(limit),
				Q:     tagQuery,
			})
			if err != nil {
				return nil, nil, apperr.Internal(fmt.Errorf("search hashtags: %w", err))
			}
			for _, t := range tags {
				res.Tags = append(res.Tags, SearchTagResult{
					Tag:        t.Tag,
					PostsCount: t.PostsCount,
				})
			}
		}
	}

	if st == "all" || st == "posts" {
		cursorTime, cursorID, err := pagination.Decode(cursor)
		if err != nil {
			return nil, nil, err
		}
		postQuery := strings.TrimPrefix(q, "#")
		posts, err := s.q.SearchPosts(ctx, sqlc.SearchPostsParams{
			Limit:      int32(limit + 1),
			ViewerID:   viewerID,
			Q:          postQuery,
			CursorTime: db.ToPGTimestamptz(cursorTime),
			CursorID:   db.ToPGUUID(cursorID),
		})
		if err != nil {
			return nil, nil, apperr.Internal(fmt.Errorf("search posts: %w", err))
		}

		hasMore := len(posts) > limit
		if hasMore {
			posts = posts[:limit]
		}
		var nextCursor string
		for _, p := range posts {
			kind := "photo"
			if p.MediaCount > 1 {
				kind = "carousel"
			}
			res.Posts = append(res.Posts, SearchPostResult{
				ID:           p.ID,
				ThumbnailURL: s.urls.PublicURL(p.ThumbnailKey),
				TileKind:     kind,
			})
			nextCursor = pagination.Encode(p.CreatedAt, p.ID)
		}
		if st == "posts" {
			meta.HasMore = hasMore
			if hasMore {
				meta.NextCursor = nextCursor
			}
		}
	}

	return res, meta, nil
}
