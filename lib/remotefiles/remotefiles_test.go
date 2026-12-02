package remotefiles

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/s3cache"
	filespb "github.com/teapotovh/teapot/proto/files"
)

const testUID = 42

func TestStat(t *testing.T) {
	t.Parallel()

	client := &fakeClient{
		stat: func(_ context.Context, req *filespb.StatRequest) (*filespb.Inode, error) {
			if req.GetUid() != testUID {
				t.Fatalf("Stat uid = %d, want %d", req.GetUid(), testUID)
			}

			switch req.GetPath() {
			case "/":
				return directory(testUID, 1, 1, "", 1), nil
			case "/a/b":
				return file(testUID, 3, 2, "b", 3, "blob-b", "etag-b", "hello"), nil
			default:
				return nil, status.Error(codes.NotFound, "missing")
			}
		},
	}

	fs := newFiles(t, client, fakeBlobs{}).For(testUID)

	root, err := fs.Stat(context.Background(), "/")
	if err != nil {
		t.Fatal(err)
	}

	if root.NodeID != 1 || root.Kind != KindDirectory {
		t.Fatalf("Stat(/) = %#v, want root directory", root)
	}

	stat, err := fs.Stat(context.Background(), "/a/b")
	if err != nil {
		t.Fatal(err)
	}

	if stat.NodeID != 3 || stat.Kind != KindFile || stat.Size != int64(len("hello")) ||
		stat.S3Key != "blob-b" || stat.Hash != Hash("etag-b") {
		t.Fatalf("Stat(/a/b) = %#v, want file b", stat)
	}

	if _, err := fs.Stat(context.Background(), "/missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Stat(/missing) error = %v, want %v", err, ErrNotFound)
	}
}

func TestList(t *testing.T) {
	t.Parallel()

	client := &fakeClient{
		list: func(_ context.Context, req *filespb.ListRequest) (*filespb.ListPage, error) {
			if req.GetUid() != testUID || req.GetPath() != "/" {
				t.Fatalf("List request = %#v, want uid %d and path /", req, testUID)
			}

			if req.GetCursor() == "" {
				return &filespb.ListPage{
					Inodes: []*filespb.Inode{
						directory(testUID, 2, 1, "a", 2),
						file(testUID, 3, 1, "b", 3, "blob", "etag", "data"),
					},
					Cursor: "b",
				}, nil
			}

			return &filespb.ListPage{
				Inodes: []*filespb.Inode{file(testUID, 4, 1, "c", 4, "blob", "etag", "data")},
			}, nil
		},
	}

	fs := newFiles(t, client, fakeBlobs{}).For(testUID)

	page, err := fs.List(context.Background(), "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(page.Inodes) != 2 || page.Inodes[0].Name != "a" || page.Inodes[1].Name != "b" ||
		page.Cursor == nil || *page.Cursor != "b" {
		t.Fatalf("List(/) = %#v, want [a b] with cursor b", page)
	}

	page, err = fs.List(context.Background(), "/", page.Cursor)
	if err != nil {
		t.Fatal(err)
	}

	if len(page.Inodes) != 1 || page.Inodes[0].Name != "c" || page.Cursor != nil {
		t.Fatalf("List(/, b) = %#v, want [c] without a cursor", page)
	}
}

func TestOpen(t *testing.T) {
	t.Parallel()

	client := &fakeClient{
		stat: func(_ context.Context, _ *filespb.StatRequest) (*filespb.Inode, error) {
			return file(testUID, 3, 2, "b", 3, "blob-b", "etag-b", "hello"), nil
		},
	}

	fs := newFiles(t, client, fakeBlobs{"blob-b": []byte("hello")}).For(testUID)

	opened, err := fs.Open(context.Background(), "/a/b")
	if err != nil {
		t.Fatal(err)
	}

	data, err := io.ReadAll(opened)
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "hello" {
		t.Fatalf("Open(/a/b) = %q, want %q", data, "hello")
	}

	stat, err := opened.Stat()
	if err != nil {
		t.Fatal(err)
	}

	if stat.NodeID != 3 || stat.Name != "b" {
		t.Fatalf("File.Stat() = %#v, want file b", stat)
	}

	if err := opened.Close(); err != nil {
		t.Fatalf("File.Close() error = %v", err)
	}
}

func TestOpenErrors(t *testing.T) {
	t.Parallel()

	client := &fakeClient{
		stat: func(_ context.Context, _ *filespb.StatRequest) (*filespb.Inode, error) {
			return directory(testUID, 1, 1, "", 1), nil
		},
	}

	fs := newFiles(t, client, fakeBlobs{}).For(testUID)

	if _, err := fs.Open(context.Background(), "/"); !errors.Is(err, ErrIsDirectory) {
		t.Fatalf("Open(/) error = %v, want %v", err, ErrIsDirectory)
	}

	missing := &fakeClient{
		stat: func(_ context.Context, _ *filespb.StatRequest) (*filespb.Inode, error) {
			return file(testUID, 2, 1, "f", 2, "blob", "etag", "data"), nil
		},
	}

	fs = newFiles(t, missing, fakeBlobs{}).For(testUID)

	if _, err := fs.Open(context.Background(), "/f"); err == nil {
		t.Fatal("Open(/f) error = nil, want a blob error")
	}
}

func newFiles(t *testing.T, client filespb.FilesClient, blobs s3cache.Blob) *RemoteFiles {
	t.Helper()

	files, err := newRemoteFiles(client, blobs, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	return files
}

func TestNewRemoteFiles(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)

	if _, err := NewRemoteFiles(Config{}, fakeBlobs{}, logger); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewRemoteFiles without address error = %v, want %v", err, ErrInvalidConfig)
	}

	files, err := NewRemoteFiles(Config{Address: "127.0.0.1:1"}, fakeBlobs{}, logger)
	if err != nil {
		t.Fatalf("NewRemoteFiles: %v", err)
	}

	if files.config.Address != "127.0.0.1:1" {
		t.Fatalf("Address = %q, want %q", files.config.Address, "127.0.0.1:1")
	}
}

