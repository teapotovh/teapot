package wellknown

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errResolverFailed = errors.New("resolver failed")

func TestResolverHostServerRequest(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, Prefix+string(Caldav), nil)

	target, err := ResolverHost(req)
	require.NoError(t, err)
	require.NotNil(t, target.endpoint)
	require.Nil(t, target.json)

	// Server-side requests do not carry a scheme, so the resulting location is
	// a scheme-relative URL pointing at the origin root.
	assert.Equal(t, "//example.com", *target.endpoint)
}

func TestResolverHostAbsoluteURL(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "https://calendar.example.com"+Prefix+string(Caldav), nil)

	target, err := ResolverHost(req)
	require.NoError(t, err)
	require.NotNil(t, target.endpoint)
	require.Nil(t, target.json)

	assert.Equal(t, "https://calendar.example.com", *target.endpoint)
}

func TestResolverHostPath(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "https://files.example.com"+Prefix+string(Webdav), nil)

	target, err := ResolverHostPath("/dav")(req)
	require.NoError(t, err)
	require.NotNil(t, target.endpoint)
	require.Nil(t, target.json)

	assert.Equal(t, "https://files.example.com/dav", *target.endpoint)
}

func TestResolverEndpoint(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "https://teapot.example.com"+Prefix+string(Webdav), nil)

	target, err := ResolverEndpoint("https://files.example.com/dav")(req)
	require.NoError(t, err)
	require.NotNil(t, target.endpoint)
	require.Nil(t, target.json)

	assert.Equal(t, "https://files.example.com/dav", *target.endpoint)
}

func TestWellKnownServeHTTP(t *testing.T) {
	t.Parallel()

	wellKnown := WellKnown{
		Caldav: ResolverHost,
	}

	tests := []struct {
		name     string
		path     string
		status   int
		location string
	}{
		{
			name:     "caldav redirects to the origin",
			path:     Prefix + string(Caldav),
			status:   http.StatusPermanentRedirect,
			location: "//example.com",
		},
		{
			name:   "unregistered service",
			path:   Prefix + "carddav",
			status: http.StatusNotFound,
		},
		{
			name:   "empty service",
			path:   Prefix,
			status: http.StatusNotFound,
		},
		{
			name:   "missing prefix",
			path:   "/foo",
			status: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()

			wellKnown.ServeHTTP(rec, req)

			resp := rec.Result()
			defer func() { _ = resp.Body.Close() }()

			require.Equal(t, tt.status, resp.StatusCode)
			assert.Equal(t, tt.location, resp.Header.Get("Location"))
			assert.Equal(t, "*", resp.Header.Get(headerAccessControlAllowOrigin))
		})
	}
}

func TestWellKnownContent(t *testing.T) {
	t.Parallel()

	body := json.RawMessage(`{"m.server":"matrix.example.com:443"}`)
	wellKnown := WellKnown{
		MatrixServer: ResolverJSON(body),
	}

	req := httptest.NewRequest(http.MethodGet, Prefix+string(MatrixServer), nil)
	rec := httptest.NewRecorder()

	wellKnown.ServeHTTP(rec, req)

	resp := rec.Result()
	defer func() { _ = resp.Body.Close() }()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, contentTypeJSON, resp.Header.Get(headerContentType))
	assert.Equal(t, "*", resp.Header.Get(headerAccessControlAllowOrigin))

	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.Equal(t, string(body), string(data))
}

func TestWellKnownXML(t *testing.T) {
	t.Parallel()

	body := []byte(`<clientConfig version="1.1" />`)
	wellKnown := WellKnown{
		AutoconfigMail: ResolverXML(body),
	}

	req := httptest.NewRequest(http.MethodGet, Prefix+string(AutoconfigMail), nil)
	rec := httptest.NewRecorder()

	wellKnown.ServeHTTP(rec, req)

	resp := rec.Result()
	defer func() { _ = resp.Body.Close() }()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, contentTypeXML, resp.Header.Get(headerContentType))
	assert.Equal(t, "*", resp.Header.Get(headerAccessControlAllowOrigin))

	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.Equal(t, string(body), string(data))
}

func TestWellKnownResolverError(t *testing.T) {
	t.Parallel()

	wellKnown := WellKnown{
		Caldav: Resolver(func(*http.Request) (Target, error) {
			return Target{}, errResolverFailed
		}),
	}

	req := httptest.NewRequest(http.MethodGet, Prefix+string(Caldav), nil)
	rec := httptest.NewRecorder()

	wellKnown.ServeHTTP(rec, req)

	resp := rec.Result()
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
}

func TestWellKnownInvalidTarget(t *testing.T) {
	t.Parallel()

	wellKnown := WellKnown{
		Caldav: Resolver(func(*http.Request) (Target, error) {
			return Target{}, nil
		}),
	}

	req := httptest.NewRequest(http.MethodGet, Prefix+string(Caldav), nil)
	rec := httptest.NewRecorder()

	wellKnown.ServeHTTP(rec, req)

	resp := rec.Result()
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
}
