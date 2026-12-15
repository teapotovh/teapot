package search

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestCursorJSON(t *testing.T) {
	t.Parallel()

	c := cursor{Limit: 10, Offset: 20}

	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var got cursor
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if got != c {
		t.Fatalf("cursor = %+v, want %+v", got, c)
	}

	for _, data := range []string{`{"limit":0,"offset":0}`, `{"limit":1,"offset":-1}`} {
		var invalid cursor
		if err := json.Unmarshal([]byte(data), &invalid); !errors.Is(err, ErrInvalidCursor) {
			t.Fatalf("Unmarshal(%s) error = %v, want %v", data, err, ErrInvalidCursor)
		}
	}
}

func TestCursorToken(t *testing.T) {
	t.Parallel()

	c := cursor{Limit: 5, Offset: 10}

	token, err := c.token()
	if err != nil {
		t.Fatalf("token: %v", err)
	}

	got, err := parseCursor(token)
	if err != nil {
		t.Fatalf("parseCursor: %v", err)
	}

	if got != c {
		t.Fatalf("cursor = %+v, want %+v", got, c)
	}

	if _, err := parseCursor("!!!"); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("parseCursor error = %v, want %v", err, ErrInvalidCursor)
	}
}
