package pagination

import (
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	apperr "insta-go/internal/shared/errors"
)

// Encode formats a keyset cursor using RFC3339Nano precision and item UUID.
func Encode(t time.Time, id uuid.UUID) string {
	return t.UTC().Format(time.RFC3339Nano) + "|" + id.String()
}

// Decode parses an optional "<RFC3339Nano>|<uuid>" cursor string.
func Decode(raw string) (*time.Time, *uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil, nil
	}

	parts := strings.SplitN(raw, "|", 2)
	if len(parts) != 2 {
		return nil, nil, apperr.Validation("Format cursor tidak valid", map[string][]string{
			"cursor": {"Format cursor harus <timestamp>|<uuid>"},
		})
	}

	t, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return nil, nil, apperr.Validation("Timestamp cursor tidak valid", map[string][]string{
			"cursor": {"Timestamp cursor harus RFC3339Nano"},
		})
	}

	id, err := uuid.Parse(parts[1])
	if err != nil {
		return nil, nil, apperr.Validation("UUID cursor tidak valid", map[string][]string{
			"cursor": {"ID cursor harus UUID valid"},
		})
	}

	return &t, &id, nil
}

// ParseLimit parses a bounded positive integer query limit.
func ParseLimit(raw string, def, max int) int {
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return def
	}
	if n > max {
		return max
	}
	return n
}
