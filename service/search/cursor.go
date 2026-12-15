package search

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

// ErrInvalidCursor reports a cursor that cannot be decoded.
var ErrInvalidCursor = errors.New("invalid cursor")

type cursor struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// MarshalJSON implements json.Marshaler.
func (c cursor) MarshalJSON() ([]byte, error) {
	type plain cursor

	return json.Marshal(plain(c))
}

// UnmarshalJSON implements json.Unmarshaler.
func (c *cursor) UnmarshalJSON(data []byte) error {
	type plain cursor

	var raw plain
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidCursor, err)
	}

	if raw.Limit <= 0 || raw.Offset < 0 {
		return ErrInvalidCursor
	}

	*c = cursor(raw)

	return nil
}

func (c cursor) token() (string, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("error while encoding the cursor: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func parseCursor(token string) (cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return cursor{}, fmt.Errorf("%w: %w", ErrInvalidCursor, err)
	}

	var c cursor
	if err := json.Unmarshal(raw, &c); err != nil {
		if errors.Is(err, ErrInvalidCursor) {
			return cursor{}, err
		}

		return cursor{}, fmt.Errorf("%w: %w", ErrInvalidCursor, err)
	}

	return c, nil
}
