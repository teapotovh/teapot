package search

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"

	"github.com/teapotovh/teapot/lib/grpcerror"
	searchpb "github.com/teapotovh/teapot/proto/search"
	"github.com/teapotovh/teapot/service/search/store"
)

// ErrMissingDocument reports a Put request without a document.
var ErrMissingDocument = errors.New("document is required")

// Version implements search.IndexerServer.
func (s *Server) Version(
	ctx context.Context,
	request *searchpb.VersionRequest,
) (*searchpb.VersionResponse, error) {
	identifier := request.GetIdentifier()

	service, err := toService(identifier.GetService())
	if err != nil {
		return nil, grpcerror.Wrap(codes.InvalidArgument, err)
	}

	version, err := s.service.store.Version(ctx, service, identifier.GetId())
	if err != nil {
		err = fmt.Errorf("error while reading document version for %q: %w", identifier.GetId(), err)

		if errors.Is(err, store.ErrNotFound) {
			return nil, grpcerror.Wrap(codes.NotFound, err)
		}

		return nil, grpcerror.Wrap(codes.Internal, err)
	}

	return &searchpb.VersionResponse{Version: version}, nil
}

// Put implements search.IndexerServer.
func (s *Server) Put(
	ctx context.Context,
	request *searchpb.PutRequest,
) (*searchpb.PutResponse, error) {
	document := request.GetDocument()
	if document == nil {
		return nil, grpcerror.Wrap(codes.InvalidArgument, ErrMissingDocument)
	}

	identifier := request.GetIdentifier()

	service, err := toService(identifier.GetService())
	if err != nil {
		return nil, grpcerror.Wrap(codes.InvalidArgument, err)
	}

	properties, err := propertiesJSON(document.GetProperties())
	if err != nil {
		return nil, grpcerror.Wrap(
			codes.InvalidArgument,
			fmt.Errorf("error while reading document properties: %w", err),
		)
	}

	ref, err := propertiesJSON(document.GetRef())
	if err != nil {
		return nil, grpcerror.Wrap(
			codes.InvalidArgument,
			fmt.Errorf("error while reading document ref: %w", err),
		)
	}

	chunks := make([]store.Chunk, 0, len(request.GetChunks()))

	for _, chunk := range request.GetChunks() {
		position, err := propertiesJSON(chunk.GetPosition())
		if err != nil {
			return nil, grpcerror.Wrap(
				codes.InvalidArgument,
				fmt.Errorf("error while reading chunk position: %w", err),
			)
		}

		chunks = append(chunks, store.Chunk{
			Service:   service,
			ID:        identifier.GetId(),
			Ordinal:   int(chunk.GetOrdinal()),
			Text:      chunk.GetText(),
			Embedding: chunk.GetEmbedding(),
			Position:  position,
		})
	}

	err = s.service.store.Put(ctx, store.Document{
		Service:    service,
		ID:         identifier.GetId(),
		Version:    document.GetVersion(),
		Properties: properties,
		Ref:        ref,
	}, chunks)
	if err != nil {
		return nil, grpcerror.Wrap(
			codes.Internal,
			fmt.Errorf("error while storing document %q: %w", identifier.GetId(), err),
		)
	}

	return &searchpb.PutResponse{}, nil
}

// Delete implements search.IndexerServer.
func (s *Server) Delete(
	ctx context.Context,
	request *searchpb.DeleteRequest,
) (*searchpb.DeleteResponse, error) {
	identifier := request.GetIdentifier()

	service, err := toService(identifier.GetService())
	if err != nil {
		return nil, grpcerror.Wrap(codes.InvalidArgument, err)
	}

	if err := s.service.store.Delete(ctx, service, identifier.GetId()); err != nil {
		return nil, grpcerror.Wrap(
			codes.Internal,
			fmt.Errorf("error while deleting document %q: %w", identifier.GetId(), err),
		)
	}

	return &searchpb.DeleteResponse{}, nil
}

// Ensure *Server implements search.IndexerServer.
var _ searchpb.IndexerServer = (*Server)(nil)
