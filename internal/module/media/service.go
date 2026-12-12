package media

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"insta-go/internal/shared/constants"
	"insta-go/internal/shared/db/sqlc"
	apperr "insta-go/internal/shared/errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var mimeToExt = map[string]string{
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/webp":      ".webp",
	"video/mp4":       ".mp4",
	"video/quicktime": ".mov",
	"video/webm":      ".webm",
	"audio/webm":      ".weba",
	"audio/mp4":       ".m4a",
	"audio/mpeg":      ".mp3",
	"audio/ogg":       ".ogg",
	"audio/wav":       ".wav",
}

type Service struct {
	q       sqlc.Querier
	storage Storage
}

func NewService(q sqlc.Querier, storage Storage) *Service {
	return &Service{q: q, storage: storage}
}

func (s *Service) Presign(ctx context.Context, ownerID uuid.UUID, req PresignRequest) (*PresignResponse, error) {
	mime := strings.ToLower(strings.TrimSpace(req.MimeType))
	ext, err := validateKindAndMime(sqlc.MediaKind(req.Kind), mime, req.SizeBytes)
	if err != nil {
		return nil, err
	}

	mediaID := uuid.New()
	rawKey := fmt.Sprintf("raw/%s/%s/%s%s", req.Kind, ownerID.String(), mediaID.String(), ext)

	if _, err := s.q.CreateMediaAsset(ctx, sqlc.CreateMediaAssetParams{
		ID:         mediaID,
		OwnerID:    ownerID,
		Kind:       sqlc.MediaKind(req.Kind),
		MimeType:   mime,
		RawKey:     rawKey,
		Width:      req.Width,
		Height:     req.Height,
		DurationMs: req.DurationMs,
		SizeBytes:  req.SizeBytes,
	}); err != nil {
		return nil, apperr.Internal(fmt.Errorf("create media asset: %w", err))
	}

	uploadURL, err := s.storage.PresignPut(ctx, rawKey, PresignTTL)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	return &PresignResponse{
		MediaID:   mediaID,
		UploadURL: uploadURL,
		Method:    "PUT",
		Headers: map[string]string{
			"Content-Type": mime,
		},
		ExpiresInSeconds: int64(PresignTTL.Seconds()),
	}, nil
}

func (s *Service) Complete(ctx context.Context, ownerID, mediaID uuid.UUID) (*CompleteResponse, error) {
	asset, err := s.q.GetMediaAssetByID(ctx, mediaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("Media tidak ditemukan")
		}
		return nil, apperr.Internal(fmt.Errorf("get media asset: %w", err))
	}
	if asset.OwnerID != ownerID {
		return nil, apperr.Forbidden(constants.ErrCodeForbidden, "Anda tidak memiliki akses ke media ini")
	}

	info, err := s.storage.StatObject(ctx, asset.RawKey)
	if err != nil {
		return nil, apperr.Validation("File media belum selesai diunggah ke storage", map[string][]string{
			"media_id": {"Objek belum ditemukan di MinIO"},
		})
	}
	if info.Size <= 0 {
		return nil, apperr.Validation("Ukuran file media tidak boleh kosong", nil)
	}

	processedKey := asset.RawKey
	updated, err := s.q.MarkMediaAssetReady(ctx, sqlc.MarkMediaAssetReadyParams{
		ID:           mediaID,
		OwnerID:      ownerID,
		ProcessedKey: &processedKey,
		SizeBytes:    info.Size,
	})
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("mark media ready: %w", err))
	}

	key := updated.RawKey
	if updated.ProcessedKey != nil && *updated.ProcessedKey != "" {
		key = *updated.ProcessedKey
	}

	return &CompleteResponse{
		MediaID:    updated.ID,
		Status:     string(updated.Status),
		PreviewURL: s.storage.PublicURL(key),
	}, nil
}

func validateKindAndMime(kind sqlc.MediaKind, mime string, size int64) (string, error) {
	ext, known := mimeToExt[mime]
	if !known {
		return "", apperr.Validation("Tipe MIME media tidak didukung", map[string][]string{
			"mime_type": {"Format media tidak didukung"},
		})
	}

	isImage := strings.HasPrefix(mime, "image/")
	isVideo := strings.HasPrefix(mime, "video/")
	isAudio := strings.HasPrefix(mime, "audio/")

	var maxSize int64
	switch kind {
	case sqlc.MediaKindAvatar, sqlc.MediaKindPostImage:
		if !isImage {
			return "", apperr.Validation("Hanya file gambar yang diizinkan untuk jenis ini", nil)
		}
		maxSize = MaxImageBytes
	case sqlc.MediaKindStoryMedia, sqlc.MediaKindChatMedia:
		if !isImage && !isVideo {
			return "", apperr.Validation("Hanya gambar atau video yang diizinkan", nil)
		}
		if isImage {
			maxSize = MaxImageBytes
		} else {
			maxSize = MaxVideoBytes
		}
	case sqlc.MediaKindReelVideo:
		if !isVideo {
			return "", apperr.Validation("Reels hanya menerima format video", nil)
		}
		maxSize = MaxVideoBytes
	case sqlc.MediaKindVoiceNote:
		if !isAudio {
			return "", apperr.Validation("Pesan suara hanya menerima format audio", nil)
		}
		maxSize = MaxVoiceBytes
	default:
		return "", apperr.Validation("Jenis media tidak valid", nil)
	}

	if size > maxSize {
		return "", apperr.Validation("Ukuran file melebihi batas maksimal", map[string][]string{
			"size_bytes": {"Ukuran file terlalu besar"},
		})
	}
	return ext, nil
}
