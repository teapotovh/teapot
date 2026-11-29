package remotefiles

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/teapotovh/teapot/lib/s3cache"
	filespb "github.com/teapotovh/teapot/proto/files"
)

var (
	// ErrInvalidConfig reports a missing address or blob.
	ErrInvalidConfig = errors.New("invalid config")
)

// Config configures a remote file system.
type Config struct {
	// Address is the gRPC address of the files service.
	Address string
}

// RemoteFiles is a read-only view of the files service.
type RemoteFiles struct {
	logger *slog.Logger
	client filespb.FilesClient
	blobs  s3cache.Blob
	conn   *grpc.ClientConn
}

// NewRemoteFiles creates a remote file system.
func NewRemoteFiles(config Config, blobs s3cache.Blob, logger *slog.Logger) (*RemoteFiles, error) {
	if config.Address == "" || blobs == nil {
		return nil, ErrInvalidConfig
	}

	conn, err := grpc.NewClient(config.Address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("could not create files gRPC client: %w", err)
	}

	files, err := newRemoteFiles(filespb.NewFilesClient(conn), blobs, logger)
	if err != nil {
		_ = conn.Close()

		return nil, err
	}

	files.conn = conn

	return files, nil
}

func newRemoteFiles(client filespb.FilesClient, blobs s3cache.Blob, logger *slog.Logger) (*RemoteFiles, error) {
	if client == nil || blobs == nil {
		return nil, ErrInvalidConfig
	}

	return &RemoteFiles{
		logger: logger,
		client: client,
		blobs:  blobs,
	}, nil
}

// Close closes the gRPC connection.
func (r *RemoteFiles) Close() error {
	if r.conn == nil {
		return nil
	}

	return r.conn.Close()
}

// For returns the file system view for one user.
func (r *RemoteFiles) For(uid int64) *RemoteFS {
	return &RemoteFS{files: r, uid: uid}
}

// RemoteFS is the read-only file system view for one user.
type RemoteFS struct {
	files *RemoteFiles
	uid   int64
}

// Stat implements FileSystem.
func (fs *RemoteFS) Stat(ctx context.Context, path string) (Inode, error) {
	inode, err := fs.files.client.Stat(ctx, &filespb.StatRequest{Uid: fs.uid, Path: path})
	if err != nil {
		return Inode{}, err
	}

	return toInode(inode), nil
}

// List implements FileSystem.
func (fs *RemoteFS) List(ctx context.Context, path string, cursor *Cursor) (Page, error) {
	request := &filespb.ListRequest{Uid: fs.uid, Path: path}
	if cursor != nil {
		request.Cursor = string(*cursor)
	}

	response, err := fs.files.client.List(ctx, request)
	if err != nil {
		return Page{}, err
	}

	page := Page{Inodes: make([]Inode, 0, len(response.GetInodes()))}

	for _, inode := range response.GetInodes() {
		page.Inodes = append(page.Inodes, toInode(inode))
	}

	if response.GetCursor() != "" {
		next := Cursor(response.GetCursor())
		page.Cursor = &next
	}

	return page, nil
}

// Open implements FileSystem.
func (fs *RemoteFS) Open(ctx context.Context, path string) (File, error) {
	inode, err := fs.files.client.Stat(ctx, &filespb.StatRequest{Uid: fs.uid, Path: path})
	if err != nil {
		return nil, err
	}

	if isDirectory(inode) {
		return nil, ErrIsDirectory
	}

	file := inode.GetFile()
	if file == nil {
		return nil, ErrNotFound
	}

	reader, _, err := fs.files.blobs.Get(ctx, file.GetRef(), s3cache.Hash(string(file.GetHash())))
	if err != nil {
		return nil, fmt.Errorf("could not read blob for %q: %w", path, err)
	}

	return &openFile{
		ReadSeekCloser: reader,
		inode:          toInode(inode),
	}, nil
}

func isDirectory(inode *filespb.Inode) bool {
	return inode.GetDirectory() != nil
}

func toInode(inode *filespb.Inode) Inode {
	out := Inode{
		ParentID: inode.GetParentId(),
		Name:     inode.GetName(),
		Revision: inode.GetRevision(),
	}

	if identifier := inode.GetIdentifier(); identifier != nil {
		out.UID = identifier.GetUid()
		out.NodeID = identifier.GetNodeId()
	}

	if file := inode.GetFile(); file != nil {
		out.Kind = KindFile
		out.Size = file.GetSize()
		out.Hash = Hash(string(file.GetHash()))
		out.S3Key = file.GetRef()
	}

	if modified := inode.GetModifiedAt(); modified != nil {
		out.ModTime = modified.AsTime()
	}

	return out
}

// Ensure RemoteFS implements FileSystem.
var _ FileSystem = (*RemoteFS)(nil)
