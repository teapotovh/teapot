package search

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"net"
	"strings"
	"testing"
	"unicode/utf8"

	vtcodec "github.com/planetscale/vtprotobuf/codec/grpc"
	grpcpkg "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/structpb"

	searchpb "github.com/teapotovh/teapot/proto/search"
	"github.com/teapotovh/teapot/service/embed"
	"github.com/teapotovh/teapot/service/search/store"
)

const testQuery = "cat"

func TestServerSearch(t *testing.T) {
	t.Parallel()

	st := newTestStore(t)
	emb := &fakeEmbedder{
		embeddings: []embed.Embedding{{Text: "query: cat", Vector: testVector(1, 0)}},
	}

	client := newTestClient(t, st, emb)
	ctx := context.Background()

	response, err := client.Search(ctx, &searchpb.SearchRequest{
		Service:    searchpb.Service_SERVICE_FILES,
		Query:      testQuery,
		Pagination: &searchpb.Pagination{Mode: &searchpb.Pagination_Limit{Limit: 5}},
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if emb.kind != embed.EmbeddingKindQuery || emb.text != testQuery {
		t.Fatalf("Embed = kind %v text %q, want a query embedding of cat", emb.kind, emb.text)
	}

	hits := response.GetHits()
	if len(hits) != 2 {
		t.Fatalf("Search hits = %+v, want two hits", hits)
	}

	if hits[0].GetId() != "a" || hits[0].GetText() != "the cat" ||
		math.Abs(float64(hits[0].GetScore())-1) > 1e-6 {
		t.Fatalf("first hit = %+v, want the cat with score 1", hits[0])
	}

	if hits[0].GetProperties().AsMap()["path"] != "/a.txt" ||
		hits[0].GetProperties().AsMap()["kind"] != "text" {
		t.Fatalf("first hit properties = %+v, want path /a.txt kind text", hits[0].GetProperties())
	}

	if hits[0].GetRef().AsMap()["node_id"] != float64(3) {
		t.Fatalf("first hit ref = %+v, want node_id 3", hits[0].GetRef())
	}

	if hits[0].GetPosition().AsMap()["line"] != float64(1) {
		t.Fatalf("first hit position = %+v, want line 1", hits[0].GetPosition())
	}

	if hits[1].GetId() != "b" || hits[1].GetText() != "a cat naps" ||
		math.Abs(float64(hits[1].GetScore())) > 1e-6 {
		t.Fatalf("second hit = %+v, want a cat naps with score 0", hits[1])
	}

	filter, err := structpb.NewStruct(map[string]any{"kind": "text"})
	if err != nil {
		t.Fatalf("NewStruct: %v", err)
	}

	filtered, err := client.Search(ctx, &searchpb.SearchRequest{
		Service:    searchpb.Service_SERVICE_FILES,
		Query:      testQuery,
		Properties: filter,
	})
	if err != nil {
		t.Fatalf("Search with filter: %v", err)
	}

	if len(filtered.GetHits()) != 1 || filtered.GetHits()[0].GetId() != "a" {
		t.Fatalf("Search with filter = %+v, want only document a", filtered.GetHits())
	}

	empty, err := client.Search(ctx, &searchpb.SearchRequest{
		Service:    searchpb.Service_SERVICE_FILES,
		Query:      testQuery,
		Properties: &structpb.Struct{},
	})
	if err != nil {
		t.Fatalf("Search with empty filter: %v", err)
	}

	if len(empty.GetHits()) != 2 {
		t.Fatalf("Search with empty filter = %+v, want two hits", empty.GetHits())
	}

	_, err = client.Search(ctx, &searchpb.SearchRequest{Service: searchpb.Service_SERVICE_FILES})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("Search empty query error = %v, want invalid argument", err)
	}

	_, err = client.Search(ctx, &searchpb.SearchRequest{
		Service: searchpb.Service_SERVICE_UNSPECIFIED,
		Query:   testQuery,
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("Search invalid service error = %v, want invalid argument", err)
	}

	_, err = client.Search(ctx, &searchpb.SearchRequest{
		Service: searchpb.Service_SERVICE_FILES,
		Query:   testQuery,
		Pagination: &searchpb.Pagination{
			Mode: &searchpb.Pagination_Cursor{Cursor: &searchpb.Cursor{Token: "!!!"}},
		},
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("Search invalid cursor error = %v, want invalid argument", err)
	}
}

func TestServerSearchPagination(t *testing.T) {
	t.Parallel()

	documents := make([]store.Document, 0, 3)
	chunks := make([]store.Chunk, 0, 3)

	for i, vector := range [][]float32{testVector(1, 0), testVector(0.6, 0.8), testVector(0, 1)} {
		id := fmt.Sprintf("doc-%d", i)
		documents = append(documents, store.Document{
			Service: store.ServiceFiles,
			ID:      id,
			Version: "1",
		})
		chunks = append(chunks, store.Chunk{
			Service:   store.ServiceFiles,
			ID:        id,
			Ordinal:   0,
			Text:      fmt.Sprintf("chunk %d", i),
			Embedding: vector,
		})
	}

	st := store.NewMem(documents, chunks)
	emb := &fakeEmbedder{
		embeddings: []embed.Embedding{{Text: "query: cat", Vector: testVector(1, 0)}},
	}

	client := newTestClient(t, st, emb)
	ctx := context.Background()

	first, err := client.Search(ctx, &searchpb.SearchRequest{
		Service:    searchpb.Service_SERVICE_FILES,
		Query:      testQuery,
		Pagination: &searchpb.Pagination{Mode: &searchpb.Pagination_Limit{Limit: 2}},
	})
	if err != nil {
		t.Fatalf("Search first page: %v", err)
	}

	if len(first.GetHits()) != 2 || first.GetHits()[0].GetId() != "doc-0" ||
		first.GetHits()[1].GetId() != "doc-1" {
		t.Fatalf("Search first page = %+v, want doc-0 and doc-1", first.GetHits())
	}

	if first.GetNextCursor().GetToken() == "" {
		t.Fatalf("Search first page cursor = %q, want a token", first.GetNextCursor().GetToken())
	}

	second, err := client.Search(ctx, &searchpb.SearchRequest{
		Service: searchpb.Service_SERVICE_FILES,
		Query:   testQuery,
		Pagination: &searchpb.Pagination{
			Mode: &searchpb.Pagination_Cursor{Cursor: first.GetNextCursor()},
		},
	})
	if err != nil {
		t.Fatalf("Search second page: %v", err)
	}

	if len(second.GetHits()) != 1 || second.GetHits()[0].GetId() != "doc-2" {
		t.Fatalf("Search second page = %+v, want doc-2", second.GetHits())
	}

	if second.GetNextCursor() != nil {
		t.Fatalf("Search second page cursor = %+v, want no cursor", second.GetNextCursor())
	}
}

func TestServerSearchDefaultLimit(t *testing.T) {
	t.Parallel()

	documents := make([]store.Document, 0, DefaultLimit+1)
	chunks := make([]store.Chunk, 0, DefaultLimit+1)

	for i := range DefaultLimit + 1 {
		id := fmt.Sprintf("doc-%02d", i)
		documents = append(documents, store.Document{
			Service: store.ServiceFiles,
			ID:      id,
			Version: "1",
		})
		chunks = append(chunks, store.Chunk{
			Service:   store.ServiceFiles,
			ID:        id,
			Ordinal:   0,
			Text:      fmt.Sprintf("chunk %d", i),
			Embedding: testVector(1, 0),
		})
	}

	st := store.NewMem(documents, chunks)
	emb := &fakeEmbedder{
		embeddings: []embed.Embedding{{Text: "query: cat", Vector: testVector(1, 0)}},
	}

	client := newTestClient(t, st, emb)
	ctx := context.Background()

	first, err := client.Search(ctx, &searchpb.SearchRequest{
		Service: searchpb.Service_SERVICE_FILES,
		Query:   testQuery,
	})
	if err != nil {
		t.Fatalf("Search default limit: %v", err)
	}

	if len(first.GetHits()) != DefaultLimit {
		t.Fatalf("Search default limit = %d hits, want %d", len(first.GetHits()), DefaultLimit)
	}

	if first.GetNextCursor().GetToken() == "" {
		t.Fatalf("Search default limit cursor = %q, want a token", first.GetNextCursor().GetToken())
	}

	second, err := client.Search(ctx, &searchpb.SearchRequest{
		Service: searchpb.Service_SERVICE_FILES,
		Query:   testQuery,
		Pagination: &searchpb.Pagination{
			Mode: &searchpb.Pagination_Cursor{Cursor: first.GetNextCursor()},
		},
	})
	if err != nil {
		t.Fatalf("Search default limit second page: %v", err)
	}

	if len(second.GetHits()) != 1 || second.GetNextCursor() != nil {
		t.Fatalf("Search default limit second page = %+v, want one hit and no cursor", second.GetHits())
	}
}

func TestServerSearchTextCap(t *testing.T) {
	t.Parallel()

	text := strings.Repeat("a", 254) + "\xc3\xa9" + "b"

	st := store.NewMem(
		[]store.Document{{
			Service: store.ServiceFiles,
			ID:      "a",
			Version: "1",
		}},
		[]store.Chunk{{
			Service:   store.ServiceFiles,
			ID:        "a",
			Ordinal:   0,
			Text:      text,
			Embedding: testVector(1, 0),
		}},
	)
	emb := &fakeEmbedder{
		embeddings: []embed.Embedding{{Text: "query: cat", Vector: testVector(1, 0)}},
	}

	client := newTestClient(t, st, emb)

	response, err := client.Search(context.Background(), &searchpb.SearchRequest{
		Service: searchpb.Service_SERVICE_FILES,
		Query:   testQuery,
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	hits := response.GetHits()
	if len(hits) != 1 {
		t.Fatalf("Search hits = %+v, want one hit", hits)
	}

	want := strings.Repeat("a", 254)
	if hits[0].GetText() != want {
		t.Fatalf("Search text = %q, want %q", hits[0].GetText(), want)
	}

	if !utf8.ValidString(hits[0].GetText()) {
		t.Fatalf("Search text = %q, want valid UTF-8", hits[0].GetText())
	}
}

func newTestStore(t *testing.T) *store.Mem {
	t.Helper()

	return store.NewMem(
		[]store.Document{
			{
				Service:    store.ServiceFiles,
				ID:         "a",
				Version:    "1",
				Properties: []byte(`{"path":"/a.txt","kind":"text"}`),
				Ref:        []byte(`{"node_id":3}`),
			},
			{
				Service:    store.ServiceFiles,
				ID:         "b",
				Version:    "1",
				Properties: []byte(`{"path":"/b.txt","kind":"binary"}`),
				Ref:        []byte(`{"node_id":4}`),
			},
		},
		[]store.Chunk{
			{
				Service:   store.ServiceFiles,
				ID:        "a",
				Ordinal:   0,
				Text:      "the cat",
				Embedding: testVector(1, 0),
				Position:  []byte(`{"line":1}`),
			},
			{
				Service:   store.ServiceFiles,
				ID:        "b",
				Ordinal:   0,
				Text:      "a cat naps",
				Embedding: testVector(0, 1),
				Position:  []byte(`{"line":2}`),
			},
		},
	)
}

type fakeEmbedder struct {
	kind       embed.EmbeddingKind
	text       string
	embeddings []embed.Embedding
	err        error
}

// Embed implements Embedder.
func (f *fakeEmbedder) Embed(
	_ context.Context,
	kind embed.EmbeddingKind,
	text string,
) ([]embed.Embedding, error) {
	f.kind = kind
	f.text = text

	return f.embeddings, f.err
}

func newTestClient(t *testing.T, st store.Store, emb *fakeEmbedder) searchpb.SearchClient {
	t.Helper()

	return searchpb.NewSearchClient(newTestConn(t, st, emb))
}

func newTestConn(t *testing.T, st store.Store, emb *fakeEmbedder) *grpcpkg.ClientConn {
	t.Helper()

	service := &Search{
		logger:   slog.New(slog.DiscardHandler),
		store:    st,
		embedder: emb,
	}
	service.metrics.initMetrics()

	listener := bufconn.Listen(1 << 20)
	server := grpcpkg.NewServer(grpcpkg.ForceServerCodec(vtcodec.Codec{}))
	service.Register(server)

	go func() {
		if err := server.Serve(listener); err != nil {
			t.Logf("gRPC server stopped: %v", err)
		}
	}()

	conn, err := grpcpkg.NewClient(
		"passthrough:///bufconn",
		grpcpkg.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpcpkg.WithTransportCredentials(insecure.NewCredentials()),
		grpcpkg.WithDefaultCallOptions(grpcpkg.ForceCodec(vtcodec.Codec{})),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	t.Cleanup(func() {
		_ = conn.Close()

		server.Stop()

		_ = listener.Close()
	})

	return conn
}

func testVector(first, second float32) []float32 {
	vector := make([]float32, store.EmbeddingDimensions)
	vector[0] = first
	vector[1] = second

	return vector
}

// Ensure *fakeEmbedder implements Embedder.
var _ Embedder = (*fakeEmbedder)(nil)
