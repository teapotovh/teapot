package indexer

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/teapotovh/teapot/lib/extracttext"
	"github.com/teapotovh/teapot/lib/remotefiles"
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

	start := 3
	end := 8

	passage := extracttext.Passage{Text: "alpha", Start: start, End: end}

	position, err := chunkPosition(passage)
	if err != nil {
		t.Fatalf("chunkPosition: %v", err)
	}

	if got := string(position); got != `{"v1":{"bytes":{"start":3,"end":8}}}` {
		t.Fatalf("chunkPosition = %s", got)
	}

	passage = extracttext.Passage{
		Text: "pdf text",
		Page: 2,
		Rect: extracttext.Rect{XMin: 1, YMin: 2, XMax: 3, YMax: 4},
	}

	position, err = chunkPosition(passage)
	if err != nil {
		t.Fatalf("pdf chunkPosition: %v", err)
	}

	if got := string(position); got != `{"v1":{"pdf":{"page":2,"rect":{"xMin":1,"yMin":2,"xMax":3,"yMax":4}}}}` {
		t.Fatalf("pdf chunkPosition = %s", got)
	}

	position, err = chunkPosition(extracttext.Passage{Text: "text"})
	if err != nil {
		t.Fatalf("none chunkPosition: %v", err)
	}

	if got := string(position); got != `{"v1":{}}` {
		t.Fatalf("none chunkPosition = %s", got)
	}

	document, err := newDocument(1, remotefiles.Inode{NodeID: 2, Hash: "abc"}, "/file")
	if err != nil {
		t.Fatalf("newDocument: %v", err)
	}

	if document.Version != "abc:v1" {
		t.Fatalf("document version = %q", document.Version)
	}

	if got := string(document.Properties); got != `{"v1":{"uid":1}}` {
		t.Fatalf("document properties = %s", got)
	}

	if got := string(document.Ref); got != `{"v1":{"uid":1,"nodeId":2,"path":"/file"}}` {
		t.Fatalf("document ref = %s", got)
	}
}
