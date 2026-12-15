package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/teapotovh/teapot/lib/grpcerror"
	searchpb "github.com/teapotovh/teapot/proto/search"
	"github.com/teapotovh/teapot/service/embed"
	"github.com/teapotovh/teapot/service/search/store"
)

const maxHitTextBytes = 255

var (
	// ErrEmptyQuery reports a search request without text.
	ErrEmptyQuery = errors.New("query is empty")
	// ErrInvalidService reports a service that is not supported.
	ErrInvalidService = errors.New("invalid service")
	// ErrUnexpectedEmbeddings reports an unexpected number of query embeddings.
	ErrUnexpectedEmbeddings = errors.New("unexpected number of embeddings")
)

// Server implements the search gRPC service.
type Server struct {
	service *Search
}

// Search implements search.SearchServer.
func (s *Server) Search(
	ctx context.Context,
	request *searchpb.SearchRequest,
) (*searchpb.SearchResponse, error) {
	query := request.GetQuery()
	if query == "" {
		return nil, grpcerror.Wrap(codes.InvalidArgument, ErrEmptyQuery)
	}

	service, err := toService(request.GetService())
	if err != nil {
		return nil, grpcerror.Wrap(codes.InvalidArgument, err)
	}

	bounds, err := pageBounds(request.GetPagination())
	if err != nil {
		return nil, grpcerror.Wrap(codes.InvalidArgument, err)
	}

	filterJSON, err := propertiesJSON(request.GetProperties())
	if err != nil {
		return nil, grpcerror.Wrap(codes.InvalidArgument, err)
	}

	start := time.Now()

	embeddings, err := s.service.embedder.Embed(ctx, embed.EmbeddingKindQuery, query)
	if err != nil {
		s.service.metrics.observeQuery(start, err)

		if _, ok := status.FromError(err); ok {
			return nil, err
		}

		return nil, grpcerror.Wrap(codes.Internal, err)
	}

	if len(embeddings) != 1 {
		err := fmt.Errorf("%w: expected 1 query embedding, got %d", ErrUnexpectedEmbeddings, len(embeddings))
		s.service.metrics.observeQuery(start, err)

		return nil, grpcerror.Wrap(codes.Internal, err)
	}

	hits, err := s.service.store.Search(
		ctx,
		service,
		embeddings[0].Vector,
		filterJSON,
		bounds.Limit+1,
		bounds.Offset,
	)
	s.service.metrics.observeQuery(start, err)

	if err != nil {
		if _, ok := status.FromError(err); ok {
			return nil, err
		}

		return nil, grpcerror.Wrap(codes.Internal, err)
	}

	hasMore := len(hits) > bounds.Limit
	if hasMore {
		hits = hits[:bounds.Limit]
	}

	response := searchpb.SearchResponse{
		Hits: make([]*searchpb.Hit, 0, len(hits)),
	}

	for _, hit := range hits {
		converted, err := toHit(hit)
		if err != nil {
			return nil, grpcerror.Wrap(codes.Internal, err)
		}

		response.Hits = append(response.Hits, converted)
	}

	if hasMore {
		bounds.Offset += len(hits)

		token, err := bounds.token()
		if err != nil {
			return nil, grpcerror.Wrap(codes.Internal, err)
		}

		response.NextCursor = &searchpb.Cursor{Token: token}
	}

	return &response, nil
}

func toService(service searchpb.Service) (store.Service, error) {
	switch service {
	case searchpb.Service_SERVICE_FILES:
		return store.ServiceFiles, nil
	case searchpb.Service_SERVICE_UNSPECIFIED:
		return store.ServiceUnspecified, ErrInvalidService
	default:
		return store.ServiceUnspecified, ErrInvalidService
	}
}

func pageBounds(pagination *searchpb.Pagination) (cursor, error) {
	if pagination == nil {
		return cursor{Limit: DefaultLimit}, nil
	}

	if pagination.GetCursor() != nil {
		decoded, err := parseCursor(pagination.GetCursor().GetToken())
		if err != nil {
			return cursor{}, err
		}

		decoded.Limit = min(decoded.Limit, MaxLimit)

		return decoded, nil
	}

	if pagination.GetLimit() > 0 {
		return cursor{Limit: min(int(pagination.GetLimit()), MaxLimit)}, nil
	}

	return cursor{Limit: DefaultLimit}, nil
}

func propertiesJSON(properties *structpb.Struct) (json.RawMessage, error) {
	if properties == nil {
		return nil, nil
	}

	raw, err := json.Marshal(properties.AsMap())
	if err != nil {
		return nil, fmt.Errorf("error while encoding properties: %w", err)
	}

	return raw, nil
}

func toHit(hit store.Hit) (*searchpb.Hit, error) {
	properties, err := toStruct(hit.Properties)
	if err != nil {
		return nil, err
	}

	ref, err := toStruct(hit.Ref)
	if err != nil {
		return nil, err
	}

	position, err := toStruct(hit.Position)
	if err != nil {
		return nil, err
	}

	return &searchpb.Hit{
		Id:         hit.ID,
		Text:       capText(hit.Text),
		Properties: properties,
		Ref:        ref,
		Position:   position,
		Score:      hit.Score,
	}, nil
}

func toStruct(raw json.RawMessage) (*structpb.Struct, error) {
	if len(raw) == 0 {
		return &structpb.Struct{}, nil
	}

	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("error while decoding JSON: %w", err)
	}

	return structpb.NewStruct(value)
}

func capText(text string) string {
	if len(text) <= maxHitTextBytes {
		return text
	}

	cut := maxHitTextBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}

	return text[:cut]
}

// Ensure *Server implements search.SearchServer.
var _ searchpb.SearchServer = (*Server)(nil)
