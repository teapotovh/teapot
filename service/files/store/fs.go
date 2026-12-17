package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/s3"
)

var (
	// ErrAlreadyExists reports that a path already exists.
	ErrAlreadyExists = errors.New("already exists")
	// ErrNotEmpty reports a delete on a directory with children.
	ErrNotEmpty = errors.New("directory is not empty")
	// ErrQuotaExceeded reports a write that exceeds the user quota.
	ErrQuotaExceeded = errors.New("storage quota exceeded")
)

// FS is the file system view for one user.
type FS struct {
	store *Store
	uid   int64
}

// Stat implements FileSystem.
func (f *FS) Stat(ctx context.Context, path string) (inode Inode, err error) {
	start := time.Now()
	defer func() { f.store.metrics.observeOperation(metricsOperationStat, start, err) }()

	inode, err = f.store.db.Resolve(ctx, f.uid, path)
	if err != nil {
		return Inode{}, err
	}

	return inode, nil
}

// List implements FileSystem.
func (f *FS) List(ctx context.Context, path string, cursor *Cursor) (page Page, err error) {
	start := time.Now()
	defer func() { f.store.metrics.observeOperation(metricsOperationList, start, err) }()

	inode, err := f.store.db.Resolve(ctx, f.uid, path)
	if err != nil {
		return Page{}, err
	}

	if inode.Kind != KindDirectory {
		return Page{}, ErrNotDirectory
	}

	after := ""
	if cursor != nil {
		after = string(*cursor)
	}

	inodes, err := f.store.db.List(ctx, f.uid, inode.NodeID, after, PageSize+1)
	if err != nil {
		return Page{}, err
	}

	var next *Cursor

	if len(inodes) > PageSize {
		inodes = inodes[:PageSize]
		name := inodes[PageSize-1].Name
		next = (*Cursor)(&name)
	}

	return Page{Cursor: next, Inodes: inodes}, nil
}

// Open implements FileSystem.
func (f *FS) Open(ctx context.Context, path string) (result File, err error) {
	start := time.Now()
	defer func() { f.store.metrics.observeOperation(metricsOperationOpen, start, err) }()

	inode, err := f.store.db.Resolve(ctx, f.uid, path)
	if err != nil {
		return nil, err
	}

	if inode.Kind != KindFile {
		return nil, ErrIsDirectory
	}

	reader, _, err := f.store.blob.Get(ctx, inode.S3Key, inode.Hash)
	if err != nil {
		return nil, fmt.Errorf("could not read blob for %q: %w", path, err)
	}

	return &file{ReadSeekCloser: reader, inode: inode}, nil
}

// Mkdir implements MutableFileSystem.
func (f *FS) Mkdir(ctx context.Context, p string) (err error) {
	start := time.Now()
	defer func() { f.store.metrics.observeOperation(metricsOperationMkdir, start, err) }()

	return f.store.db.Mkdir(ctx, f.uid, p)
}

// Delete implements MutableFileSystem.
func (f *FS) Delete(ctx context.Context, path string) (err error) {
	start := time.Now()
	defer func() { f.store.metrics.observeOperation(metricsOperationDelete, start, err) }()

	if _, _, err := splitPath(path); err != nil {
		return err
	}

	return f.store.db.Delete(ctx, f.uid, path)
}

// Rename implements MutableFileSystem.
func (f *FS) Rename(ctx context.Context, oldPath, newPath string) (err error) {
	start := time.Now()
	defer func() { f.store.metrics.observeOperation(metricsOperationRename, start, err) }()

	if _, _, err := splitPath(oldPath); err != nil {
		return err
	}

	if _, _, err := splitPath(newPath); err != nil {
		return err
	}

	return f.store.db.Rename(ctx, f.uid, oldPath, newPath)
}

