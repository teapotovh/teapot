package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
)

var (
	// ErrInvalidBackend reports an unknown store backend.
	ErrInvalidBackend = errors.New("invalid backend")
	// ErrInvalidChunk reports a chunk that does not belong to its document.
	ErrInvalidChunk = errors.New("invalid chunk")
	// ErrNotFound reports a missing document.
	ErrNotFound = errors.New("document not found")
)

// StoreConfig is the configuration for the search store.
type StoreConfig struct {
	// Timeout is the timeout for the store connection setup.
	Timeout time.Duration
	// Type is the type of store backend.
	Type string
	// URL is the PostgreSQL connection string.
	URL string
}

// Store is the search index store.
type Store interface {
	run.Runnable
	observability.Metrics
	observability.ReadinessChecks

	// Ping checks that the store can reach the database.
	Ping(ctx context.Context) error
	// Search returns the hits for a vector, ordered by cosine distance.
	Search(
		ctx context.Context,
		service Service,
		vector []float32,
		properties json.RawMessage,
		limit, offset int,
	) ([]Hit, error)
	// Version returns the version of a document. It returns ErrNotFound if the document is missing.
	Version(ctx context.Context, service Service, id string) (string, error)
	// Put stores a document and replaces its chunks in one transaction.
	Put(ctx context.Context, document Document, chunks []Chunk) error
	// Delete removes one document of service.
	Delete(ctx context.Context, service Service, id string) error
}

func validateChunks(document Document, chunks []Chunk) error {
	for _, chunk := range chunks {
		if chunk.Service != document.Service || chunk.ID != document.ID {
			return fmt.Errorf("chunk %d of document %q: %w", chunk.Ordinal, document.ID, ErrInvalidChunk)
		}
	}

	return nil
}

// NewStore creates a store from its configuration.
func NewStore(config StoreConfig, logger *slog.Logger) (Store, error) {
	ctx, cancel := context.WithTimeout(context.Background(), config.Timeout)
	defer cancel()

	switch config.Type {
	case "mem":
		return NewMem(nil, nil), nil
	case "psql":
		return NewPSQL(ctx, config.URL, logger.With("store", "psql"))
	default:
		return nil, fmt.Errorf("error instantiating store of type %q: %w", config.Type, ErrInvalidBackend)
	}
}
