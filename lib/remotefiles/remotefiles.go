package remotefiles

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	vtcodec "github.com/planetscale/vtprotobuf/codec/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/s3"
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

	config Config
	blobs  s3.Reader
	client filespb.FilesClient
}

// NewRemoteFiles creates a remote file system.
func NewRemoteFiles(config Config, blobs s3.Reader, logger *slog.Logger) (*RemoteFiles, error) {
	if config.Address == "" || blobs == nil {
		return nil, ErrInvalidConfig
	}

	return &RemoteFiles{
		logger: logger,

		config: config,
		blobs:  blobs,
	}, nil
}

func newRemoteFiles(client filespb.FilesClient, blobs s3.Reader, logger *slog.Logger) (*RemoteFiles, error) {
	if client == nil || blobs == nil {
		return nil, ErrInvalidConfig
	}

	return &RemoteFiles{
		logger: logger,
		blobs:  blobs,
		client: client,
	}, nil
}

// Run implements run.Runnable.
func (r *RemoteFiles) Run(step run.Step) (err error) {
	conn, err := grpc.NewClient(
		r.config.Address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(vtcodec.Codec{})),
	)
	if err != nil {
		return fmt.Errorf("could not create files gRPC client: %w", err)
	}

	defer func() {
		err = errors.Join(err, conn.Close())
	}()

	r.client = filespb.NewFilesClient(conn)

	step.Notify()

	<-step.Context().Done()

	return nil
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
		return Inode{}, wrapError(err)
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
		return Page{}, wrapError(err)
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
		return nil, wrapError(err)
	}

	if isDirectory(inode) {
		return nil, ErrIsDirectory
	}

	file := inode.GetFile()
	if file == nil {
		return nil, ErrNotFound
	}

	reader, _, err := fs.files.blobs.Get(ctx, file.GetRef(), s3.Hash(file.GetHash()))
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

func wrapError(err error) error {
	if status.Code(err) == codes.NotFound {
		return fmt.Errorf("%w: %w", ErrNotFound, err)
	}

	return err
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

// Ensure RemoteFiles implements run.Runnable.
var _ run.Runnable = (*RemoteFiles)(nil)