// Put implements MutableFileSystem.
func (f *FS) Put(ctx context.Context, name string) (FileWriter, error) {
	if _, _, err := splitPath(name); err != nil {
		return nil, err
	}

	limit, err := f.Available(ctx, name)
	if err != nil {
		return nil, err
	}

	key := fmt.Sprintf("%d/%s", f.uid, uuid.New().String())

	writer, err := f.store.blob.Put(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("error while starting upload for %q: %w", name, err)
	}

	return &fileWriter{
		ctx: ctx,

		fs:    f,
		path:  name,
		key:   key,
		blob:  writer,
		limit: limit,

		start: time.Now(),
	}, nil
}

// Available returns the number of bytes that can be stored at path without
// going over the quota.
func (f *FS) Available(ctx context.Context, path string) (int64, error) {
	available, err := f.store.db.Available(ctx, f.uid, path)
	if err != nil {
		return 0, fmt.Errorf("error while reading the available space for %q: %w", path, err)
	}

	return available, nil
}

type fileWriter struct {
	ctx context.Context

	fs    *FS
	path  string
	key   string
	blob  s3.Upload
	limit int64

	start time.Time

	mu     sync.Mutex
	size   int64
	closed bool
	inode  *Inode
}

// WriteAt implements FileWriter.
func (w *fileWriter) WriteAt(p []byte, off int64) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return 0, fmt.Errorf("error while writing to closed file %q: %w", w.path, os.ErrClosed)
	}

	if off > w.limit || int64(len(p)) > w.limit-off {
		return 0, fmt.Errorf("error while writing to %q: %w", w.path, ErrQuotaExceeded)
	}

	n, err := w.blob.WriteAt(p, off)

	if end := off + int64(n); end > w.size {
		w.size = end
	}

	return n, err
}

// Write implements io.Writer.
func (w *fileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return 0, fmt.Errorf("error while writing to closed file %q: %w", w.path, os.ErrClosed)
	}

	if int64(len(p)) > w.limit-w.size {
		return 0, fmt.Errorf("error while writing to %q: %w", w.path, ErrQuotaExceeded)
	}

	n, err := w.blob.WriteAt(p, w.size)
	w.size += int64(n)

	return n, err
}

// Hash implements FileWriter.
func (w *fileWriter) Hash() (Hash, bool) {
	return w.blob.Hash()
}

// Inode implements FileWriter.
func (w *fileWriter) Inode() *Inode {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.inode
}

// Abort implements FileWriter.
func (w *fileWriter) Abort() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return nil
	}

	w.closed = true

	return w.blob.Abort()
}

// Close implements FileWriter.
func (w *fileWriter) Close() (err error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return nil
	}

	w.closed = true

	defer func() { w.fs.store.metrics.observeOperation(metricsOperationPut, w.start, err) }()

	if err := w.blob.Close(); err != nil {
		return fmt.Errorf("error while completing upload for %q: %w", w.path, err)
	}

	hash, ok := w.blob.Hash()
	if !ok {
		return fmt.Errorf("error while retrieving hash for %q: %w", w.path, ErrNoHash)
	}

	inode, err := w.fs.store.db.Put(w.ctx, w.fs.uid, w.path, w.key, hash, w.size)
	if err != nil {
		return fmt.Errorf("error while storing %q: %w", w.path, err)
	}

	w.inode = inode

	return nil
}

func splitPath(path string) (string, string, error) {
	clean, err := fs.CleanPath(path)
	if err != nil {
		return "", "", err
	}

	if clean == fs.PathSeparator {
		return "", "", ErrInvalidPath
	}

	index := strings.LastIndex(clean, fs.PathSeparator)

	parent := clean[:index]
	if parent == "" {
		parent = fs.PathSeparator
	}

	name, err := NormalizeName(clean[index+1:])
	if err != nil {
		return "", "", err
	}

	return parent, name, nil
}

func syntheticRoot(uid int64) Inode {
	return Inode{
		UID:      uid,
		NodeID:   RootNodeID,
		ParentID: RootNodeID,
		Kind:     KindDirectory,
	}
}

type file struct {
	io.ReadSeekCloser

	inode Inode
}

func (f *file) Stat() (Inode, error) {
	return f.inode, nil
}

// Ensure FS implements the file interfaces.
var _ MutableFileSystem = (*FS)(nil)
