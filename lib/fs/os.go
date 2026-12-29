package fs

import (
	"os"
	"syscall"
)

// OS is the operating system file system.
type OS struct{}

// OpenFile implements FS.
func (OS) OpenFile(name string, flag int, perm os.FileMode) (File, error) {
	return os.OpenFile(name, flag, perm) //nolint:gosec // The caller controls the path.
}

// MkdirAll implements FS.
func (OS) MkdirAll(path string, perm os.FileMode) error {
	return os.MkdirAll(path, perm)
}

// Remove implements FS.
func (OS) Remove(name string) error {
	return os.Remove(name)
}

// Rename implements FS.
func (OS) Rename(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}

// CreateTemp implements FS.
func (OS) CreateTemp(dir, pattern string) (File, error) {
	return os.CreateTemp(dir, pattern)
}

// Capacity implements FS.
func (OS) Capacity(path string) (int64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, err
	}

	blocks := int64(stat.Blocks) //nolint:gosec

	return blocks * stat.Bsize, nil
}

// Ensure OS implements FS.
var _ FS = OS{}
