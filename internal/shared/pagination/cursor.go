package pagination

import (
	"strconv"
	"strings"
	"time"

	apperr "insta-go/internal/shared/errors"

	"github.com/google/uuid"
)

func Encode(t time.Time, id uuid.UUID) string {
	return t.UTC().Format(time.RFC3339Nano) + "|" + id.String()
}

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

func EncodeComment(pinned bool, likes int32, created time.Time, id uuid.UUID) string {
	return strconv.FormatBool(pinned) + "|" + strconv.FormatInt(int64(likes), 10) + "|" + created.UTC().Format(time.RFC3339Nano) + "|" + id.String()
}

func DecodeComment(raw string) (*bool, *int32, *time.Time, *uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil, nil, nil, nil
	}
	parts := strings.Split(raw, "|")
	if len(parts) != 4 {
		return nil, nil, nil, nil, apperr.Validation("Format cursor komentar tidak valid", nil)
	}
	p, err := strconv.ParseBool(parts[0])
	if err != nil {
		return nil, nil, nil, nil, apperr.Validation("Format cursor komentar tidak valid", nil)
	}
	l64, err := strconv.ParseInt(parts[1], 10, 32)
	if err != nil {
		return nil, nil, nil, nil, apperr.Validation("Format cursor komentar tidak valid", nil)
	}
	t, err := time.Parse(time.RFC3339Nano, parts[2])
	if err != nil {
		return nil, nil, nil, nil, apperr.Validation("Format cursor komentar tidak valid", nil)
	}
	id, err := uuid.Parse(parts[3])
	if err != nil {
		return nil, nil, nil, nil, apperr.Validation("Format cursor komentar tidak valid", nil)
	}
	l32 := int32(l64)
	return &p, &l32, &t, &id, nil
}
