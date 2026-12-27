package staticsite

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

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
		{name: "root", rest: "", want: "/site.teapot.ovh", ok: true},
		{name: "slash", rest: "/", want: "/site.teapot.ovh", ok: true},
		{name: "file", rest: "/index.html", want: "/site.teapot.ovh/index.html", ok: true},
		{name: "nested", rest: "/a/b", want: "/site.teapot.ovh/a/b", ok: true},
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
		"/site.teapot.ovh":            {kind: remotefiles.KindDirectory},
		"/site.teapot.ovh/index.html": {kind: remotefiles.KindFile, data: "hello", hash: "abc"},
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

	if got := recorder.Header().Get(headerCrossOriginResource); got != "same-origin" {
		t.Fatalf("Cross-Origin-Resource-Policy = %q, want %q", got, "same-origin")
	}

	if got := recorder.Header().Get(headerXContentTypeOptions); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
}

func TestHandleServesAsset(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site.teapot.ovh/style.css": {kind: remotefiles.KindFile, data: "body{}"},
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

	if got := recorder.Header().Get(headerContentSecurityPolicy); !strings.Contains(got, "sandbox") {
		t.Fatalf("Content-Security-Policy = %q, want sandbox", got)
	}

	if got := recorder.Header().Get(headerCrossOriginResource); got != "cross-origin" {
		t.Fatalf("Cross-Origin-Resource-Policy = %q, want %q", got, "cross-origin")
	}
}

func TestHandleServesSVG(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site.teapot.ovh/logo.svg": {kind: remotefiles.KindFile, data: "<svg></svg>"},
	})

	recorder := serve(t, site, http.MethodGet, "/~alice/logo.svg", nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if got := recorder.Header().Get(headerContentSecurityPolicy); !strings.Contains(got, "sandbox") {
		t.Fatalf("Content-Security-Policy = %q, want sandbox", got)
	}
}

func TestHandleServesAlias(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site.teapot.ovh":            {kind: remotefiles.KindDirectory},
		"/site.teapot.ovh/index.html": {kind: remotefiles.KindFile, data: "hello"},
	})

	recorder := serve(t, site, http.MethodGet, "/@alice/", nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if recorder.Body.String() != "hello" {
		t.Fatalf("body = %q, want %q", recorder.Body.String(), "hello")
	}
}

func TestHandleRedirectsDocs(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{})
	config := testWellKnownConfig()

	for _, target := range []string{"/", "/about", "/about/page"} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()

			recorder := serve(t, site, http.MethodGet, target, nil)

			if recorder.Code != http.StatusFound {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusFound)
			}

			if got := recorder.Header().Get("Location"); got != config.DocsURL {
				t.Fatalf("Location = %q, want %q", got, config.DocsURL)
			}
		})
	}
}

func TestWellKnownMatrix(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{})

	tests := []struct {
		name string
		path string
		body string
	}{
		{name: "server", path: "/.well-known/matrix/server", body: `{"m.server":"matrix.teapot.ovh:443"}`},
		{
			name: "client",
			path: "/.well-known/matrix/client",
			body: `{"m.homeserver":{"base_url":"https://matrix.teapot.ovh"},"org.matrix.msc3575.proxy":{"url":"https://matrix.teapot.ovh"}}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			recorder := serve(t, site, http.MethodGet, test.path, nil)

			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
			}

			if got := recorder.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want %q", got, "application/json")
			}

			if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "*" {
				t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, "*")
			}

			if got := recorder.Body.String(); got != test.body {
				t.Fatalf("body = %q, want %q", got, test.body)
			}
		})
	}
}

func TestWellKnownMailAutoconfig(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{})

	recorder := serve(t, site, http.MethodGet, "/.well-known/autoconfig/mail/config-v1.1.xml", nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if got := recorder.Header().Get("Content-Type"); got != "application/xml" {
		t.Fatalf("Content-Type = %q, want %q", got, "application/xml")
	}

	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, "*")
	}

	body := recorder.Body.String()
	for _, want := range []string{
		`<clientConfig version="1.1">`,
		`<domain>teapot.ovh</domain>`,
		`<hostname>imap.teapot.ovh</hostname>`,
		`<port>993</port>`,
		`<hostname>smtp.teapot.ovh</hostname>`,
		`<port>465</port>`,
		`<username>%EMAILLOCALPART%</username>`,
		`<authentication>password-cleartext</authentication>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("autoconfig body does not contain %q:\n%s", want, body)
		}
	}
}

