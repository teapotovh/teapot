package internal

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	daverr "github.com/teapotovh/teapot/lib/webdav/error"
)

var ErrNoBackendAvailable = errors.New("webdav: no backend available")

func xmlEncode[T any](w http.ResponseWriter, value T) error {
	encoder, err := ServeXML(w)
	if err != nil {
		return fmt.Errorf("error while creating XML encoder: %w", err)
	}

	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("error while XML encoding: %w", err)
	}

	return nil
}

func ServeError(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError

	if httpErr, ok := errors.AsType[*daverr.HTTPError](err); ok {
		code = httpErr.Code
	}

	if errElt, ok := errors.AsType[*Error](err); ok {
		w.WriteHeader(code)
		// If we fail to report an error, we're explicitly discarding it
		_ = xmlEncode(w, errElt)

		return
	}

	http.Error(w, err.Error(), code)
}

func isContentXML(h http.Header) (bool, error) {
	ct := h.Get("Content-Type")
	if ct == "" {
		return true, nil
	}

	t, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false, daverr.HTTPErrorf(http.StatusBadRequest, "webdav: malformed Content-Type: %w", err)
	}

	return t == "application/xml" || t == "text/xml", nil
}

func DecodeXMLRequest(r *http.Request, v any) error {
	ok, err := isContentXML(r.Header)
	if err != nil {
		return err
	}

	if !ok {
		return daverr.HTTPErrorf(http.StatusBadRequest, "webdav: expected application/xml request")
	}

	if err := xml.NewDecoder(r.Body).Decode(v); err != nil {
		return &daverr.HTTPError{Code: http.StatusBadRequest, Err: err}
	}

	return nil
}

func IsRequestBodyEmpty(r *http.Request) bool {
	_, err := r.Body.Read(nil)
	return err == io.EOF
}

func ServeXML(w http.ResponseWriter) (*xml.Encoder, error) {
	w.Header().Add("Content-Type", "application/xml; charset=\"utf-8\"")

	if _, err := w.Write([]byte(xml.Header)); err != nil {
		return nil, fmt.Errorf("error while writing XML header: %w", err)
	}

	return xml.NewEncoder(w), nil
}

func ServeMultiStatus(w http.ResponseWriter, ms *MultiStatus) error {
	// TODO: streaming
	w.WriteHeader(http.StatusMultiStatus)
	return xmlEncode(w, ms)
}

type Backend interface {
	Options(r *http.Request) (caps []string, allow []string, err error)
	HeadGet(w http.ResponseWriter, r *http.Request) error
	PropFind(r *http.Request, pf *PropFind, depth Depth) (*MultiStatus, error)
	PropPatch(r *http.Request, pu *PropertyUpdate) (*Response, error)
	Put(w http.ResponseWriter, r *http.Request) error
	Delete(r *http.Request) error
	Mkcol(r *http.Request) error
	Copy(r *http.Request, dest *Href, recursive, overwrite bool) (created bool, err error)
	Move(r *http.Request, dest *Href, overwrite bool) (created bool, err error)
}

type WithMkcalendar interface {
	Mkcalendar(r *http.Request) error
}

type Handler struct {
	Backend Backend
}

//nolint:gocyclo
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var err error
	if h.Backend == nil {
		err = ErrNoBackendAvailable
	} else {
		switch r.Method {
		case http.MethodOptions:
			err = h.handleOptions(w, r)
		case http.MethodGet, http.MethodHead:
			err = h.Backend.HeadGet(w, r)
		case http.MethodPut:
			err = h.Backend.Put(w, r)
		case http.MethodDelete:
			// TODO: send a multistatus in case of partial failure
			err = h.Backend.Delete(r)
			if err == nil {
				w.WriteHeader(http.StatusNoContent)
			}
		case MethodPropFind:
			err = h.handlePropfind(w, r)
		case MethodPropPatch:
			err = h.handleProppatch(w, r)
		case MethodMkcol:
			err = h.Backend.Mkcol(r)
			if err == nil {
				w.WriteHeader(http.StatusCreated)
			}
		case MethodMkcalendar:
			if withMkcalendar, ok := h.Backend.(WithMkcalendar); ok {
				err = withMkcalendar.Mkcalendar(r)
				if err == nil {
					w.WriteHeader(http.StatusCreated)
				}
			} else {
				err = h.methodNotAllowed(w, r, "webdav: server does not support MKCALENDAR")
			}
		case MethodCopy, MethodMove:
			err = h.handleCopyMove(w, r)
		default:
			err = h.methodNotAllowed(w, r, "webdav: unsupported method")
		}
	}

	if err != nil {
		ServeError(w, err)
	}
}

func (h *Handler) methodNotAllowed(w http.ResponseWriter, r *http.Request, message string) error {
	_, allow, err := h.Backend.Options(r)
	if err != nil {
		return err
	}

	w.Header().Set("Allow", strings.Join(allow, ", "))

	return daverr.HTTPErrorf(http.StatusMethodNotAllowed, "%s", message)
}

func (h *Handler) handleOptions(w http.ResponseWriter, r *http.Request) error {
	caps, allow, err := h.Backend.Options(r)
	if err != nil {
		return err
	}

	caps = append([]string{"1", "3"}, caps...)

	w.Header().Add("DAV", strings.Join(caps, ", "))
	w.Header().Add("Allow", strings.Join(allow, ", "))
	w.WriteHeader(http.StatusNoContent)

	return nil
}

