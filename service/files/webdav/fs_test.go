package webdav

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	libwebdav "github.com/teapotovh/teapot/lib/webdav"
	daverr "github.com/teapotovh/teapot/lib/webdav/error"
	"github.com/teapotovh/teapot/service/files/store"
)

// See RFC 4918 9.3.1, 9.7.1, 9.8.5 and 9.9.4.
func TestFileSystemMissingParent(t *testing.T) {
	t.Parallel()

	st, err := store.NewMem()
	require.NoError(t, err)

	ctx := t.Context()
	fs := newFileSystem(st.For(1000))

	_, _, err = fs.Create(ctx, "/f", io.NopCloser(strings.NewReader("x")), &libwebdav.CreateOptions{})
	require.NoError(t, err)

	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "mkcol",
			call: func() error { return fs.Mkdir(ctx, "/p/q") },
		},
		{
			name: "put",
			call: func() error {
				_, _, err := fs.Create(ctx, "/p/f", io.NopCloser(strings.NewReader("x")), &libwebdav.CreateOptions{})
				return err
			},
		},
		{
			name: "copy",
			call: func() error {
				_, err := fs.Copy(ctx, "/f", "/p/f", &libwebdav.CopyOptions{})
				return err
			},
		},
		{
			name: "move",
			call: func() error {
				_, err := fs.Move(ctx, "/f", "/p/f", &libwebdav.MoveOptions{})
				return err
			},
		},
	}

	for _, tt := range tests {
		httpErr, ok := errors.AsType[*daverr.HTTPError](tt.call())
		require.True(t, ok, tt.name)
		assert.Equal(t, http.StatusConflict, httpErr.Code, tt.name)
	}

	_, err = fs.Stat(ctx, "/p")
	assert.True(t, daverr.IsNotFound(err))
}
