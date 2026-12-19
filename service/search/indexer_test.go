package search

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	searchpb "github.com/teapotovh/teapot/proto/search"
	"github.com/teapotovh/teapot/service/search/store"
)

const testDocumentID = "doc"

func TestServerIndexer(t *testing.T) {
	t.Parallel()

	st := store.NewMem(nil, nil)
	client := searchpb.NewIndexerClient(newTestConn(t, st, &fakeEmbedder{}))
	ctx := context.Background()

	identifier := &searchpb.Identifier{
		Service: searchpb.Service_SERVICE_FILES,
		Id:      testDocumentID,
	}

	_, err := client.Version(ctx, &searchpb.VersionRequest{Identifier: identifier})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("Version missing document error = %v, want not found", err)
	}

	properties, err := structpb.NewStruct(map[string]any{"path": "/doc.txt"})
	if err != nil {
		t.Fatalf("NewStruct: %v", err)
	}

	ref, err := structpb.NewStruct(map[string]any{"nodeId": 3})
	if err != nil {
		t.Fatalf("NewStruct: %v", err)
	}

	position, err := structpb.NewStruct(map[string]any{"start": 0, "end": 5})
	if err != nil {
		t.Fatalf("NewStruct: %v", err)
	}

	_, err = client.Put(ctx, &searchpb.PutRequest{
		Identifier: identifier,
		Document: &searchpb.Document{
			Version:    "v1",
			Properties: properties,
			Ref:        ref,
		},
		Chunks: []*searchpb.Chunk{{
			Ordinal:   0,
			Text:      "hello",
			Embedding: testVector(1, 0),
			Position:  position,
		}},
	})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}

	response, err := client.Version(ctx, &searchpb.VersionRequest{Identifier: identifier})
	if err != nil {
		t.Fatalf("Version: %v", err)
	}

	if response.GetVersion() != "v1" {
		t.Fatalf("Version = %q, want v1", response.GetVersion())
	}

	hits, err := st.Search(ctx, store.ServiceFiles, testVector(1, 0), nil, 10, 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if len(hits) != 1 || hits[0].ID != testDocumentID || hits[0].Text != "hello" ||
		string(hits[0].Properties) != `{"path":"/doc.txt"}` ||
		string(hits[0].Ref) != `{"nodeId":3}` ||
		string(hits[0].Position) != `{"end":5,"start":0}` {
		t.Fatalf("Search hits = %+v, want the stored document chunk", hits)
	}

	_, err = client.Put(ctx, &searchpb.PutRequest{
		Identifier: identifier,
		Document:   &searchpb.Document{Version: "v2"},
	})
	if err != nil {
		t.Fatalf("Put without chunks: %v", err)
	}

	response, err = client.Version(ctx, &searchpb.VersionRequest{Identifier: identifier})
	if err != nil {
		t.Fatalf("Version updated document: %v", err)
	}

	if response.GetVersion() != "v2" {
		t.Fatalf("Version updated version = %q, want v2", response.GetVersion())
	}

	hits, err = st.Search(ctx, store.ServiceFiles, testVector(1, 0), nil, 10, 0)
	if err != nil {
		t.Fatalf("Search after chunk removal: %v", err)
	}

	if len(hits) != 0 {
		t.Fatalf("Search after chunk removal = %+v, want no hits", hits)
	}

	if _, err := client.Delete(ctx, &searchpb.DeleteRequest{Identifier: identifier}); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	_, err = client.Version(ctx, &searchpb.VersionRequest{Identifier: identifier})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("Version deleted document error = %v, want not found", err)
	}

	_, err = client.Put(ctx, &searchpb.PutRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("Put without document error = %v, want invalid argument", err)
	}

	_, err = client.Version(ctx, &searchpb.VersionRequest{
		Identifier: &searchpb.Identifier{
			Service: searchpb.Service_SERVICE_UNSPECIFIED,
			Id:      testDocumentID,
		},
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("Version invalid service error = %v, want invalid argument", err)
	}
}
