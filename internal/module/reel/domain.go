package reel

import (
	"time"

	"github.com/google/uuid"
)

type CreateReelRequest struct {
	MediaID    uuid.UUID `json:"media_id" validate:"required"`
	Caption    string    `json:"caption" validate:"max=2200"`
	Category   *string   `json:"category" validate:"omitempty,oneof=fotografi kuliner arsitektur kerajinan wisata"`
	AudioTitle string    `json:"audio_title" validate:"max=160"`
}

type CreateCommentRequest struct {
	ParentID *uuid.UUID `json:"parent_id"`
	Content  string     `json:"content" validate:"max=1000"`
	GifURL   *string    `json:"gif_url" validate:"omitempty,url,max=512"`
}

type AuthorSummary struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	FullName  string    `json:"full_name"`
	AvatarURL *string   `json:"avatar_url"`
}

type ReelResponse struct {
	ID                uuid.UUID     `json:"id"`
	Author            AuthorSummary `json:"author"`
	VideoURL          string        `json:"video_url"`
	PosterURL         *string       `json:"poster_url,omitempty"`
	Caption           string        `json:"caption"`
	Category          *string       `json:"category,omitempty"`
	AudioTitle        string        `json:"audio_title"`
	LikesCount        int32         `json:"likes_count"`
	CommentsCount     int32         `json:"comments_count"`
	SharesCount       int32         `json:"shares_count"`
	RepostsCount      int32         `json:"reposts_count"`
	IsLiked           bool          `json:"is_liked"`
	IsSaved           bool          `json:"is_saved"`
	IsReposted        bool          `json:"is_reposted"`
	IsFollowingAuthor bool          `json:"is_following_author"`
	CreatedAt         time.Time     `json:"created_at"`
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
