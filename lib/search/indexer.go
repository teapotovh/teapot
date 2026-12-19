package search

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/teapotovh/teapot/lib/grpcclnt"
	"github.com/teapotovh/teapot/lib/run"
	searchpb "github.com/teapotovh/teapot/proto/search"
)

// ErrNotFound reports a missing document in the search index.
var ErrNotFound = errors.New("not found")

// Indexer is a client for writing the search index.
type Indexer struct {
	*grpcclnt.Client[searchpb.IndexerClient]

	logger *slog.Logger
}

// NewIndexer creates an index client.
func NewIndexer(config Config, logger *slog.Logger) (*Indexer, error) {
	if config.Address == "" {
		return nil, fmt.Errorf("%w: missing address", ErrInvalidConfig)
	}

	return &Indexer{
		Client: grpcclnt.NewClient(config.Address, searchpb.NewIndexerClient),
		logger: logger,
	}, nil
}

// Version returns the version of a document.
func (i *Indexer) Version(ctx context.Context, identifier Identifier) (string, error) {
	response, err := i.API().Version(ctx, &searchpb.VersionRequest{
		Identifier: toIdentifier(identifier),
	})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return "", fmt.Errorf("%w: %w", ErrNotFound, err)
		}

		return "", fmt.Errorf("error while reading document version for %q: %w", identifier.ID, err)
	}

	return response.GetVersion(), nil
}

// Put stores a document and replaces its chunks.
func (i *Indexer) Put(
	ctx context.Context,
	identifier Identifier,
	document Document,
	chunks []Chunk,
) error {
	properties, err := rawToStruct(document.Properties)
	if err != nil {
		return fmt.Errorf("error while encoding document properties: %w", err)
	}

	ref, err := rawToStruct(document.Ref)
	if err != nil {
		return fmt.Errorf("error while encoding document ref: %w", err)
	}

	protoChunks := make([]*searchpb.Chunk, 0, len(chunks))

	for _, chunk := range chunks {
		position, err := rawToStruct(chunk.Position)
		if err != nil {
			return fmt.Errorf("error while encoding chunk position: %w", err)
		}

		protoChunks = append(protoChunks, &searchpb.Chunk{
			Ordinal:   int32(chunk.Ordinal), //nolint:gosec
			Text:      chunk.Text,
			Embedding: chunk.Embedding,
			Position:  position,
		})
	}

	_, err = i.API().Put(ctx, &searchpb.PutRequest{
		Identifier: toIdentifier(identifier),
		Document: &searchpb.Document{
			Version:    document.Version,
			Properties: properties,
			Ref:        ref,
		},
		Chunks: protoChunks,
	})
	if err != nil {
		return fmt.Errorf("error while storing document %q: %w", identifier.ID, err)
	}

	return nil
}

// Delete removes a document.
func (i *Indexer) Delete(ctx context.Context, identifier Identifier) error {
	_, err := i.API().Delete(ctx, &searchpb.DeleteRequest{
		Identifier: toIdentifier(identifier),
	})
	if err != nil {
		return fmt.Errorf("error while deleting document %q: %w", identifier.ID, err)
	}

	return nil
}

// Ensure *Indexer implements run.Runnable.
var _ run.Runnable = (*Indexer)(nil)
