package builder

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	dirPerm  = 0o750
	filePerm = 0o666
)

func copyFile(fsys fs.FS, path string, destDir string) (err error) {
	src, err := fsys.Open(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, src.Close()) }()

	destPath := filepath.Join(destDir, path)
	if err := os.MkdirAll(filepath.Dir(destPath), dirPerm); err != nil {
		return err
	}

	dest, err := os.Create(destPath) //nolint:gosec // The build directory controls the path.
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dest.Close()) }()

	_, err = io.Copy(dest, src)

	return err
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return err
	}

	return os.WriteFile(path, data, filePerm)
}
