// Package util provides file system helpers.
package util

import (
	"errors"
	"io"
	"os"

	"github.com/teapotovh/teapot/lib/fs"
)

// ReadFile reads the named file from the file system.
func ReadFile(fs fs.Read, name string) (_ []byte, err error) {
	file, err := fs.OpenFile(name, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	return io.ReadAll(file)
}

// WriteFile writes data to the named file in the file system.
func WriteFile(fs fs.Write, name string, data []byte, perm os.FileMode) (err error) {
	file, err := fs.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	_, err = file.Write(data)

	return err
}
