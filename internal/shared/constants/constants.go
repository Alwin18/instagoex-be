package constants

import "time"

type contextKey string

const (
	ContextKeyUserID    contextKey = "user_id"
	ContextKeyRequestID contextKey = "request_id"
	ContextKeyTx        contextKey = "pgx_tx"
)

const (
	ErrCodeValidation       = "VALIDATION_ERROR"
	ErrCodeUnauthorized     = "UNAUTHORIZED"
	ErrCodeTokenExpired     = "TOKEN_EXPIRED"
	ErrCodeForbidden        = "FORBIDDEN"
	ErrCodeAccountPrivate   = "ACCOUNT_PRIVATE"
	ErrCodeUserBlocked      = "USER_BLOCKED"
	ErrCodeNotFound         = "NOT_FOUND"
	ErrCodeConflictUsername = "CONFLICT_USERNAME"
	ErrCodeConflictEmail    = "CONFLICT_EMAIL"
	ErrCodeRateLimited      = "RATE_LIMITED"
	ErrCodeInternal         = "INTERNAL_ERROR"
)

const (
	BioMaxLen  = 150
	NoteMaxLen = 60
)

// Media upload size limits and presign URL TTL.
const (
	MaxImageBytes int64 = 15 * 1024 * 1024
	MaxVideoBytes int64 = 100 * 1024 * 1024
	MaxVoiceBytes int64 = 10 * 1024 * 1024
	PresignTTL          = 10 * time.Minute
)

// Argon2id password hashing parameters.
const (
	ArgonTime    uint32 = 1
	ArgonMemory  uint32 = 64 * 1024
	ArgonThreads uint8  = 4
	ArgonKeyLen  uint32 = 32
	ArgonSaltLen        = 16
)

var reservedUsernames = map[string]struct{}{
	"me":            {},
	"admin":         {},
	"api":           {},
	"ws":            {},
	"login":         {},
	"register":      {},
	"settings":      {},
	"explore":       {},
	"reels":         {},
	"messages":      {},
	"notifications": {},
	"live":          {},
	"create":        {},
	"profile":       {},
	"stories":       {},
}

// IsReservedUsername reports whether a username is reserved for application routes.
func IsReservedUsername(username string) bool {
	_, exists := reservedUsernames[username]
	return exists
}

var mediaMimeToExt = map[string]string{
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

// MediaExtForMIME returns the canonical file extension for a supported upload MIME type.
func MediaExtForMIME(mime string) (string, bool) {
	ext, ok := mediaMimeToExt[mime]
	return ext, ok
}
