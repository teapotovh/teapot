package indexer

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/teapotovh/teapot/lib/extracttext"
)

func TestNewIndexerRejectsInvalidMaxFileSize(t *testing.T) {
	t.Parallel()

	_, err := NewIndexer(Config{}, slog.New(slog.DiscardHandler))
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewIndexer error = %v, want %v", err, ErrInvalidConfig)
	}
}

func TestChunkPosition(t *testing.T) {
	t.Parallel()

	text := "alpha beta gamma alpha"
	offset := 0
	passage := extracttext.Passage{Text: text}

	cases := []struct {
		chunk string
		want  string
	}{
		{chunk: "alpha", want: `{"passage":0,"start":0,"end":5}`},
		{chunk: "beta", want: `{"passage":0,"start":6,"end":10}`},
		{chunk: "gamma", want: `{"passage":0,"start":11,"end":16}`},
		{chunk: "missing", want: `{}`},
		{chunk: "alpha", want: `{"passage":0,"start":17,"end":22}`},
	}

	for _, tc := range cases {
		position, err := chunkPosition(0, passage, tc.chunk, &offset)
		if err != nil {
			t.Fatalf("chunkPosition(%q): %v", tc.chunk, err)
		}

		got := string(position)
		if got != tc.want {
			t.Fatalf("chunkPosition(%q) = %s, want %s", tc.chunk, got, tc.want)
		}
	}

	offset = 0
	passage = extracttext.Passage{Text: "abcdef"}

	position, err := chunkPosition(0, passage, "abcd", &offset)
	if err != nil {
		t.Fatalf("first overlapping chunk position: %v", err)
	}

	if got := string(position); got != `{"passage":0,"start":0,"end":4}` {
		t.Fatalf("first overlapping chunk position = %s", got)
	}

	position, err = chunkPosition(0, passage, "cdef", &offset)
	if err != nil {
		t.Fatalf("second overlapping chunk position: %v", err)
	}

	if got := string(position); got != `{"passage":0,"start":2,"end":6}` {
		t.Fatalf("second overlapping chunk position = %s", got)
	}
}
