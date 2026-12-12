package response

import "github.com/gofiber/fiber/v2"

// CursorMeta carries keyset pagination and unread badge metadata.
type CursorMeta struct {
	NextCursor  string `json:"next_cursor,omitempty"`
	HasMore     bool   `json:"has_more"`
	Limit       int    `json:"limit"`
	UnreadCount *int64 `json:"unread_count,omitempty"`
}

// ApiResponse is the standard JSON envelope for all HTTP responses.
type ApiResponse[T any] struct {
	Success bool                `json:"success"`
	Message string              `json:"message"`
	Data    T                   `json:"data,omitempty"`
	Meta    *CursorMeta         `json:"meta,omitempty"`
	Code    string              `json:"code,omitempty"`
	Errors  map[string][]string `json:"errors,omitempty"`
}

// OK writes a 200 JSON success response.
func OK[T any](c *fiber.Ctx, message string, data T) error {
	return c.Status(fiber.StatusOK).JSON(ApiResponse[T]{
		Success: true,
		Message: message,
		Data:    data,
	})
}

// Created writes a 201 JSON success response.
func Created[T any](c *fiber.Ctx, message string, data T) error {
	return c.Status(fiber.StatusCreated).JSON(ApiResponse[T]{
		Success: true,
		Message: message,
		Data:    data,
	})
}

// OKList writes a 200 JSON success response with cursor pagination metadata.
func OKList[T any](c *fiber.Ctx, message string, data T, meta *CursorMeta) error {
	return c.Status(fiber.StatusOK).JSON(ApiResponse[T]{
		Success: true,
		Message: message,
		Data:    data,
		Meta:    meta,
	})
}

// Fail writes an error JSON response matching the ApiResponse envelope.
func Fail(c *fiber.Ctx, status int, code, message string, errors map[string][]string) error {
	return c.Status(status).JSON(ApiResponse[any]{
		Success: false,
		Message: message,
		Code:    code,
		Errors:  errors,
	})
}