func validatePropFind(propfind *PropFind) error {
	count := 0

	if propfind.Prop != nil {
		count++
	}

	if propfind.AllProp != nil {
		count++
	}

	if propfind.PropName != nil {
		count++
	}

	if count > 1 {
		return daverr.HTTPErrorf(
			http.StatusBadRequest,
			"webdav: propfind must contain only one of prop, allprop or propname",
		)
	}

	if len(propfind.Any) > 0 {
		return daverr.HTTPErrorf(http.StatusBadRequest, "webdav: propfind contains an unknown element")
	}

	return nil
}

func (h *Handler) handlePropfind(w http.ResponseWriter, r *http.Request) error {
	var propfind PropFind
	if IsRequestBodyEmpty(r) {
		// NOTE: properly handle PROPFIND requests without a body,
		// regardless of the "Content-Type" header of the request.
		propfind.AllProp = &struct{}{}
	} else {
		if err := DecodeXMLRequest(r, &propfind); err != nil {
			return err
		}

		if err := validatePropFind(&propfind); err != nil {
			return err
		}
	}

	depth := DepthInfinity

	if s := r.Header.Get("Depth"); s != "" {
		var err error

		depth, err = ParseDepth(s)
		if err != nil {
			return &daverr.HTTPError{Code: http.StatusBadRequest, Err: err}
		}
	}

	ms, err := h.Backend.PropFind(r, &propfind, depth)
	if err != nil {
		return err
	}

	return ServeMultiStatus(w, ms)
}

type PropFindFunc func(raw *RawXMLValue) (any, error)

func PropFindValue(value any) PropFindFunc {
	return func(raw *RawXMLValue) (any, error) {
		return value, nil
	}
}

func NewPropFindResponse(path string, propfind *PropFind, props map[xml.Name]PropFindFunc) (*Response, error) {
	resp := &Response{Hrefs: []Href{{Path: path}}}

	if _, ok := props[ResourceTypeName]; !ok {
		props[ResourceTypeName] = PropFindValue(NewResourceType())
	}

	if propfind.PropName != nil {
		for xmlName := range props {
			emptyVal := NewRawXMLElement(xmlName, nil, nil)
			if err := resp.EncodeProp(http.StatusOK, emptyVal); err != nil {
				return nil, err
			}
		}
	} else if propfind.AllProp != nil {
		// TODO: add support for propfind.Include
		for xmlName, f := range props {
			emptyVal := NewRawXMLElement(xmlName, nil, nil)

			val, err := f(emptyVal)

			code := http.StatusOK
			if err != nil {
				// TODO: don't throw away error message here
				code = daverr.HTTPErrorFromError(err).Code
				val = emptyVal
			}

			if err := resp.EncodeProp(code, val); err != nil {
				return nil, err
			}
		}
	} else if prop := propfind.Prop; prop != nil {
		for _, raw := range prop.Raw {
			xmlName, ok := raw.XMLName()
			if !ok {
				continue
			}

			emptyVal := NewRawXMLElement(xmlName, nil, nil)

			var (
				code int
				val  any = emptyVal
			)

			f, ok := props[xmlName]
			if ok {
				if v, err := f(&raw); err != nil {
					// TODO: don't throw away error message here
					code = daverr.HTTPErrorFromError(err).Code
				} else {
					code = http.StatusOK
					val = v
				}
			} else {
				code = http.StatusNotFound
			}

			if err := resp.EncodeProp(code, val); err != nil {
				return nil, err
			}
		}
	} else {
		return nil, daverr.HTTPErrorf(
			http.StatusBadRequest,
			"webdav: request missing propname, allprop or prop element",
		)
	}

	return resp, nil
}

func (h *Handler) handleProppatch(w http.ResponseWriter, r *http.Request) error {
	var update PropertyUpdate
	if err := DecodeXMLRequest(r, &update); err != nil {
		return err
	}

	resp, err := h.Backend.PropPatch(r, &update)
	if err != nil {
		return err
	}

	ms := NewMultiStatus(*resp)

	return ServeMultiStatus(w, ms)
}

func parseDestination(h http.Header) (*Href, error) {
	destHref := h.Get("Destination")
	if destHref == "" {
		return nil, daverr.HTTPErrorf(http.StatusBadRequest, "webdav: missing Destination header in MOVE request")
	}

	dest, err := url.Parse(destHref)
	if err != nil {
		return nil, daverr.HTTPErrorf(
			http.StatusBadRequest,
			"webdav: marlformed Destination header in MOVE request: %v",
			err,
		)
	}

	return (*Href)(dest), nil
}

func (h *Handler) handleCopyMove(w http.ResponseWriter, r *http.Request) error {
	dest, err := parseDestination(r.Header)
	if err != nil {
		return err
	}

	overwrite := true
	if s := r.Header.Get("Overwrite"); s != "" {
		overwrite, err = ParseOverwrite(s)
		if err != nil {
			return err
		}
	}

	depth := DepthInfinity
	if s := r.Header.Get("Depth"); s != "" {
		depth, err = ParseDepth(s)
		if err != nil {
			return err
		}
	}

	var created bool

	if r.Method == MethodCopy {
		var recursive bool

		switch depth {
		case DepthZero:
			recursive = false
		case DepthOne:
			return daverr.HTTPErrorf(http.StatusBadRequest, `webdav: "Depth: 1" is not supported in COPY request`)
		case DepthInfinity:
			recursive = true
		}

		created, err = h.Backend.Copy(r, dest, recursive, overwrite)
	} else {
		if depth != DepthInfinity {
			return daverr.HTTPErrorf(
				http.StatusBadRequest,
				`webdav: only "Depth: infinity" is accepted in MOVE request`,
			)
		}

		created, err = h.Backend.Move(r, dest, overwrite)
	}

	if err != nil {
		return err
	}

	if created {
		w.WriteHeader(http.StatusCreated)
	} else {
		w.WriteHeader(http.StatusNoContent)
	}

	return nil
}
