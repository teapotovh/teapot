package search

import (
	"context"
	"fmt"
	"log/slog"

	"google.golang.org/grpc"

	"github.com/teapotovh/teapot/lib/embed"
	"github.com/teapotovh/teapot/lib/grpcsrv"
	"github.com/teapotovh/teapot/lib/run"
	searchpb "github.com/teapotovh/teapot/proto/search"
	"github.com/teapotovh/teapot/service/search/store"
)

const (
	// DefaultLimit is the number of hits returned when a request has no limit.
	DefaultLimit = 20
	// MaxLimit is the maximum number of hits one search returns.
	MaxLimit = 100
)

// Embedder generates embeddings from text.
type Embedder interface {
	run.Runnable
	// EmbedQuery returns the embedding of a query.
	EmbedQuery(ctx context.Context, text string) (embed.Embedding, error)
}

// Config is the configuration for the search service.
type Config struct {
	// Store is the search store configuration.
	Store store.StoreConfig
	// Embed is the embed client configuration.
	Embed embed.Config
}

// Search is the search service.
type Search struct {
	logger *slog.Logger

	store    store.Store
	embedder Embedder

	metrics metrics
}

// NewSearch creates the search service.
func NewSearch(config Config, logger *slog.Logger) (*Search, error) {
	embedder, err := embed.NewClient(config.Embed)
	if err != nil {
		return nil, fmt.Errorf("error while creating the embed client: %w", err)
	}

	st, err := store.NewStore(config.Store, logger.With("component", "store"))
	if err != nil {
		return nil, err
	}

	s := Search{
		logger:   logger,
		store:    st,
		embedder: embedder,
	}

	s.metrics.initMetrics()

	return &s, nil
}

// Register implements grpcsrv.GRPCService.
func (s *Search) Register(server *grpc.Server) {
	srv := &Server{service: s}
	searchpb.RegisterRetrieverServer(server, srv)
	searchpb.RegisterIndexerServer(server, srv)
}

// Run implements run.Runnable.
func (s *Search) Run(step run.Step) error {
	step.Add("store", s.store)
	step.Add("embed", s.embedder)
	step.Wait()
	step.Notify()

	<-step.Context().Done()

	return nil
}

// Ensure *Search implements grpcsrv.GRPCService.
var _ grpcsrv.GRPCService = (*Search)(nil)

// Ensure *Search implements run.Runnable.
var _ run.Runnable = (*Search)(nil)