func TestWellKnownOIDC(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{})
	config := testWellKnownConfig()

	recorder := serve(t, site, http.MethodGet, "/.well-known/openid-configuration", nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", got, "application/json")
	}

	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, "*")
	}

	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid discovery JSON: %v", err)
	}

	if got := body["issuer"]; got != config.OIDCIssuer {
		t.Fatalf("issuer = %v, want %q", got, config.OIDCIssuer)
	}

	if got := body["authorization_endpoint"]; got != config.OIDCAuthorizationEndpoint {
		t.Fatalf("authorization_endpoint = %v, want %q", got, config.OIDCAuthorizationEndpoint)
	}

	if got := body["token_endpoint"]; got != config.OIDCTokenEndpoint {
		t.Fatalf("token_endpoint = %v, want %q", got, config.OIDCTokenEndpoint)
	}

	if got := body["userinfo_endpoint"]; got != config.OIDCUserinfoEndpoint {
		t.Fatalf("userinfo_endpoint = %v, want %q", got, config.OIDCUserinfoEndpoint)
	}

	if got := body["jwks_uri"]; got != config.OIDCJWKSURI {
		t.Fatalf("jwks_uri = %v, want %q", got, config.OIDCJWKSURI)
	}

	if got := fmt.Sprint(body["response_types_supported"]); got != "[code]" {
		t.Fatalf("response_types_supported = %v, want [code]", got)
	}

	if got := fmt.Sprint(body["grant_types_supported"]); got != "[authorization_code refresh_token]" {
		t.Fatalf("grant_types_supported = %v, want [authorization_code refresh_token]", got)
	}
}

func TestWellKnownRedirects(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{})
	config := testWellKnownConfig()

	tests := []struct {
		name     string
		path     string
		location string
	}{
		{name: "caldav", path: "/.well-known/caldav", location: config.CalendarURL},
		{name: "webdav", path: "/.well-known/webdav", location: config.WebDavURL},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			recorder := serve(t, site, http.MethodGet, test.path, nil)

			if recorder.Code != http.StatusPermanentRedirect {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusPermanentRedirect)
			}

			if got := recorder.Header().Get("Location"); got != test.location {
				t.Fatalf("Location = %q, want %q", got, test.location)
			}
		})
	}
}

func TestHandleRedirectsDirectory(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site.teapot.ovh":         {kind: remotefiles.KindDirectory},
		"/site.teapot.ovh/foo":     {kind: remotefiles.KindDirectory},
		"/site.teapot.ovh/a?b":     {kind: remotefiles.KindDirectory},
		"/site.teapot.ovh/a#b":     {kind: remotefiles.KindDirectory},
		"/site.teapot.ovh/a%b":     {kind: remotefiles.KindDirectory},
		"/site.teapot.ovh/a b/c d": {kind: remotefiles.KindDirectory},
	})

	tests := []struct {
		name     string
		path     string
		location string
	}{
		{name: "root", path: "/~alice", location: "/~alice/"},
		{name: "directory", path: "/~alice/foo", location: "/~alice/foo/"},
		{name: "question mark", path: "/~alice/a%3Fb", location: "/~alice/a%3Fb/"},
		{name: "hash", path: "/~alice/a%23b", location: "/~alice/a%23b/"},
		{name: "percent", path: "/~alice/a%25b", location: "/~alice/a%25b/"},
		{name: "space", path: "/~alice/a%20b/c%20d", location: "/~alice/a%20b/c%20d/"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			recorder := serve(t, site, http.MethodGet, test.path, nil)

			if recorder.Code != http.StatusFound {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusFound)
			}

			if got := recorder.Header().Get("Location"); got != test.location {
				t.Fatalf("Location = %q, want %q", got, test.location)
			}
		})
	}
}

func TestHandleConditionalRequest(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site.teapot.ovh/style.css": {kind: remotefiles.KindFile, data: "body{}", hash: "abc"},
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
		"/site.teapot.ovh/style.css": {kind: remotefiles.KindFile, data: "body{}"},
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
		"/site.teapot.ovh/index.html": {kind: remotefiles.KindFile, data: "hello"},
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

func TestHandleUsesOpenInode(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{})

	const target = "/site.teapot.ovh/style.css"

	site.files = fakeFiles{files: map[int64]*fakeFileSystem{
		1: {
			files: map[string]testFile{
				target: {kind: remotefiles.KindFile, data: "old", hash: "old"},
			},
			open: map[string]testFile{
				target: {kind: remotefiles.KindFile, data: "new", hash: "new"},
			},
		},
	}}

	recorder := serve(t, site, http.MethodGet, "/~alice/style.css", nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if got := recorder.Body.String(); got != "new" {
		t.Fatalf("body = %q, want %q", got, "new")
	}

	if got := recorder.Header().Get("ETag"); got != `"new"` {
		t.Fatalf("ETag = %q, want %q", got, `"new"`)
	}
}

func TestHandleStoreError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want int
	}{
		{
			name: "internal",
			err:  status.Error(codes.Internal, "store failed"),
			want: http.StatusBadGateway,
		},
		{
			name: "unavailable",
			err:  status.Error(codes.Unavailable, "store unavailable"),
			want: http.StatusServiceUnavailable,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			site := newTestSite(t, map[string]testFile{})
			site.files = fakeFiles{files: map[int64]*fakeFileSystem{
				1: {openErr: test.err},
			}}

			recorder := serve(t, site, http.MethodGet, "/~alice/", nil)

			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d", recorder.Code, test.want)
			}
		})
	}
}

