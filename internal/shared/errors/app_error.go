package apperr

import (
	"net/http"

	"insta-go/internal/shared/constants"
)

// AppError represents a domain or transport error mapped cleanly to HTTP ApiResponse.
type AppError struct {
	Status  int                 `json:"-"`
	Code    string              `json:"code"`
	Message string              `json:"message"`
	Errors  map[string][]string `json:"errors,omitempty"`
	Err     error               `json:"-"`
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *AppError) Unwrap() error {
	return e.Err
}

// Validation constructs a 400 validation error with per-field messages.
func Validation(msg string, fields map[string][]string) *AppError {
	return &AppError{
		Status:  http.StatusBadRequest,
		Code:    constants.ErrCodeValidation,
		Message: msg,
		Errors:  fields,
	}
}

// Unauthorized constructs a 401 unauthorized error.
func Unauthorized(code, msg string) *AppError {
	if code == "" {
		code = constants.ErrCodeUnauthorized
	}
	return &AppError{Status: http.StatusUnauthorized, Code: code, Message: msg}
}

// Forbidden constructs a 403 forbidden error.
func Forbidden(code, msg string) *AppError {
	if code == "" {
		code = constants.ErrCodeForbidden
	}
	return &AppError{Status: http.StatusForbidden, Code: code, Message: msg}
}

// NotFound constructs a 404 not found error.
func NotFound(msg string) *AppError {
	return &AppError{Status: http.StatusNotFound, Code: constants.ErrCodeNotFound, Message: msg}
}

// Conflict constructs a 409 conflict error.
func Conflict(code, msg string, fields map[string][]string) *AppError {
	return &AppError{Status: http.StatusConflict, Code: code, Message: msg, Errors: fields}
}

// RateLimited constructs a 429 rate-limit error.
func RateLimited(msg string) *AppError {
	return &AppError{Status: http.StatusTooManyRequests, Code: constants.ErrCodeRateLimited, Message: msg}
}

// Internal wraps unexpected infrastructure errors without leaking internals to clients.
func Internal(err error) *AppError {
	return &AppError{
		Status:  http.StatusInternalServerError,
		Code:    constants.ErrCodeInternal,
		Message: "Terjadi kesalahan pada server",
		Err:     err,
	}
}
