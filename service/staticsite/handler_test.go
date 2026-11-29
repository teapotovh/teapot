package staticsite

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/remotefiles"
)

func TestSitePath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		rest string
		want string
		ok   bool
	}{
		{name: "root", rest: "", want: "/site", ok: true},
		{name: "slash", rest: "/", want: "/site", ok: true},
		{name: "file", rest: "/index.html", want: "/site/index.html", ok: true},
		{name: "nested", rest: "/a/b", want: "/site/a/b", ok: true},
		{name: "parent", rest: "/../secret"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := sitePath(test.rest)
			if (err == nil) != test.ok {
				t.Fatalf("sitePath(%q) error = %v, want ok %v", test.rest, err, test.ok)
			}

			if got != test.want {
				t.Fatalf("sitePath(%q) = %q, want %q", test.rest, got, test.want)
			}
		})
	}
}

func TestContentType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file string
		want string
	}{
		{name: "html", file: "index.html", want: "text/html; charset=utf-8"},
		{name: "png", file: "logo.png", want: "image/png"},
		{name: "unknown", file: "data.unknown", want: defaultType},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := contentType(test.file); got != test.want {
				t.Fatalf("contentType(%q) = %q, want %q", test.file, got, test.want)
			}
		})
	}
}

func TestHandleServesIndex(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site":            {kind: remotefiles.KindDirectory},
		"/site/index.html": {kind: remotefiles.KindFile, data: "hello", hash: "abc"},
	})

	recorder := serve(t, site, http.MethodGet, "/~alice/", nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if recorder.Body.String() != "hello" {
		t.Fatalf("body = %q, want %q", recorder.Body.String(), "hello")
	}

	if got := recorder.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want html", got)
	}

	if got := recorder.Header().Get("Cache-Control"); got != htmlCache {
		t.Fatalf("Cache-Control = %q, want %q", got, htmlCache)
	}

	if got := recorder.Header().Get("ETag"); got != `"abc"` {
		t.Fatalf("ETag = %q, want %q", got, `"abc"`)
	}

	if got := recorder.Header().Get(headerContentSecurityPolicy); !strings.Contains(got, "sandbox") {
		t.Fatalf("Content-Security-Policy = %q, want sandbox", got)
	}

	if got := recorder.Header().Get(headerXContentTypeOptions); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
}

func TestHandleServesAsset(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site/style.css": {kind: remotefiles.KindFile, data: "body{}"},
	})

	recorder := serve(t, site, http.MethodGet, "/~alice/style.css", nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if got := recorder.Header().Get("Content-Type"); got != "text/css; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want css", got)
	}

	if got := recorder.Header().Get("Cache-Control"); got != assetCache {
		t.Fatalf("Cache-Control = %q, want %q", got, assetCache)
	}
}

func TestHandleRootWithoutSlashServesIndex(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site":            {kind: remotefiles.KindDirectory},
		"/site/index.html": {kind: remotefiles.KindFile, data: "hello"},
	})

	recorder := serve(t, site, http.MethodGet, "/~alice", nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if recorder.Body.String() != "hello" {
		t.Fatalf("body = %q, want %q", recorder.Body.String(), "hello")
	}
}

func TestHandleRedirectsDirectory(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site":     {kind: remotefiles.KindDirectory},
		"/site/foo": {kind: remotefiles.KindDirectory},
	})

	recorder := serve(t, site, http.MethodGet, "/~alice/foo", nil)

	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusFound)
	}

	if got := recorder.Header().Get("Location"); got != "/~alice/foo/" {
		t.Fatalf("Location = %q, want %q", got, "/~alice/foo/")
	}
}

func TestHandleConditionalRequest(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site/style.css": {kind: remotefiles.KindFile, data: "body{}", hash: "abc"},
	})

	recorder := serve(t, site, http.MethodGet, "/~alice/style.css", http.Header{
		"If-None-Match": []string{`"abc"`},
	})

	if recorder.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotModified)
	}
}

