package s3cache

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/teapotovh/teapot/lib/fs"
)

// writeFileAtomic writes to a temporary file and atomically swaps it via
// a rename with the desired file path. This prevents corrupted writes.
func writeFileAtomic(fs fs.Write, path string, data []byte) (err error) {
	dir, pattern := filepath.Split(path)

	file, err := fs.CreateTemp(dir, pattern)
	if err != nil {
		return fmt.Errorf("error while creating temporary file: %w", err)
	}

	defer func() {
		if err != nil {
			err = errors.Join(err, fs.Remove(file.Name()))
		}
	}()

	if _, err := file.Write(data); err != nil {
		return fmt.Errorf("error while writing data to temporary file: %w", err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("error while closing temporary file after write: %w", err)
	}

	if err := fs.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("error while replacing %q with temporary file: %w", path, err)
	}

	return nil
}
