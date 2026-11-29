package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"uuid"

	"github.com/teapotovh/teapot/lib/fs"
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

// Put implements MutableFileSystem.
func (f *FS) Put(ctx context.Context, path string, r io.Reader) (err error) {
	start := time.Now()
	defer func() { f.store.metrics.observeOperation(metricsOperationPut, start, err) }()

	if _, _, err := splitPath(path); err != nil {
		return err
	}

	key := fmt.Sprintf("%d/%s", f.uid, uuid.New().String())
	counter := &countingReader{reader: r}

	hash, err := f.store.blob.Put(ctx, key, counter)
	if err != nil {
		return fmt.Errorf("could not store blob for %q: %w", path, err)
	}

	return f.store.db.Put(ctx, f.uid, path, key, hash, counter.count)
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

type countingReader struct {
	reader io.Reader
	count  int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.reader.Read(p)
	c.count += int64(n)

	return n, err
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
