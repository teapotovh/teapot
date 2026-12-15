package store

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"strings"
	"testing"
)

func TestNewStore(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)

	st, err := NewStore(StoreConfig{Type: "mem"}, logger)
	if err != nil {
		t.Fatalf("NewStore(mem): %v", err)
	}

	if st == nil {
		t.Fatal("NewStore(mem) = nil, want a store")
	}

	_, err = NewStore(StoreConfig{Type: "bogus"}, logger)
	if !errors.Is(err, ErrInvalidBackend) {
		t.Fatalf("NewStore(bogus) error = %v, want %v", err, ErrInvalidBackend)
	}
}

func TestMemSearch(t *testing.T) {
	t.Parallel()

	documents := []Document{
		{
			Service:    ServiceFiles,
			ID:         "a",
			Version:    "1",
			Properties: json.RawMessage(`{"path":"/docs/a.txt","kind":"text"}`),
			Ref:        json.RawMessage(`{"node_id":10}`),
		},
		{
			Service:    ServiceFiles,
			ID:         "b",
			Version:    "1",
			Properties: json.RawMessage(`{"path":"/docs/b.bin","kind":"binary"}`),
			Ref:        json.RawMessage(`{"node_id":11}`),
		},
	}

	chunks := []Chunk{
		{
			Service:   ServiceFiles,
			ID:        "a",
			Ordinal:   0,
			Text:      "the first chunk",
			Embedding: testVector(1, 0),
			Position:  json.RawMessage(`{"line":1}`),
		},
		{
			Service:   ServiceFiles,
			ID:        "a",
			Ordinal:   1,
			Text:      "the second chunk",
			Embedding: testVector(0, 1),
			Position:  json.RawMessage(`{"line":2}`),
		},
		{
			Service:   ServiceFiles,
			ID:        "b",
			Ordinal:   0,
			Text:      "a binary chunk",
			Embedding: testVector(1, 0),
			Position:  json.RawMessage(`{"byte":0}`),
		},
	}

	st := NewMem(documents, chunks)
	ctx := context.Background()

	hits, err := st.Search(ctx, ServiceFiles, testVector(1, 0), nil, 10, 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if len(hits) != 3 {
		t.Fatalf("Search = %+v, want 3 hits", hits)
	}

	if hits[0].ID != "a" || hits[0].Text != "the first chunk" ||
		string(hits[0].Properties) != `{"path":"/docs/a.txt","kind":"text"}` ||
		string(hits[0].Ref) != `{"node_id":10}` ||
		string(hits[0].Position) != `{"line":1}` ||
		math.Abs(float64(hits[0].Score)-1) > 1e-6 {
		t.Fatalf("first hit = %+v, want the first chunk with score 1", hits[0])
	}

	if hits[1].ID != "b" || hits[1].Text != "a binary chunk" ||
		math.Abs(float64(hits[1].Score)-1) > 1e-6 {
		t.Fatalf("second hit = %+v, want the binary chunk with score 1", hits[1])
	}

	if hits[2].ID != "a" || hits[2].Text != "the second chunk" ||
		math.Abs(float64(hits[2].Score)) > 1e-6 {
		t.Fatalf("third hit = %+v, want the second chunk with score 0", hits[2])
	}

	filtered, err := st.Search(
		ctx,
		ServiceFiles,
		testVector(1, 0),
		json.RawMessage(`{"kind":"text"}`),
		10,
		0,
	)
	if err != nil {
		t.Fatalf("Search with filter: %v", err)
	}

	if len(filtered) != 2 || filtered[0].ID != "a" || filtered[1].ID != "a" {
		t.Fatalf("Search with filter = %+v, want the two chunks of document a", filtered)
	}

	empty, err := st.Search(
		ctx,
		ServiceFiles,
		testVector(1, 0),
		json.RawMessage(`{}`),
		10,
		0,
	)
	if err != nil {
		t.Fatalf("Search with empty filter: %v", err)
	}

	if len(empty) != 3 {
		t.Fatalf("Search with empty filter = %+v, want 3 hits", empty)
	}

	missing, err := st.Search(
		ctx,
		ServiceFiles,
		testVector(1, 0),
		json.RawMessage(`{"kind":"missing"}`),
		10,
		0,
	)
	if err != nil {
		t.Fatalf("Search with missing filter: %v", err)
	}

	if len(missing) != 0 {
		t.Fatalf("Search with missing filter = %+v, want no hits", missing)
	}

	limited, err := st.Search(ctx, ServiceFiles, testVector(1, 0), nil, 1, 0)
	if err != nil {
		t.Fatalf("Search with limit: %v", err)
	}

	if len(limited) != 1 || limited[0].Text != "the first chunk" {
		t.Fatalf("Search with limit = %+v, want one first chunk", limited)
	}

	offset, err := st.Search(ctx, ServiceFiles, testVector(1, 0), nil, 1, 1)
	if err != nil {
		t.Fatalf("Search with offset: %v", err)
	}

	if len(offset) != 1 || offset[0].ID != "b" {
		t.Fatalf("Search with offset = %+v, want the binary chunk", offset)
	}

	past, err := st.Search(ctx, ServiceFiles, testVector(1, 0), nil, 10, 3)
	if err != nil {
		t.Fatalf("Search past the end: %v", err)
	}

	if len(past) != 0 {
		t.Fatalf("Search past the end = %+v, want no hits", past)
	}

	other, err := st.Search(ctx, ServiceUnspecified, testVector(1, 0), nil, 10, 0)
	if err != nil {
		t.Fatalf("Search other service: %v", err)
	}

	if len(other) != 0 {
		t.Fatalf("Search other service = %+v, want no hits", other)
	}
}

func TestMemSearchFullText(t *testing.T) {
	t.Parallel()

	text := strings.Repeat("a", 300)

	st := NewMem(
		[]Document{{
			Service: ServiceFiles,
			ID:      "a",
			Version: "1",
		}},
		[]Chunk{{
			Service:   ServiceFiles,
			ID:        "a",
			Ordinal:   0,
			Text:      text,
			Embedding: testVector(1, 0),
		}},
	)

	hits, err := st.Search(
		context.Background(),
		ServiceFiles,
		testVector(1, 0),
		nil,
		10,
		0,
	)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if len(hits) != 1 || hits[0].Text != text {
		t.Fatalf("Search = %+v, want the full chunk text", hits)
	}
}

func testVector(first, second float32) []float32 {
	vector := make([]float32, EmbeddingDimensions)
	vector[0] = first
	vector[1] = second

	return vector
}
