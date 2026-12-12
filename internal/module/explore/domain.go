package explore

import "github.com/google/uuid"

type ExploreTile struct {
	TargetType   string    `json:"target_type"`
	TargetID     uuid.UUID `json:"target_id"`
	TileKind     string    `json:"tile_kind"`
	ThumbnailURL string    `json:"thumbnail_url"`
	Aspect       string    `json:"aspect"`
}

type SearchUserResult struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	FullName    string    `json:"full_name"`
	AvatarURL   *string   `json:"avatar_url"`
	IsFollowing bool      `json:"is_following"`
}

type SearchTagResult struct {
	Tag        string `json:"tag"`
	PostsCount int32  `json:"posts_count"`
}

type SearchPostResult struct {
	ID           uuid.UUID `json:"id"`
	ThumbnailURL string    `json:"thumbnail_url"`
	TileKind     string    `json:"tile_kind"`
}

type SearchResponse struct {
	Users []SearchUserResult `json:"users"`
	Tags  []SearchTagResult  `json:"tags"`
	Posts []SearchPostResult `json:"posts"`
}
