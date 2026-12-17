package store

import (
	"context"
	"errors"
	"io"

	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/s3"
)

var (
	// ErrNotFound reports that a path does not exist.
	ErrNotFound = errors.New("not found")
	// ErrParentNotFound reports that the parent of a path does not exist.
	ErrParentNotFound = errors.New("parent not found")
	// ErrNotDirectory reports that a path is not a directory.
	ErrNotDirectory = errors.New("not a directory")
	// ErrIsDirectory reports that a path is a directory.
	ErrIsDirectory = errors.New("is a directory")
	// ErrInvalidPath reports that a path is not valid.
	ErrInvalidPath = fs.ErrInvalidPath
	// ErrInvalidName reports that a name is not valid.
	ErrInvalidName = errors.New("invalid name")
	// ErrReadOnly reports a write on a read-only file system.
	ErrReadOnly = errors.New("file system is read-only")
	// ErrNoHash reports that an upload completed without a hash.
	ErrNoHash = errors.New("upload completed without a hash")
	// ErrNoStoredInode reports that a writer has no stored inode.
	ErrNoStoredInode = errors.New("no stored inode")
)

// FileSystem is the read-only file interface for one user.
type FileSystem interface {
	// Stat returns the inode at path.
	Stat(ctx context.Context, path string) (Inode, error)
	// List returns the children of path after cursor. A nil cursor starts at the first page.
	List(ctx context.Context, path string, cursor *Cursor) (Page, error)
	// Open opens the file at path.
	Open(ctx context.Context, path string) (File, error)
}

// MutableFileSystem is a file interface that also allows writes.
type MutableFileSystem interface {
	FileSystem
	// Put starts a random-access writer for path. Call Close to store the file.
	Put(ctx context.Context, path string) (FileWriter, error)
	// Delete removes path.
	Delete(ctx context.Context, path string) error
	// Rename moves oldPath to newPath.
	Rename(ctx context.Context, oldPath, newPath string) error
	// Mkdir creates a directory at path. It returns ErrParentNotFound if the parent is missing.
	Mkdir(ctx context.Context, path string) error
	// MkdirAll creates a directory at path, including any missing parents.
	MkdirAll(ctx context.Context, path string) error
}

// File is an open file.
type File interface {
	io.Reader
	io.Seeker
	io.Closer
	// Stat returns the inode of the file.
	Stat() (Inode, error)
}

// FileWriter is a random-access writer that stores a file when closed.
type FileWriter interface {
	io.Writer
	io.WriterAt
	io.Closer
	// Abort cancels the upload without storing the file.
	Abort() error
	// Hash returns the hash of the stored file. The second value is false
	// until Close completes successfully.
	Hash() (Hash, bool)
	// Inode returns the stored inode. Call it only after Close completes
	// successfully.
	Inode() *Inode
}

// Hash is the S3 entity tag of a blob.
type Hash = s3.Hash

// Kind is the type of an inode.
type Kind uint8

const (
	// KindDirectory marks a directory.
	KindDirectory Kind = iota
	// KindFile marks a file.
	KindFile
)

// Cursor is an opaque position in a list.
type Cursor string

// Page is one page of inodes.
type Page struct {
	// Inodes are the inodes in this page.
	Inodes []Inode
	// Cursor is the cursor of the next page. A nil cursor means the last page.
	Cursor *Cursor
}
