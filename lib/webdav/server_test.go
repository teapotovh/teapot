package webdav

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/webdav/internal"
)

const testPrefix = "/dav"

type fakeFileSystem struct {
	files   []FileInfo
	dest    string
	removed string
}

// Ensure *fakeFileSystem implements FileSystem.
var _ FileSystem = (*fakeFileSystem)(nil)

func (fs *fakeFileSystem) Open(context.Context, string) (io.ReadCloser, error) {
	return nil, errTestCause
}

func (fs *fakeFileSystem) Stat(_ context.Context, name string) (*FileInfo, error) {
	return &FileInfo{Path: name, IsDir: true}, nil
}

func (fs *fakeFileSystem) ReadDir(context.Context, string, bool) ([]FileInfo, error) {
	return fs.files, nil
}

func (fs *fakeFileSystem) Create(context.Context, string, io.ReadCloser, *CreateOptions) (*FileInfo, bool, error) {
	return nil, false, nil
}

func (fs *fakeFileSystem) RemoveAll(_ context.Context, name string, _ *RemoveAllOptions) error {
	fs.removed = name
	return nil
}

func (fs *fakeFileSystem) Mkdir(context.Context, string) error {
	return nil
}

func (fs *fakeFileSystem) Copy(_ context.Context, _, dest string, _ *CopyOptions) (bool, error) {
	fs.dest = dest
	return true, nil
}

func (fs *fakeFileSystem) Move(_ context.Context, _, dest string, _ *MoveOptions) (bool, error) {
	fs.dest = dest
	return true, nil
}

func newPrefixHandler(fs FileSystem) http.Handler {
	return http.StripPrefix(testPrefix, &Handler{FileSystem: fs, Prefix: testPrefix})
}

func TestHandlerPrefixPropFind(t *testing.T) {
	t.Parallel()

	fs := &fakeFileSystem{files: []FileInfo{
		{Path: "/", IsDir: true},
		{Path: "/site.teapot.ovh", IsDir: true},
		{Path: "/test.txt"},
	}}

	req := httptest.NewRequest(MethodPropFind, testPrefix+"/", nil)
	req.Header.Set("Depth", "1")

	w := httptest.NewRecorder()
	newPrefixHandler(fs).ServeHTTP(w, req)
	require.Equal(t, http.StatusMultiStatus, w.Code)

	var ms internal.MultiStatus
	require.NoError(t, xml.NewDecoder(w.Body).Decode(&ms))

	var hrefs []string

	for _, resp := range ms.Responses {
		for _, href := range resp.Hrefs {
			hrefs = append(hrefs, href.Path)
		}
	}

	assert.Equal(t, []string{"/dav/", "/dav/site.teapot.ovh/", "/dav/test.txt"}, hrefs)
}

func TestHandlerPrefixCopyMove(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		method      string
		destination string
		code        int
		dest        string
	}{
		{
			name:        "copy",
			method:      MethodCopy,
			destination: "http://example.com/dav/copy.txt",
			code:        http.StatusCreated,
			dest:        "/copy.txt",
		},
		{
			name:        "move",
			method:      MethodMove,
			destination: "http://example.com/dav/moved.txt",
			code:        http.StatusCreated,
			dest:        "/moved.txt",
		},
		{
			name:        "sibling with same name start",
			method:      MethodCopy,
			destination: "http://example.com/dav/src.txt.bak",
			code:        http.StatusCreated,
			dest:        "/src.txt.bak",
		},
		{
			name:        "path only",
			method:      MethodCopy,
			destination: "/dav/copy.txt",
			code:        http.StatusCreated,
			dest:        "/copy.txt",
		},
		{
			name:        "other host",
			method:      MethodCopy,
			destination: "http://www.example.com/dav/copy.txt",
			code:        http.StatusBadGateway,
		},
		{
			name:        "outside prefix",
			method:      MethodMove,
			destination: "http://example.com/other/moved.txt",
			code:        http.StatusBadGateway,
		},
		{
			name:        "prefix as name start",
			method:      MethodCopy,
			destination: "http://example.com/davx/copy.txt",
			code:        http.StatusBadGateway,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fs := &fakeFileSystem{}

			req := httptest.NewRequest(tt.method, testPrefix+"/src.txt", nil)
			req.Header.Set("Destination", tt.destination)

			w := httptest.NewRecorder()
			newPrefixHandler(fs).ServeHTTP(w, req)

			assert.Equal(t, tt.code, w.Code)
			assert.Equal(t, tt.dest, fs.dest)
		})
	}
}

func TestHandlerForbiddenPaths(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		method      string
		path        string
		destination string
	}{
		{name: "copy to self", method: MethodCopy, path: "/a", destination: "/dav/a"},
		{name: "move to self", method: MethodMove, path: "/a", destination: "/dav/a/"},
		{name: "copy into source", method: MethodCopy, path: "/a", destination: "/dav/a/b"},
		{name: "move to parent", method: MethodMove, path: "/a/b", destination: "/dav/a"},
		{name: "copy to root", method: MethodCopy, path: "/x", destination: "http://example.com/dav/"},
		{name: "move to root", method: MethodMove, path: "/x", destination: "http://example.com/dav"},
		{name: "move root", method: MethodMove, path: "/", destination: "/dav/x"},
		{name: "delete root", method: http.MethodDelete, path: "/"},
		{name: "delete root without slash", method: http.MethodDelete, path: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fs := &fakeFileSystem{}

			req := httptest.NewRequest(tt.method, testPrefix+tt.path, nil)
			if tt.destination != "" {
				req.Header.Set("Destination", tt.destination)
			}

			w := httptest.NewRecorder()
			newPrefixHandler(fs).ServeHTTP(w, req)

			assert.Equal(t, http.StatusForbidden, w.Code)
			assert.Empty(t, fs.dest)
			assert.Empty(t, fs.removed)
		})
	}
}
