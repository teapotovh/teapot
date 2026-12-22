package indexer

import (
	"errors"
	"log/slog"
	"strings"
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

	passages, err := extracttext.NewExtractText().Extract(
		strings.NewReader("alpha beta gamma alpha"),
	)
	if err != nil {
		t.Fatalf("Extract error = %v", err)
	}

	if len(passages) != 1 {
		t.Fatalf("passages = %d, want 1", len(passages))
	}

	passage := passages[0]
	offset := 0

	cases := []struct {
		chunk string
		want  string
	}{
		{chunk: "alpha", want: `{"start":0,"end":5}`},
		{chunk: "beta", want: `{"start":6,"end":10}`},
		{chunk: "gamma", want: `{"start":11,"end":16}`},
		{chunk: "missing", want: `{}`},
		{chunk: "alpha", want: `{"start":17,"end":22}`},
	}

	for _, tc := range cases {
		position, err := chunkPosition(passage, tc.chunk, &offset)
		if err != nil {
			t.Fatalf("chunkPosition(%q): %v", tc.chunk, err)
		}

		got := string(position)
		if got != tc.want {
			t.Fatalf("chunkPosition(%q) = %s, want %s", tc.chunk, got, tc.want)
		}
	}

	passages, err = extracttext.NewExtractText().Extract(strings.NewReader("abcdef"))
	if err != nil {
		t.Fatalf("Extract error = %v", err)
	}

	if len(passages) != 1 {
		t.Fatalf("passages = %d, want 1", len(passages))
	}

	passage = passages[0]
	offset = 0

	position, err := chunkPosition(passage, "abcd", &offset)
	if err != nil {
		t.Fatalf("first overlapping chunk position: %v", err)
	}

	if got := string(position); got != `{"start":0,"end":4}` {
		t.Fatalf("first overlapping chunk position = %s", got)
	}

	position, err = chunkPosition(passage, "cdef", &offset)
	if err != nil {
		t.Fatalf("second overlapping chunk position: %v", err)
	}

	if got := string(position); got != `{"start":2,"end":6}` {
		t.Fatalf("second overlapping chunk position = %s", got)
	}

	passage = extracttext.Passage{
		Text: "pdf text",
		Page: 2,
		Rect: extracttext.Rect{XMin: 1, YMin: 2, XMax: 3, YMax: 4},
	}
	offset = 0

	position, err = chunkPosition(passage, "text", &offset)
	if err != nil {
		t.Fatalf("pdf chunk position: %v", err)
	}

	if got := string(position); got != `{"page":2,"rect":{"xMin":1,"yMin":2,"xMax":3,"yMax":4}}` {
		t.Fatalf("pdf chunk position = %s", got)
	}
}
