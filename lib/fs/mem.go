package fs

import (
	"io"
	"os"
	"path"
	"strings"
	"sync"
	"time"
	"uuid"
)

const (
	memName        = "memory"
	memoryCapacity = int64(1 << 40)
)

// MemoryFS is an in-memory file system.
type MemoryFS struct {
	mu    sync.Mutex
	files map[string]*MemoryFile
}

// NewMemoryFS creates an in-memory file system.
func NewMemoryFS() *MemoryFS {
	return &MemoryFS{files: map[string]*MemoryFile{}}
}

// File returns the file with the given name, and creates it if it does not exist.
func (f *MemoryFS) File(name string) *MemoryFile {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.fileLocked(name)
}

// OpenFile implements FS.
func (f *MemoryFS) OpenFile(name string, flag int, _ os.FileMode) (File, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	file, ok := f.files[name]
	if ok && flag&os.O_CREATE != 0 && flag&os.O_EXCL != 0 {
		return nil, os.ErrExist
	}

	if !ok {
		if flag&os.O_CREATE == 0 {
			return nil, os.ErrNotExist
		}

		file = f.fileLocked(name)
	} else if flag&os.O_TRUNC != 0 {
		file.mu.Lock()
		file.data = nil
		file.pos = 0
		file.mu.Unlock()
	}

	if flag&os.O_APPEND != 0 {
		file.mu.Lock()
		file.pos = int64(len(file.data))
		file.mu.Unlock()
	}

	return file, nil
}

// MkdirAll implements FS.
func (f *MemoryFS) MkdirAll(_ string, _ os.FileMode) error {
	return nil
}

// Remove implements FS.
func (f *MemoryFS) Remove(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.files[name]; !ok {
		return os.ErrNotExist
	}

	delete(f.files, name)

	return nil
}

// Rename implements FS.
func (f *MemoryFS) Rename(oldpath, newpath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	file, ok := f.files[oldpath]
	if !ok {
		return os.ErrNotExist
	}

	delete(f.files, oldpath)
	file.mu.Lock()
	file.name = newpath
	file.mu.Unlock()
	f.files[newpath] = file

	return nil
}

// CreateTemp implements FS.
func (f *MemoryFS) CreateTemp(dir, pattern string) (File, error) {
	name := pattern
	if i := strings.LastIndex(name, "*"); i >= 0 {
		name = name[:i] + uuid.New().String() + name[i+1:]
	} else {
		name += uuid.New().String()
	}

	return f.File(path.Join(dir, name)), nil
}

// Capacity implements FS.
func (f *MemoryFS) Capacity(_ string) (int64, error) {
	return memoryCapacity, nil
}

func (f *MemoryFS) fileLocked(name string) *MemoryFile {
	file, ok := f.files[name]
	if !ok {
		file = newMemoryFile(name)
		f.files[name] = file
	}

	return file
}

// MemoryFile is a writable in-memory file.
type MemoryFile struct {
	mu       sync.Mutex
	name     string
	data     []byte
	pos      int64
	writeErr error
}

// NewMemoryFile creates an in-memory file.
func NewMemoryFile() *MemoryFile {
	return newMemoryFile(memName)
}

// Read implements File.
func (f *MemoryFile) Read(p []byte) (int, error) {
	f.mu.Lock()
	offset := f.pos
	f.mu.Unlock()

	n, err := f.ReadAt(p, offset)

	f.mu.Lock()
	f.pos += int64(n)
	f.mu.Unlock()

	return n, err
}

func newMemoryFile(name string) *MemoryFile {
	return &MemoryFile{name: name}
}

// Name implements File.
func (f *MemoryFile) Name() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.name
}

// ReadAt implements File.
func (f *MemoryFile) ReadAt(p []byte, offset int64) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if offset < 0 {
		return 0, os.ErrInvalid
	}

	if offset >= int64(len(f.data)) {
		return 0, io.EOF
	}

	n := copy(p, f.data[offset:])
	if n < len(p) {
		return n, io.EOF
	}

	return n, nil
}

// Write implements File.
func (f *MemoryFile) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	n, err := f.writeAtLocked(p, f.pos)
	f.pos += int64(n)

	return n, err
}

// WriteAt implements File.
func (f *MemoryFile) WriteAt(p []byte, offset int64) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.writeAtLocked(p, offset)
}

// Seek implements File.
func (f *MemoryFile) Seek(offset int64, whence int) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var base int64

	switch whence {
	case io.SeekStart:
		base = 0
	case io.SeekCurrent:
		base = f.pos
	case io.SeekEnd:
		base = int64(len(f.data))
	default:
		return 0, os.ErrInvalid
	}

	pos := base + offset
	if pos < 0 {
		return 0, os.ErrInvalid
	}

	f.pos = pos

	return pos, nil
}

// Truncate implements File.
func (f *MemoryFile) Truncate(size int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if size < 0 {
		return os.ErrInvalid
	}

	data := make([]byte, size)
	copy(data, f.data)
	f.data = data

	return nil
}

// Stat implements File.
func (f *MemoryFile) Stat() (os.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return memoryFileInfo{name: f.name, size: int64(len(f.data))}, nil
}

// Close implements File.
func (f *MemoryFile) Close() error {
	return nil
}

// SetWriteError makes all later writes fail with err.
func (f *MemoryFile) SetWriteError(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.writeErr = err
}

// Corrupt flips all bits of the byte at offset.
func (f *MemoryFile) Corrupt(offset int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.data[offset] ^= 0xff
}

// Bytes returns a copy of the file data.
func (f *MemoryFile) Bytes() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]byte(nil), f.data...)
}

func (f *MemoryFile) writeAtLocked(p []byte, offset int64) (int, error) {
	if offset < 0 {
		return 0, os.ErrInvalid
	}

	if f.writeErr != nil {
		return 0, f.writeErr
	}

	end := offset + int64(len(p))
	if end > int64(len(f.data)) {
		data := make([]byte, end)
		copy(data, f.data)
		f.data = data
	}

	copy(f.data[offset:], p)

	return len(p), nil
}

type memoryFileInfo struct {
	name string
	size int64
}

func (i memoryFileInfo) Name() string       { return i.name }
func (i memoryFileInfo) Size() int64        { return i.size }
func (i memoryFileInfo) Mode() os.FileMode  { return 0o600 }
func (i memoryFileInfo) ModTime() time.Time { return time.Time{} }
func (i memoryFileInfo) IsDir() bool        { return false }
func (i memoryFileInfo) Sys() any           { return nil }

// Ensure MemoryFS implements FS.
var _ FS = (*MemoryFS)(nil)

// Ensure MemoryFile implements File.
var _ File = (*MemoryFile)(nil)
