package wellknown

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	Prefix    = "/.well-known/"
	Separator = "/"

	headerAccessControlAllowOrigin = "Access-Control-Allow-Origin"
	headerContentType              = "Content-Type"
	contentTypeJSON                = "application/json"
)

// ErrInvalidTarget reports a target that does not set exactly one field.
var ErrInvalidTarget = errors.New("invalid well-known target")

type Service string

const (
	Caldav       Service = "caldav"
	Webdav       Service = "webdav"
	MatrixServer Service = "matrix/server"
	MatrixClient Service = "matrix/client"
)

// Target is a well-known response. Set exactly one field.
type Target struct {
	// Endpoint is the redirect target.
	Endpoint *string
	// JSON is the response body.
	JSON *json.RawMessage
}

// Resolver returns the target for a well-known service.
type Resolver func(r *http.Request) (Target, error)

type WellKnown map[Service]Resolver

// ServeHTTP implements http.Handler.
func (h WellKnown) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(headerAccessControlAllowOrigin, "*")

	path := r.URL.Path
	if !strings.HasPrefix(path, Prefix) {
		http.NotFound(w, r)
		return
	}

	suffix := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(path, Prefix), Separator))
	if suffix == "" {
		http.NotFound(w, r)
		return
	}

	var (
		service  Service
		resolver Resolver
	)

	for key, candidate := range h {
		name := string(key)
		if suffix != name && !strings.HasPrefix(suffix, name+Separator) {
			continue
		}

		if resolver == nil || len(name) > len(service) {
			service = key
			resolver = candidate
		}
	}

	if resolver == nil {
		http.NotFound(w, r)
		return
	}

	target, err := resolver(r)
	if err != nil {
		err = fmt.Errorf("serving well-known service %q: %w", service, err)
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	switch {
	case target.Endpoint != nil && target.JSON == nil:
		http.Redirect(w, r, *target.Endpoint, http.StatusPermanentRedirect)
	case target.JSON != nil && target.Endpoint == nil:
		w.Header().Set(headerContentType, contentTypeJSON)

		if _, err := w.Write(*target.JSON); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	default:
		err := fmt.Errorf("serving well-known service %q: %w", service, ErrInvalidTarget)
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// ResolverHost redirects to the request host.
var ResolverHost Resolver = func(r *http.Request) (Target, error) {
	url := url.URL{
		Scheme: r.URL.Scheme,
		Host:   r.Host,
	}
	endpoint := url.String()

	return Target{Endpoint: &endpoint}, nil
}

// ResolverHostPath returns a resolver that redirects to path on the request host.
func ResolverHostPath(path string) Resolver {
	return func(r *http.Request) (Target, error) {
		url := url.URL{
			Scheme: r.URL.Scheme,
			Host:   r.Host,
			Path:   path,
		}
		endpoint := url.String()

		return Target{Endpoint: &endpoint}, nil
	}
}

// ResolverEndpoint returns a resolver that redirects to endpoint.
func ResolverEndpoint(endpoint string) Resolver {
	return func(*http.Request) (Target, error) {
		return Target{Endpoint: &endpoint}, nil
	}
}

// ResolverJSON returns a resolver that serves body as JSON.
func ResolverJSON(body json.RawMessage) Resolver {
	return func(*http.Request) (Target, error) {
		return Target{JSON: &body}, nil
	}
}
