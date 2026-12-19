package page

import (
	"encoding/base64"
	"uuid"

	"github.com/MicahParks/emailauthn/internal/apierr"
)

const (
	DefaultSize = 50
	MaxSize     = 200
)

func Size(requested int32) int32 {
	switch {
	case requested <= 0:
		return DefaultSize
	case requested > MaxSize:
		return MaxSize
	default:
		return requested
	}
}

func Decode(token string) (*uuid.UUID, error) {
	if token == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 16 {
		return nil, apierr.InvalidArgument("page_token is not one this API returned")
	}
	id := uuid.UUID(raw)
	return &id, nil
}

func Next[T any](rows []T, size int32, id func(T) uuid.UUID) ([]T, string) {
	if int32(len(rows)) <= size {
		return rows, ""
	}
	rows = rows[:size]
	last := id(rows[len(rows)-1])
	return rows, base64.RawURLEncoding.EncodeToString(last[:])
}
