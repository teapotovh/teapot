package search

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/teapotovh/teapot/lib/grpcclnt"
	"github.com/teapotovh/teapot/lib/run"
	searchpb "github.com/teapotovh/teapot/proto/search"
)

const testAddress = "search.test:8147"

func TestClientConfig(t *testing.T) {
	t.Parallel()

	if _, err := NewRetriever(Config{}, slog.New(slog.DiscardHandler)); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewRetriever error = %v, want %v", err, ErrInvalidConfig)
	}

	if _, err := NewIndexer(Config{}, slog.New(slog.DiscardHandler)); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewIndexer error = %v, want %v", err, ErrInvalidConfig)
	}

	if _, err := NewRetriever(Config{Address: testAddress}, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("NewRetriever: %v", err)
	}

	if _, err := NewIndexer(Config{Address: testAddress}, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("NewIndexer: %v", err)
	}
}

func TestClientFlagSets(t *testing.T) {
	t.Parallel()

	_, getRetrieverConfig := RetrieverFlagSet()
	if got := getRetrieverConfig().Address; got != "127.0.0.1:8147" {
		t.Fatalf("retriever default address = %q, want 127.0.0.1:8147", got)
	}

	_, getIndexerConfig := IndexerFlagSet()
	if got := getIndexerConfig().Address; got != "127.0.0.1:8147" {
		t.Fatalf("indexer default address = %q, want 127.0.0.1:8147", got)
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()

	properties := testStruct(t, map[string]any{"path": "/a.txt"})
	ref := testStruct(t, map[string]any{"nodeId": 3})
	position := testStruct(t, map[string]any{"start": 0, "end": 3})

	calls := 0
	client := &fakeRetrieverClient{
		search: func(_ context.Context, request *searchpb.SearchRequest) (*searchpb.SearchResponse, error) {
			calls++

			if request.GetService() != searchpb.Service_SERVICE_FILES || request.GetQuery() != "cat" {
				t.Fatalf("Search request = %+v, want files query cat", request)
			}

			switch calls {
			case 1:
				if request.GetProperties().AsMap()["kind"] != "text" {
					t.Fatalf("Search properties = %+v, want kind text", request.GetProperties())
				}

				if request.GetPagination().GetLimit() != 5 || request.GetPagination().GetCursor() != nil {
					t.Fatalf("Search pagination = %+v, want limit 5", request.GetPagination())
				}
			case 2:
				if request.GetPagination().GetCursor().GetToken() != "next" {
					t.Fatalf("Search pagination = %+v, want cursor next", request.GetPagination())
				}
			case 3:
				if request.GetPagination() != nil {
					t.Fatalf("Search pagination = %+v, want nil", request.GetPagination())
				}
			}

			response := &searchpb.SearchResponse{
				Hits: []*searchpb.Hit{{
					Id:         "doc",
					Text:       "the cat",
					Properties: properties,
					Ref:        ref,
					Position:   position,
					Score:      0.75,
				}},
			}

			if calls < 3 {
				response.NextCursor = &searchpb.Cursor{Token: "next"}
			}

			return response, nil
		},
	}

	retriever := newRetriever(client, slog.New(slog.DiscardHandler))

	results, err := retriever.Search(context.Background(), Query{
		Service:    ServiceFiles,
		Text:       "cat",
		Properties: json.RawMessage(`{"kind":"text"}`),
		Cursor:     NewLimitCursor(5),
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if len(results.Hits) != 1 {
		t.Fatalf("Search hits = %+v, want one hit", results.Hits)
	}

	hit := results.Hits[0]
	if hit.ID != "doc" || hit.Text != "the cat" || hit.Score != 0.75 ||
		string(hit.Properties) != `{"path":"/a.txt"}` ||
		string(hit.Ref) != `{"nodeId":3}` ||
		string(hit.Position) != `{"end":3,"start":0}` {
		t.Fatalf("Search hit = %+v, want decoded fields", hit)
	}

	if results.Cursor.Last() || results.Cursor.Cursor == nil || *results.Cursor.Cursor != "next" {
		t.Fatalf("Search cursor = %+v, want next", results.Cursor)
	}

	_, err = retriever.Search(context.Background(), Query{
		Service: ServiceFiles,
		Text:    "cat",
		Cursor: Cursor{
			Cursor: results.Cursor.Cursor,
		},
	})
	if err != nil {
		t.Fatalf("Search with cursor: %v", err)
	}

	last, err := retriever.Search(context.Background(), Query{
		Service: ServiceFiles,
		Text:    "cat",
	})
	if err != nil {
		t.Fatalf("Search without cursor: %v", err)
	}

	if !last.Cursor.Last() {
		t.Fatalf("Search last cursor = %+v, want last page", last.Cursor)
	}
}

func TestIndexer(t *testing.T) {
	t.Parallel()

	identifier := Identifier{Service: ServiceFiles, ID: "blob-key"}

	var putRequest *searchpb.PutRequest

	client := &fakeIndexerClient{
		version: func(_ context.Context, request *searchpb.VersionRequest) (*searchpb.VersionResponse, error) {
			if request.GetIdentifier().GetService() != searchpb.Service_SERVICE_FILES ||
				request.GetIdentifier().GetId() != identifier.ID {
				t.Fatalf("Version request = %+v, want files identifier %q", request, identifier.ID)
			}

			return &searchpb.VersionResponse{Version: "etag"}, nil
		},
		put: func(_ context.Context, request *searchpb.PutRequest) (*searchpb.PutResponse, error) {
			putRequest = request

			return &searchpb.PutResponse{}, nil
		},
		remove: func(_ context.Context, request *searchpb.DeleteRequest) (*searchpb.DeleteResponse, error) {
			if request.GetIdentifier().GetId() != identifier.ID {
				t.Fatalf("Delete request = %+v, want identifier %q", request, identifier.ID)
			}

			return &searchpb.DeleteResponse{}, nil
		},
	}

	indexer := newIndexer(client, slog.New(slog.DiscardHandler))

	version, err := indexer.Version(context.Background(), identifier)
	if err != nil || version != "etag" {
		t.Fatalf("Version = %q, %v, want etag", version, err)
	}

	err = indexer.Put(
		context.Background(),
		identifier,
		Document{
			Version:    "etag",
			Properties: json.RawMessage(`{"path":"/a.txt"}`),
			Ref:        json.RawMessage(`{"nodeId":3}`),
		},
		[]Chunk{{
			Ordinal:   2,
			Text:      "hello",
			Embedding: []float32{0.5, 0.25},
			Position:  json.RawMessage(`{"start":1,"end":6}`),
		}},
	)
	if err != nil {
		t.Fatalf("Put: %v", err)
	}

	if putRequest.GetIdentifier().GetId() != identifier.ID ||
		putRequest.GetDocument().GetVersion() != "etag" ||
		putRequest.GetDocument().GetProperties().AsMap()["path"] != "/a.txt" ||
		putRequest.GetDocument().GetRef().AsMap()["nodeId"] != float64(3) {
		t.Fatalf("Put request = %+v, want document metadata", putRequest)
	}

	if len(putRequest.GetChunks()) != 1 {
		t.Fatalf("Put chunks = %+v, want one chunk", putRequest.GetChunks())
	}

	chunk := putRequest.GetChunks()[0]
	if chunk.GetOrdinal() != 2 || chunk.GetText() != "hello" ||
		len(chunk.GetEmbedding()) != 2 || chunk.GetEmbedding()[0] != 0.5 ||
		chunk.GetPosition().AsMap()["start"] != float64(1) {
		t.Fatalf("Put chunk = %+v, want encoded chunk", chunk)
	}

	if err := indexer.Delete(context.Background(), identifier); err != nil {
		t.Fatalf("Delete: %v", err)
	}
}

func TestIndexerNotFound(t *testing.T) {
	t.Parallel()

	client := &fakeIndexerClient{
		version: func(context.Context, *searchpb.VersionRequest) (*searchpb.VersionResponse, error) {
			return nil, status.Error(codes.NotFound, "missing")
		},
	}

	indexer := newIndexer(client, slog.New(slog.DiscardHandler))

	_, err := indexer.Version(context.Background(), Identifier{Service: ServiceFiles, ID: "missing"})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Version error = %v, want %v", err, ErrNotFound)
	}
}

func newRetriever(client searchpb.RetrieverClient, logger *slog.Logger) *Retriever {
	grpcClient := grpcclnt.NewClient("127.0.0.1:1", func(grpc.ClientConnInterface) searchpb.RetrieverClient {
		return client
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := grpcClient.Run(&fakeStep{ctx: ctx}); err != nil {
		panic(err)
	}

	return &Retriever{Client: grpcClient, logger: logger}
}

func newIndexer(client searchpb.IndexerClient, logger *slog.Logger) *Indexer {
	grpcClient := grpcclnt.NewClient("127.0.0.1:1", func(grpc.ClientConnInterface) searchpb.IndexerClient {
		return client
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := grpcClient.Run(&fakeStep{ctx: ctx}); err != nil {
		panic(err)
	}

	return &Indexer{Client: grpcClient, logger: logger}
}

type fakeStep struct {
	ctx context.Context
}

// Context implements run.Step.
func (s *fakeStep) Context() context.Context {
	return s.ctx
}

func (s *fakeStep) Notify() {}

func (s *fakeStep) Add(string, run.Runnable) {}

func (s *fakeStep) Wait() {}

func testStruct(t *testing.T, value map[string]any) *structpb.Struct {
	t.Helper()

	object, err := structpb.NewStruct(value)
	if err != nil {
		t.Fatalf("NewStruct: %v", err)
	}

	return object
}

type fakeRetrieverClient struct {
	search func(context.Context, *searchpb.SearchRequest) (*searchpb.SearchResponse, error)
}

// Search implements searchpb.RetrieverClient.
func (f *fakeRetrieverClient) Search(
	ctx context.Context,
	request *searchpb.SearchRequest,
	_ ...grpc.CallOption,
) (*searchpb.SearchResponse, error) {
	return f.search(ctx, request)
}

type fakeIndexerClient struct {
	version func(context.Context, *searchpb.VersionRequest) (*searchpb.VersionResponse, error)
	put     func(context.Context, *searchpb.PutRequest) (*searchpb.PutResponse, error)
	remove  func(context.Context, *searchpb.DeleteRequest) (*searchpb.DeleteResponse, error)
}

// Version implements searchpb.IndexerClient.
func (f *fakeIndexerClient) Version(
	ctx context.Context,
	request *searchpb.VersionRequest,
	_ ...grpc.CallOption,
) (*searchpb.VersionResponse, error) {
	return f.version(ctx, request)
}

// Put implements searchpb.IndexerClient.
func (f *fakeIndexerClient) Put(
	ctx context.Context,
	request *searchpb.PutRequest,
	_ ...grpc.CallOption,
) (*searchpb.PutResponse, error) {
	return f.put(ctx, request)
}

// Delete implements searchpb.IndexerClient.
func (f *fakeIndexerClient) Delete(
	ctx context.Context,
	request *searchpb.DeleteRequest,
	_ ...grpc.CallOption,
) (*searchpb.DeleteResponse, error) {
	return f.remove(ctx, request)
}
