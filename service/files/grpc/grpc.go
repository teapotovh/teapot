package grpc

import (
	"context"
	"errors"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/teapotovh/teapot/lib/grpcsrv"
	filespb "github.com/teapotovh/teapot/proto/files"
	filesPkg "github.com/teapotovh/teapot/service/files"
	"github.com/teapotovh/teapot/service/files/store"
)

// Files provides the store used by the files gRPC service.
type Files interface {
	// Store returns the file store.
	Store() *store.Store
}

// Server implements the files gRPC service.
type Server struct {
	store *store.Store
}

// NewServer creates a files gRPC server.
func NewServer(files Files) *Server {
	return &Server{store: files.Store()}
}

// Stat implements filespb.FilesServer.
func (s *Server) Stat(ctx context.Context, request *filespb.StatRequest) (*filespb.Inode, error) {
	inode, err := s.store.For(request.GetUid()).Stat(ctx, request.GetPath())
	if err != nil {
		return nil, toStatusError(err)
	}

	return inode.Proto(), nil
}

// List implements filespb.FilesServer.
func (s *Server) List(ctx context.Context, request *filespb.ListRequest) (*filespb.ListPage, error) {
	var cursor *store.Cursor

	if request.GetCursor() != "" {
		next := store.Cursor(request.GetCursor())
		cursor = &next
	}

	page, err := s.store.For(request.GetUid()).List(ctx, request.GetPath(), cursor)
	if err != nil {
		return nil, toStatusError(err)
	}

	response := &filespb.ListPage{
		Inodes: make([]*filespb.Inode, 0, len(page.Inodes)),
	}

	for _, inode := range page.Inodes {
		response.Inodes = append(response.Inodes, inode.Proto())
	}

	if page.Cursor != nil {
		response.Cursor = string(*page.Cursor)
	}

	return response, nil
}

// Register implements grpcsrv.GRPCService.
func (s *Server) Register(server *grpc.Server) {
	filespb.RegisterFilesServer(server, s)
}

func toStatusError(err error) error {
	if err == nil {
		return nil
	}

	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, err.Error())
	case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrParentNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, store.ErrNotDirectory):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, store.ErrInvalidPath):
		return status.Error(codes.InvalidArgument, err.Error())
	}

	return status.Error(codes.Internal, err.Error())
}

// Ensure *Server implements filespb.FilesServer.
var _ filespb.FilesServer = (*Server)(nil)

// Ensure *Server implements grpcsrv.GRPCService.
var _ grpcsrv.GRPCService = (*Server)(nil)

// Ensure *filesPkg.Files implements Files.
var _ Files = (*filesPkg.Files)(nil)