func TestRemoteFilesFlagSet(t *testing.T) {
	t.Parallel()

	_, getConfig := RemoteFilesFlagSet()

	if got := getConfig().Address; got != "127.0.0.1:8147" {
		t.Fatalf("default address = %q, want %q", got, "127.0.0.1:8147")
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	files, err := NewRemoteFiles(Config{Address: "127.0.0.1:1"}, fakeBlobs{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewRemoteFiles: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := files.Run(&fakeStep{ctx: ctx}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if files.client == nil {
		t.Fatal("Run did not create the files client")
	}
}

type fakeStep struct {
	ctx context.Context
}

// Context implements run.Step.
func (s *fakeStep) Context() context.Context {
	return s.ctx
}

// Notify implements run.Step.
func (s *fakeStep) Notify() {}

// Add implements run.Step.
func (s *fakeStep) Add(string, run.Runnable) {}

// Wait implements run.Step.
func (s *fakeStep) Wait() {}

type fakeClient struct {
	stat func(ctx context.Context, req *filespb.StatRequest) (*filespb.Inode, error)
	list func(ctx context.Context, req *filespb.ListRequest) (*filespb.ListPage, error)
}

// Stat implements filespb.FilesClient.
func (c *fakeClient) Stat(ctx context.Context, in *filespb.StatRequest, _ ...grpc.CallOption) (*filespb.Inode, error) {
	return c.stat(ctx, in)
}

// List implements filespb.FilesClient.
func (c *fakeClient) List(
	ctx context.Context,
	in *filespb.ListRequest,
	_ ...grpc.CallOption,
) (*filespb.ListPage, error) {
	return c.list(ctx, in)
}

type fakeBlobs map[string][]byte

// Get implements s3cache.Blob.
func (b fakeBlobs) Get(
	_ context.Context,
	key string,
	expected s3cache.Hash,
) (io.ReadSeekCloser, s3cache.Hash, error) {
	data, ok := b[key]
	if !ok {
		return nil, s3cache.ZeroHash, os.ErrNotExist
	}

	return &testReadSeekCloser{Reader: bytes.NewReader(data)}, expected, nil
}

// Put implements s3cache.Blob.
func (b fakeBlobs) Put(_ context.Context, key string) (s3cache.Writer, error) {
	return &fakeBlobWriter{blobs: b, key: key}, nil
}

type fakeBlobWriter struct {
	blobs  fakeBlobs
	key    string
	data   []byte
	hash   s3cache.Hash
	done   bool
	closed bool
}

// WriteAt implements s3cache.Writer.
func (w *fakeBlobWriter) WriteAt(p []byte, off int64) (int, error) {
	if end := off + int64(len(p)); end > int64(len(w.data)) {
		data := make([]byte, end)
		copy(data, w.data)
		w.data = data
	}

	copy(w.data[off:], p)

	return len(p), nil
}

// Close implements s3cache.Writer.
func (w *fakeBlobWriter) Close() error {
	w.hash = s3cache.HashBytes(w.data)
	w.done = true
	w.blobs[w.key] = w.data

	return nil
}

// Hash implements s3cache.Writer.
func (w *fakeBlobWriter) Hash() (s3cache.Hash, bool) {
	return w.hash, w.done
}

// Abort implements s3cache.Writer.
func (w *fakeBlobWriter) Abort() error {
	w.closed = true

	return nil
}

// Remove implements s3cache.Blob.
func (b fakeBlobs) Remove(_ context.Context, key string) error {
	delete(b, key)

	return nil
}

type testReadSeekCloser struct {
	*bytes.Reader
}

func (r *testReadSeekCloser) Close() error {
	return nil
}

func directory(uid int64, nodeID, parentID uint64, name string, revision uint64) *filespb.Inode {
	return &filespb.Inode{
		Identifier: &filespb.InodeIdentifier{Uid: uid, NodeId: nodeID},
		Revision:   revision,
		ParentId:   parentID,
		Name:       name,
		Kind:       &filespb.Inode_Directory{Directory: &filespb.DirectoryKind{}},
	}
}

func file(uid int64, nodeID, parentID uint64, name string, revision uint64, ref, hash, content string) *filespb.Inode {
	return &filespb.Inode{
		Identifier: &filespb.InodeIdentifier{Uid: uid, NodeId: nodeID},
		Revision:   revision,
		ParentId:   parentID,
		Name:       name,
		Kind: &filespb.Inode_File{File: &filespb.FileKind{
			Ref:  ref,
			Hash: []byte(hash),
			Size: int64(len(content)),
		}},
	}
}
