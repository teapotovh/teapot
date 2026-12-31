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
	contentTypeXML                 = "application/xml"
)

// ErrInvalidTarget reports a target that was not built by a well-known helper.
var ErrInvalidTarget = errors.New("invalid well-known target")

type Service string

const (
	Caldav              Service = "caldav"
	Webdav              Service = "webdav"
	MatrixServer        Service = "matrix/server"
	MatrixClient        Service = "matrix/client"
	AutoconfigMail      Service = "autoconfig/mail/config-v1.1.xml"
	OpenIDConfiguration Service = "openid-configuration"
)

// XML is an XML well-known response body.
type XML []byte

// Target is a well-known response. Build it with a resolver helper.
type Target struct {
	endpoint *string
	json     *json.RawMessage
	xml      *XML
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

	if err := serveTarget(w, r, target); err != nil {
		if errors.Is(err, ErrInvalidTarget) {
			err = fmt.Errorf("serving well-known service %q: %w", service, err)
		}

		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func serveTarget(w http.ResponseWriter, r *http.Request, target Target) error {
	switch {
	case target.endpoint != nil:
		http.Redirect(w, r, *target.endpoint, http.StatusPermanentRedirect)
	case target.json != nil:
		w.Header().Set(headerContentType, contentTypeJSON)

		if _, err := w.Write(*target.json); err != nil {
			return fmt.Errorf("error while writing well-known JSON target: %w", err)
		}
	case target.xml != nil:
		w.Header().Set(headerContentType, contentTypeXML)

		if _, err := w.Write(*target.xml); err != nil {
			return fmt.Errorf("error while writing well-known XML target: %w", err)
		}
	default:
		return ErrInvalidTarget
	}

	return nil
}

// ResolverHost redirects to the request host.
var ResolverHost Resolver = func(r *http.Request) (Target, error) {
	url := url.URL{
		Scheme: r.URL.Scheme,
		Host:   r.Host,
	}
	endpoint := url.String()

	return Target{endpoint: &endpoint}, nil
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

		return Target{endpoint: &endpoint}, nil
	}
}

// ResolverEndpoint returns a resolver that redirects to endpoint.
func ResolverEndpoint(endpoint string) Resolver {
	return func(*http.Request) (Target, error) {
		return Target{endpoint: &endpoint}, nil
	}
}

// ResolverJSON returns a resolver that serves body as JSON.
func ResolverJSON(body json.RawMessage) Resolver {
	return func(*http.Request) (Target, error) {
		return Target{json: &body}, nil
	}
}

// ResolverXML returns a resolver that serves body as XML.
func ResolverXML(body []byte) Resolver {
	xmlBody := XML(body)

	return func(*http.Request) (Target, error) {
		return Target{xml: &xmlBody}, nil
	}
}