func TestHandleStoreCanceled(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	site := newTestSite(t, map[string]testFile{})
	site.logger = slog.New(slog.NewTextHandler(&logs, nil))
	site.files = fakeFiles{files: map[int64]*fakeFileSystem{
		1: {openErr: status.Error(codes.Canceled, "context canceled")},
	}}

	serve(t, site, http.MethodGet, "/~alice/", nil)

	if strings.Contains(logs.String(), "error while serving static site") {
		t.Fatalf("canceled request was logged as an error: %s", logs.String())
	}
}

func TestHandleOpenNotFound(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{})
	site.files = fakeFiles{files: map[int64]*fakeFileSystem{
		1: {
			files: map[string]testFile{
				"/site.teapot.ovh/style.css": {kind: remotefiles.KindFile, data: "body{}"},
			},
			openErr: fmt.Errorf("%w: missing", remotefiles.ErrNotFound),
		},
	}}

	recorder := serve(t, site, http.MethodGet, "/~alice/style.css", nil)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
}

func TestHandleSiteRootIsFile(t *testing.T) {
	t.Parallel()

	site := newTestSite(t, map[string]testFile{
		"/site.teapot.ovh": {kind: remotefiles.KindFile, data: "not a site"},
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

func testInode(path string, file testFile) remotefiles.Inode {
	return remotefiles.Inode{
		Name: path,
		Kind: file.kind,
		Hash: remotefiles.Hash(file.hash),
	}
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
	files   map[string]testFile
	open    map[string]testFile
	openErr error
}

// Open implements FileSystem.
func (f *fakeFileSystem) Open(_ context.Context, path string) (remotefiles.File, error) {
	if f.openErr != nil {
		return nil, f.openErr
	}

	file, ok := f.files[path]
	if opened, exists := f.open[path]; exists {
		file, ok = opened, true
	}

	if !ok {
		return nil, fmt.Errorf("%w: %s", remotefiles.ErrNotFound, path)
	}

	if file.kind == remotefiles.KindDirectory {
		return nil, remotefiles.ErrIsDirectory
	}

	return &fakeFile{
		Reader: bytes.NewReader([]byte(file.data)),
		inode:  testInode(path, file),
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

func testWellKnownConfig() WellKnownConfig {
	return WellKnownConfig{ //nolint:gosec // Public OIDC endpoint URLs.
		CalendarURL:               "https://calendar.teapot.ovh",
		WebDavURL:                 "https://files.teapot.ovh/dav",
		DocsURL:                   "https://docs.teapot.ovh/",
		MatrixURL:                 "https://matrix.teapot.ovh",
		MatrixServer:              "matrix.teapot.ovh:443",
		MailDomain:                "teapot.ovh",
		MailIMAP:                  "imap.teapot.ovh",
		MailSMTP:                  "smtp.teapot.ovh",
		OIDCIssuer:                "https://teapot.ovh",
		OIDCAuthorizationEndpoint: "https://user.teapot.ovh/oidc/authorize",
		OIDCTokenEndpoint:         "https://user.teapot.ovh/oidc/oauth/token",
		OIDCUserinfoEndpoint:      "https://user.teapot.ovh/oidc/userinfo",
		OIDCJWKSURI:               "https://user.teapot.ovh/oidc/keys",
	}
}

func newTestSite(t *testing.T, files map[string]testFile) *StaticSite {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))

	httpLog, err := httplog.NewHTTPLog(httplog.HTTPLogConfig{Level: "info"}, logger)
	if err != nil {
		t.Fatalf("NewHTTPLog: %v", err)
	}

	config := testWellKnownConfig()

	wellKnown, err := newWellKnown(config)
	if err != nil {
		t.Fatalf("newWellKnown: %v", err)
	}

	return &StaticSite{
		logger:    logger,
		httpLog:   httpLog,
		users:     fakeUsers{},
		wellKnown: wellKnown,
		docsURL:   config.DocsURL,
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
