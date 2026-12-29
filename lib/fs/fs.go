// Package fs provides file system helpers and implementations.
package fs

import (
	"io"
	"os"
)

// File is a readable and writable file.
type File interface {
	io.Reader
	io.ReaderAt
	io.Writer
	io.WriterAt
	io.Seeker
	Name() string
	Truncate(size int64) error
	Stat() (os.FileInfo, error)
	Close() error
}

// Read provides read access to a file system.
type Read interface {
	OpenFile(name string, flag int, perm os.FileMode) (File, error)
	Capacity(path string) (int64, error)
}

// Write provides write access to a file system.
type Write interface {
	OpenFile(name string, flag int, perm os.FileMode) (File, error)
	MkdirAll(path string, perm os.FileMode) error
	Remove(name string) error
	Rename(oldpath, newpath string) error
	CreateTemp(dir, pattern string) (File, error)
}

// FS provides read and write access to a file system.
type FS interface {
	Read
	Write
}
