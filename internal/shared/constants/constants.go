package constants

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