func TestHandleHeadHasNoBody(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site/style.css": {kind: remotefiles.KindFile, data: "body{}"},
	})

	recorder := serve(t, site, http.MethodHead, "/~alice/style.css", nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if recorder.Body.Len() != 0 {
		t.Fatalf("body length = %d, want 0", recorder.Body.Len())
	}
}

func TestHandleUnknownUser(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site/index.html": {kind: remotefiles.KindFile, data: "hello"},
	})
	site.users = fakeUsers{}

	recorder := serve(t, site, http.MethodGet, "/~alice/", nil)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
}

func TestHandleMissingSite(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{})

	recorder := serve(t, site, http.MethodGet, "/~alice/", nil)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
}

func TestHandleSiteRootIsFile(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site": {kind: remotefiles.KindFile, data: "not a site"},
	})

	recorder := serve(t, site, http.MethodGet, "/~alice/", nil)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
}

func TestHandleRejectsMethod(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{})

	recorder := serve(t, site, http.MethodPost, "/~alice/", nil)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
	}

	if got := recorder.Header().Get("Allow"); got != "GET, HEAD" {
		t.Fatalf("Allow = %q, want %q", got, "GET, HEAD")
	}
}

type testFile struct {
	kind remotefiles.Kind
	data string
	hash string
}

type fakeUsers struct {
	uids map[string]int64
}

// UID implements Users.
func (u fakeUsers) UID(username string) (int64, bool) {
	if u.uids == nil {
		return 1, true
	}

	uid, ok := u.uids[username]

	return uid, ok
}

type fakeFiles struct {
	files map[int64]*fakeFileSystem
}

// For implements Files.
func (f fakeFiles) For(uid int64) FileSystem {
	return f.files[uid]
}

type fakeFileSystem struct {
	files map[string]testFile
}

// Stat implements FileSystem.
func (f *fakeFileSystem) Stat(_ context.Context, path string) (remotefiles.Inode, error) {
	file, ok := f.files[path]
	if !ok {
		return remotefiles.Inode{}, fmt.Errorf("%w: %s", remotefiles.ErrNotFound, path)
	}

	return remotefiles.Inode{
		Name: path,
		Kind: file.kind,
		Hash: remotefiles.Hash(file.hash),
	}, nil
}

// Open implements FileSystem.
func (f *fakeFileSystem) Open(_ context.Context, path string) (remotefiles.File, error) {
	file, ok := f.files[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s", remotefiles.ErrNotFound, path)
	}

	return &fakeFile{
		Reader: bytes.NewReader([]byte(file.data)),
		inode:  remotefiles.Inode{Name: path, Kind: file.kind},
	}, nil
}

type fakeFile struct {
	*bytes.Reader

	inode remotefiles.Inode
}

// Close implements File.
func (f *fakeFile) Close() error {
	return nil
}

// Stat implements File.
func (f *fakeFile) Stat() (remotefiles.Inode, error) {
	return f.inode, nil
}

func newTestSite(t *testing.T, files map[string]testFile) *StaticSite {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))

	httpLog, err := httplog.NewHTTPLog(httplog.HTTPLogConfig{Level: "info"}, logger)
	if err != nil {
		t.Fatalf("NewHTTPLog: %v", err)
	}

	return &StaticSite{
		logger:  logger,
		httpLog: httpLog,
		users:   fakeUsers{},
		files: fakeFiles{files: map[int64]*fakeFileSystem{
			1: {files: files},
		}},
	}
}

func serve(
	t *testing.T,
	site *StaticSite,
	method string,
	target string,
	headers http.Header,
) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(method, target, nil)

	for name, values := range headers {
		for _, value := range values {
			request.Header.Add(name, value)
		}
	}

	recorder := httptest.NewRecorder()
	site.Handler("").ServeHTTP(recorder, request)

	return recorder
}
