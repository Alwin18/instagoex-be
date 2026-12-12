package post

import (
	"time"

	"github.com/google/uuid"
)

type CreatePostMediaInput struct {
	MediaID uuid.UUID `json:"media_id" validate:"required"`
	AltText string    `json:"alt_text" validate:"max=255"`
}

type CreatePostRequest struct {
	MediaItems      []CreatePostMediaInput `json:"media_items" validate:"required,min=1,max=10,dive"`
	Caption         string                 `json:"caption" validate:"max=2200"`
	Hashtags        []string               `json:"hashtags" validate:"max=30,dive,max=50"`
	Category        *string                `json:"category" validate:"omitempty,oneof=fotografi kuliner arsitektur kerajinan wisata"`
	Location        string                 `json:"location" validate:"max=120"`
	MusicTitle      string                 `json:"music_title" validate:"max=160"`
	FilterID        string                 `json:"filter_id" validate:"max=32"`
	FilterIntensity *int16                 `json:"filter_intensity" validate:"omitempty,gte=0,lte=100"`
	TaggedUserIDs   []uuid.UUID            `json:"tagged_user_ids" validate:"max=20"`
	CollaboratorIDs []uuid.UUID            `json:"collaborator_ids" validate:"max=5"`
	Audience        string                 `json:"audience" validate:"omitempty,oneof=all close_friends"`
	HideLikeCount   bool                   `json:"hide_like_count"`
	Status          string                 `json:"status" validate:"omitempty,oneof=published draft"`
}

type CreateCommentRequest struct {
	ParentID *uuid.UUID `json:"parent_id"`
	Content  string     `json:"content" validate:"max=1000"`
	GifURL   *string    `json:"gif_url" validate:"omitempty,url,max=512"`
}

type PinCommentRequest struct {
	IsPinned *bool `json:"is_pinned" validate:"required"`
}

type AuthorSummary struct {
	ID             uuid.UUID `json:"id"`
	Username       string    `json:"username"`
	FullName       string    `json:"full_name"`
	AvatarURL      *string   `json:"avatar_url"`
	HasActiveStory bool      `json:"has_active_story"`
	HasUnseenStory bool      `json:"has_unseen_story"`
	IsCloseFriend  bool      `json:"is_close_friend"`
}

type MediaItem struct {
	MediaID uuid.UUID `json:"media_id"`
	URL     string    `json:"url"`
	Width   int32     `json:"width"`
	Height  int32     `json:"height"`
	AltText string    `json:"alt_text"`
}

type TopCommentPreview struct {
	Username string `json:"username"`
	Content  string `json:"content"`
}

type PostResponse struct {
	ID              uuid.UUID          `json:"id"`
	Author          AuthorSummary      `json:"author"`
	Location        string             `json:"location"`
	Caption         string             `json:"caption"`
	Hashtags        []string           `json:"hashtags"`
	Category        *string            `json:"category,omitempty"`
	MusicTitle      string             `json:"music_title"`
	FilterID        string             `json:"filter_id"`
	FilterIntensity int16              `json:"filter_intensity"`
	Media           []MediaItem        `json:"media"`
	LikesCount      int32              `json:"likes_count"`
	CommentsCount   int32              `json:"comments_count"`
	SharesCount     int32              `json:"shares_count"`
	RepostsCount    int32              `json:"reposts_count"`
	HideLikeCount   bool               `json:"hide_like_count"`
	IsLiked         bool               `json:"is_liked"`
	IsSaved         bool               `json:"is_saved"`
	IsReposted      bool               `json:"is_reposted"`
	TopComment      *TopCommentPreview `json:"top_comment,omitempty"`
	CreatedAt       time.Time          `json:"created_at"`
}

type CommentReplyResponse struct {
	ID         uuid.UUID `json:"id"`
	Username   string    `json:"username"`
	AvatarURL  *string   `json:"avatar_url"`
	IsCreator  bool      `json:"is_creator"`
	Content    string    `json:"content"`
	GifURL     *string   `json:"gif_url,omitempty"`
	LikesCount int32     `json:"likes_count"`
	IsLiked    bool      `json:"is_liked"`
	CreatedAt  time.Time `json:"created_at"`
}

type CommentResponse struct {
	ID         uuid.UUID              `json:"id"`
	Username   string                 `json:"username"`
	AvatarURL  *string                `json:"avatar_url"`
	IsCreator  bool                   `json:"is_creator"`
	IsPinned   bool                   `json:"is_pinned"`
	Content    string                 `json:"content"`
	GifURL     *string                `json:"gif_url,omitempty"`
	LikesCount int32                  `json:"likes_count"`
	IsLiked    bool                   `json:"is_liked"`
	Replies    []CommentReplyResponse `json:"replies"`
	CreatedAt  time.Time              `json:"created_at"`
}
