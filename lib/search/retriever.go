package search

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/teapotovh/teapot/lib/grpcclnt"
	"github.com/teapotovh/teapot/lib/run"
	searchpb "github.com/teapotovh/teapot/proto/search"
)

// ErrInvalidConfig reports an invalid client config.
var ErrInvalidConfig = errors.New("invalid config")

// Config configures a search client.
type Config struct {
	// Address is the gRPC address of the search service.
	Address string
}

// Retriever is a client for searching the retriever service.
type Retriever struct {
	*grpcclnt.Client[searchpb.RetrieverClient]

	logger *slog.Logger
}

// NewRetriever creates a retriever client.
func NewRetriever(config Config, logger *slog.Logger) (*Retriever, error) {
	if config.Address == "" {
		return nil, fmt.Errorf("%w: missing address", ErrInvalidConfig)
	}

	return &Retriever{
		Client: grpcclnt.NewClient(config.Address, searchpb.NewRetrieverClient),
		logger: logger,
	}, nil
}

// Search returns the hits of a query.
func (s *Retriever) Search(ctx context.Context, query Query) (Results, error) {
	properties, err := rawToStruct(query.Properties)
	if err != nil {
		return Results{}, fmt.Errorf("error while encoding search properties: %w", err)
	}

	request := &searchpb.SearchRequest{
		Service:    searchpb.Service(query.Service),
		Query:      query.Text,
		Properties: properties,
	}

	switch {
	case query.Cursor.Cursor != nil:
		request.Pagination = &searchpb.Pagination{
			Mode: &searchpb.Pagination_Cursor{
				Cursor: &searchpb.Cursor{Token: *query.Cursor.Cursor},
			},
		}
	case query.Cursor.Limit != nil:
		request.Pagination = &searchpb.Pagination{
			Mode: &searchpb.Pagination_Limit{Limit: uint32(*query.Cursor.Limit)}, //nolint:gosec
		}
	}

	response, err := s.API().Search(ctx, request)
	if err != nil {
		return Results{}, fmt.Errorf("error while searching: %w", err)
	}

	results := Results{Hits: make([]Hit, 0, len(response.GetHits()))}

	for _, hit := range response.GetHits() {
		out, err := fromHit(hit)
		if err != nil {
			return Results{}, err
		}

		results.Hits = append(results.Hits, out)
	}

	if cursor := response.GetNextCursor(); cursor != nil {
		next := cursor.GetToken()
		results.Cursor.Cursor = &next
	}

	return results, nil
}

func fromHit(hit *searchpb.Hit) (Hit, error) {
	properties, err := structToRaw(hit.GetProperties())
	if err != nil {
		return Hit{}, fmt.Errorf("error while decoding hit properties: %w", err)
	}

	ref, err := structToRaw(hit.GetRef())
	if err != nil {
		return Hit{}, fmt.Errorf("error while decoding hit ref: %w", err)
	}

	position, err := structToRaw(hit.GetPosition())
	if err != nil {
		return Hit{}, fmt.Errorf("error while decoding hit position: %w", err)
	}

	return Hit{
		ID:         hit.GetId(),
		Text:       hit.GetText(),
		Properties: properties,
		Ref:        ref,
		Position:   position,
		Score:      hit.GetScore(),
	}, nil
}

// Ensure *Retriever implements run.Runnable.
var _ run.Runnable = (*Retriever)(nil)
