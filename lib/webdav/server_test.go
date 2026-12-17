package webdav

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/webdav/internal"
)

const testPrefix = "/dav"

// allPropBody is the request body of the example in RFC 4918, section 9.1.5.
// https://www.rfc-editor.org/rfc/rfc4918#section-9.1.5
const allPropBody = `<?xml version="1.0" encoding="utf-8" ?>
<D:propfind xmlns:D="DAV:">
  <D:allprop/>
</D:propfind>`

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

func (fs *fakeFileSystem) ReadDir(context.Context, string) ([]FileInfo, error) {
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

func TestHandlerMkcol(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		contentType string
		body        string
		code        int
	}{
		{
			// Example in RFC 4918, section 9.3.2:
			// https://www.rfc-editor.org/rfc/rfc4918#section-9.3.2
			name: "rfc 4918 example",
			code: http.StatusCreated,
		},
		{
			// litmus basic test mkcol_with_body:
			// https://github.com/notroj/litmus/blob/58c1c68e8419aebe477fd8a156ff2b6703295133/src/basic.c#L350-L376
			name:        "litmus mkcol with body",
			contentType: "xzy-foo/bar-512",
			body:        "afafafaf",
			code:        http.StatusUnsupportedMediaType,
		},
		{
			// RFC 4918, section 9.3 requires 415 for a body that is not supported:
			// https://www.rfc-editor.org/rfc/rfc4918#section-9.3
			name: "body without content type",
			body: "afafafaf",
			code: http.StatusUnsupportedMediaType,
		},
		{
			// x/net/webdav checks the body, not the Content-Type header:
			// https://github.com/golang/net/blob/c898d4958a2ac2bca152ffa9ae02b8908469c9e9/webdav/webdav.go#L328-L330
			name:        "content type without body",
			contentType: "text/plain",
			code:        http.StatusCreated,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(MethodMkcol, testPrefix+"/webdisc/xfiles/", strings.NewReader(tt.body))
			if tt.contentType != "" {
				req.Header.Set("Content-Type", tt.contentType)
			}

			w := httptest.NewRecorder()
			newPrefixHandler(&fakeFileSystem{}).ServeHTTP(w, req)

			assert.Equal(t, tt.code, w.Code)
		})
	}
}

func TestHandlerPropFindDepth(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		depth string
		code  int
		hrefs []string
	}{
		{
			// Example in RFC 4918, section 9.1.5:
			// https://www.rfc-editor.org/rfc/rfc4918#section-9.1.5
			name:  "rfc 4918 example",
			depth: "1",
			code:  http.StatusMultiStatus,
			hrefs: []string{"/dav/container/", "/dav/container/front.html"},
		},
		{
			// RFC 4918, sections 9.1.1 and 16 allow 403 with propfind-finite-depth:
			// https://www.rfc-editor.org/rfc/rfc4918#section-9.1.1
			name:  "depth infinity",
			depth: "infinity",
			code:  http.StatusForbidden,
		},
		{
			// RFC 4918 9.1 and Apache mod_dav: https://www.rfc-editor.org/rfc/rfc4918#section-9.1
			// https://github.com/apache/httpd/blob/7c48c31b203022d5213124d9520186592dda1ef1/modules/dav/main/mod_dav.c#L2338-L2358
			name: "no depth",
			code: http.StatusForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fs := &fakeFileSystem{files: []FileInfo{
				{Path: "/container", IsDir: true},
				{Path: "/container/front.html", Size: 4525, MIMEType: "text/html", ETag: "zzyzx"},
			}}

			req := httptest.NewRequest(MethodPropFind, testPrefix+"/container/", strings.NewReader(allPropBody))
			req.Header.Set("Content-Type", `application/xml; charset="utf-8"`)

			if tt.depth != "" {
				req.Header.Set("Depth", tt.depth)
			}

			w := httptest.NewRecorder()
			newPrefixHandler(fs).ServeHTTP(w, req)
			require.Equal(t, tt.code, w.Code)

			if tt.code == http.StatusForbidden {
				var e internal.Error
				require.NoError(t, xml.NewDecoder(w.Body).Decode(&e))
				require.Len(t, e.Raw, 1)

				name, ok := e.Raw[0].XMLName()
				require.True(t, ok)
				assert.Equal(t, internal.PropFindFiniteDepthName, name)

				return
			}

			var ms internal.MultiStatus
			require.NoError(t, xml.NewDecoder(w.Body).Decode(&ms))

			var hrefs []string

			for _, resp := range ms.Responses {
				for _, href := range resp.Hrefs {
					hrefs = append(hrefs, href.Path)
				}
			}

			assert.Equal(t, tt.hrefs, hrefs)
		})
	}
}
