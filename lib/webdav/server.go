package webdav

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"

	daverr "github.com/teapotovh/teapot/lib/webdav/error"
	"github.com/teapotovh/teapot/lib/webdav/internal"
)

// ErrDestinationOutsidePrefix is returned when a COPY or MOVE destination is
// not under the prefix.
var ErrDestinationOutsidePrefix = errors.New("webdav: destination is not under the prefix")

// ErrRootPath is returned when a DELETE, COPY or MOVE request uses the root.
var ErrRootPath = errors.New("webdav: cannot change the root")

// ErrPathOverlap is returned when the source and the destination of a COPY or
// MOVE are the same, or when one contains the other.
var ErrPathOverlap = errors.New("webdav: source and destination overlap")

// ErrDestinationOtherHost is returned when the destination of a COPY or MOVE is
// on another host.
var ErrDestinationOtherHost = errors.New("webdav: destination is on another host")

// FileSystem is a WebDAV server backend.
type FileSystem interface {
	Open(ctx context.Context, name string) (io.ReadCloser, error)
	Stat(ctx context.Context, name string) (*FileInfo, error)
	ReadDir(ctx context.Context, name string) ([]FileInfo, error)
	Create(
		ctx context.Context,
		name string,
		body io.ReadCloser,
		opts *CreateOptions,
	) (fileInfo *FileInfo, created bool, err error)
	RemoveAll(ctx context.Context, name string, opts *RemoveAllOptions) error
	Mkdir(ctx context.Context, name string) error
	Copy(ctx context.Context, name, dest string, options *CopyOptions) (created bool, err error)
	Move(ctx context.Context, name, dest string, options *MoveOptions) (created bool, err error)
}

// Handler handles WebDAV HTTP requests. It can be used to create a WebDAV
// server.
type Handler struct {
	FileSystem FileSystem
	Prefix     string
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.FileSystem == nil {
		http.Error(w, "webdav: no filesystem available", http.StatusInternalServerError)
		return
	}

	b := backend{
		FileSystem: h.FileSystem,
		Prefix:     strings.TrimSuffix(h.Prefix, "/"),
	}
	hh := internal.Handler{Backend: &b}
	hh.ServeHTTP(w, r)
}

// NewHTTPError creates a new error that is associated with an HTTP status code
// and optionally an error that lead to it. Backends can use this functions to
// return errors that convey some semantics (e.g. 404 not found, 403 access
// denied, etc.) while also providing an (optional) arbitrary error context
// (intended for humans).
func NewHTTPError(statusCode int, cause error) error {
	return &daverr.HTTPError{Code: statusCode, Err: cause}
}

type backend struct {
	FileSystem FileSystem
	Prefix     string
}

func (b *backend) Options(r *http.Request) (caps []string, allow []string, err error) {
	fi, err := b.FileSystem.Stat(r.Context(), r.URL.Path)
	if daverr.IsNotFound(err) {
		return nil, []string{http.MethodOptions, http.MethodPut, MethodMkcol}, nil
	} else if err != nil {
		return nil, nil, err
	}

	allow = []string{
		http.MethodOptions,
		http.MethodDelete,
		MethodPropFind,
		MethodCopy,
		MethodMove,
	}

	if !fi.IsDir {
		allow = append(allow, http.MethodHead, http.MethodGet, http.MethodPut)
	}

	return nil, allow, nil
}

func (b *backend) HeadGet(w http.ResponseWriter, r *http.Request) (err error) {
	fi, err := b.FileSystem.Stat(r.Context(), r.URL.Path)
	if err != nil {
		return err
	}

	if fi.IsDir {
		return &daverr.HTTPError{Code: http.StatusMethodNotAllowed}
	}

	f, err := b.FileSystem.Open(r.Context(), r.URL.Path)
	if err != nil {
		return err
	}
	defer func() {
		if e := f.Close(); e != nil && err == nil {
			err = fmt.Errorf("error while closing result: %w", e)
		}
	}()

	w.Header().Set("Content-Length", strconv.FormatInt(fi.Size, 10))

	if fi.MIMEType != "" {
		w.Header().Set("Content-Type", fi.MIMEType)
	}

	if !fi.ModTime.IsZero() {
		w.Header().Set("Last-Modified", fi.ModTime.UTC().Format(http.TimeFormat))
	}

	if fi.ETag != "" {
		w.Header().Set("ETag", internal.ETag(fi.ETag).String())
	}

	if rs, ok := f.(io.ReadSeeker); ok {
		// If it's an io.Seeker, use http.ServeContent which supports ranges
		http.ServeContent(w, r, r.URL.Path, fi.ModTime, rs)
	} else {
		if r.Method != http.MethodHead {
			if _, err := io.Copy(w, f); err != nil {
				return fmt.Errorf("error while streaming output: %w", err)
			}
		}
	}

	return nil
}

func (b *backend) PropFind(
	r *http.Request,
	propfind *internal.PropFind,
	depth internal.Depth,
) (*internal.MultiStatus, error) {
	// TODO: use partial error Response on error
	fi, err := b.FileSystem.Stat(r.Context(), r.URL.Path)
	if err != nil {
		return nil, err
	}

	if depth == internal.DepthInfinity && fi.IsDir {
		return nil, &daverr.HTTPError{
			Code: http.StatusForbidden,
			Err: &internal.Error{Raw: []internal.RawXMLValue{
				*internal.NewRawXMLElement(internal.PropFindFiniteDepthName, nil, nil),
			}},
		}
	}

	var resps []internal.Response

	if depth != internal.DepthZero && fi.IsDir {
		children, err := b.FileSystem.ReadDir(r.Context(), r.URL.Path)
		if err != nil {
			return nil, err
		}

		resps = make([]internal.Response, len(children))
		for i, child := range children {
			resp, err := b.propFindFile(propfind, &child)
			if err != nil {
				return nil, err
			}

			resps[i] = *resp
		}
	} else {
		resp, err := b.propFindFile(propfind, fi)
		if err != nil {
			return nil, err
		}

		resps = []internal.Response{*resp}
	}

	return internal.NewMultiStatus(resps...), nil
}

func (b *backend) PropPatch(r *http.Request, update *internal.PropertyUpdate) (*internal.Response, error) {
	fi, err := b.FileSystem.Stat(r.Context(), r.URL.Path)
	if err != nil {
		return nil, err
	}

	resp := &internal.Response{Hrefs: []internal.Href{{Path: b.Prefix + fi.Path}}}

	for _, set := range update.Set {
		for _, raw := range set.Prop.Raw {
			xmlName, ok := raw.XMLName()
			if !ok {
				continue
			}

			emptyVal := internal.NewRawXMLElement(xmlName, nil, nil)

			if err := resp.EncodeProp(http.StatusForbidden, emptyVal); err != nil {
				return nil, err
			}
		}
	}

	for _, remove := range update.Remove {
		for _, raw := range remove.Prop.Raw {
			xmlName, ok := raw.XMLName()
			if !ok {
				continue
			}

			emptyVal := internal.NewRawXMLElement(xmlName, nil, nil)

			if err := resp.EncodeProp(http.StatusForbidden, emptyVal); err != nil {
				return nil, err
			}
		}
	}

	if len(resp.PropStats) == 0 {
		return nil, daverr.HTTPErrorf(http.StatusBadRequest,
			"webdav: request missing properties to update")
	}

	return resp, nil
}

func (b *backend) Put(w http.ResponseWriter, r *http.Request) error {
	ifNoneMatch := IfNoneMatch(r.Header)
	ifMatch := IfMatch(r.Header)

	opts := CreateOptions{
		IfNoneMatch: ifNoneMatch,
		IfMatch:     ifMatch,
	}

	fi, created, err := b.FileSystem.Create(r.Context(), r.URL.Path, r.Body, &opts)
	if err != nil {
		return err
	}

	if fi.MIMEType != "" {
		w.Header().Set("Content-Type", fi.MIMEType)
	}

	if !fi.ModTime.IsZero() {
		w.Header().Set("Last-Modified", fi.ModTime.UTC().Format(http.TimeFormat))
	}

	if fi.ETag != "" {
		w.Header().Set("ETag", internal.ETag(fi.ETag).String())
	}

	if created {
		w.WriteHeader(http.StatusCreated)
	} else {
		w.WriteHeader(http.StatusNoContent)
	}

	return nil
}

func (b *backend) Delete(r *http.Request) error {
	if path.Clean("/"+r.URL.Path) == "/" {
		return NewHTTPError(http.StatusForbidden, ErrRootPath)
	}

	ifNoneMatch := IfNoneMatch(r.Header)
	ifMatch := IfMatch(r.Header)

	opts := RemoveAllOptions{
		IfNoneMatch: ifNoneMatch,
		IfMatch:     ifMatch,
	}

	return b.FileSystem.RemoveAll(r.Context(), r.URL.Path, &opts)
}

func (b *backend) Mkcol(r *http.Request) error {
	if !internal.IsRequestBodyEmpty(r) {
		return daverr.HTTPErrorf(
			http.StatusUnsupportedMediaType,
			"webdav: request body not supported in MKCOL request",
		)
	}

	err := b.FileSystem.Mkdir(r.Context(), r.URL.Path)
	if daverr.IsNotFound(err) {
		return &daverr.HTTPError{Code: http.StatusConflict, Err: err}
	}

	return err
}

func (b *backend) Copy(r *http.Request, dest *internal.Href, recursive, overwrite bool) (created bool, err error) {
	options := CopyOptions{
		NoRecursive: !recursive,
		NoOverwrite: !overwrite,
	}

	dst, err := b.destination(r, dest)
	if err != nil {
		return false, err
	}

	if err := checkPaths(r.URL.Path, dst); err != nil {
		return false, err
	}

	created, err = b.FileSystem.Copy(r.Context(), r.URL.Path, dst, &options)
	if os.IsExist(err) {
		return false, &daverr.HTTPError{Code: http.StatusPreconditionFailed, Err: err}
	}

	return created, err
}

func (b *backend) Move(r *http.Request, dest *internal.Href, overwrite bool) (created bool, err error) {
	options := MoveOptions{
		NoOverwrite: !overwrite,
	}

	dst, err := b.destination(r, dest)
	if err != nil {
		return false, err
	}

	if err := checkPaths(r.URL.Path, dst); err != nil {
		return false, err
	}

	created, err = b.FileSystem.Move(r.Context(), r.URL.Path, dst, &options)
	if os.IsExist(err) {
		return false, &daverr.HTTPError{Code: http.StatusPreconditionFailed, Err: err}
	}

	return created, err
}

func (b *backend) destination(r *http.Request, dest *internal.Href) (string, error) {
	if dest.Host != "" && dest.Host != r.Host {
		return "", NewHTTPError(http.StatusBadGateway, ErrDestinationOtherHost)
	}

	p, ok := strings.CutPrefix(dest.Path, b.Prefix)
	if !ok || (p != "" && !strings.HasPrefix(p, "/")) {
		return "", NewHTTPError(http.StatusBadGateway, ErrDestinationOutsidePrefix)
	}

	if p == "" {
		return "/", nil
	}

	return p, nil
}

func checkPaths(src, dst string) error {
	src, dst = path.Clean("/"+src), path.Clean("/"+dst)
	if src == "/" || dst == "/" {
		return NewHTTPError(http.StatusForbidden, ErrRootPath)
	}

	if src == dst || strings.HasPrefix(dst, src+"/") || strings.HasPrefix(src, dst+"/") {
		return NewHTTPError(http.StatusForbidden, ErrPathOverlap)
	}

	return nil
}

func (b *backend) propFindFile(propfind *internal.PropFind, fi *FileInfo) (*internal.Response, error) {
	props := make(map[xml.Name]internal.PropFindFunc)

	props[internal.ResourceTypeName] = func(*internal.RawXMLValue) (any, error) {
		var types []xml.Name
		if fi.IsDir {
			types = append(types, internal.CollectionName)
		}

		return internal.NewResourceType(types...), nil
	}

	if !fi.IsDir {
		props[internal.GetContentLengthName] = internal.PropFindValue(&internal.GetContentLength{
			Length: fi.Size,
		})

		if !fi.ModTime.IsZero() {
			props[internal.GetLastModifiedName] = internal.PropFindValue(&internal.GetLastModified{
				LastModified: internal.Time(fi.ModTime),
			})
		}

		if fi.MIMEType != "" {
			props[internal.GetContentTypeName] = internal.PropFindValue(&internal.GetContentType{
				Type: fi.MIMEType,
			})
		}

		if fi.ETag != "" {
			props[internal.GetETagName] = internal.PropFindValue(&internal.GetETag{
				ETag: internal.ETag(fi.ETag),
			})
		}
	}

	href := b.Prefix + fi.Path
	if fi.IsDir && !strings.HasSuffix(href, "/") {
		href += "/"
	}

	return internal.NewPropFindResponse(href, propfind, props)
}

// BackendSuppliedHomeSet represents either a CalDAV calendar-home-set or a
// CardDAV addressbook-home-set. It should only be created via
// caldav.NewCalendarHomeSet or carddav.NewAddressBookHomeSet. Only to
// be used server-side, for listing a user's home sets as determined by the
// (external) backend.
type BackendSuppliedHomeSet interface {
	GetXMLName() xml.Name
}

// UserPrincipalBackend can determine the current user's principal URL for a
// given request context.
type UserPrincipalBackend interface {
	CurrentUserPrincipal(ctx context.Context) (string, error)
}

// Capability indicates the features that a server supports.
type Capability string

// ServePrincipalOptions holds options for ServePrincipal.
type ServePrincipalOptions struct {
	CurrentUserPrincipalPath string
	HomeSets                 []BackendSuppliedHomeSet
	Capabilities             []Capability
}

// ServePrincipal replies to requests for a principal URL.
func ServePrincipal(w http.ResponseWriter, r *http.Request, options *ServePrincipalOptions) {
	switch r.Method {
	case http.MethodOptions:
		caps := []string{"1", "3"}
		for _, c := range options.Capabilities {
			caps = append(caps, string(c))
		}

		allow := []string{http.MethodOptions, MethodPropFind, MethodReport, http.MethodDelete, MethodMkcol}

		w.Header().Add("DAV", strings.Join(caps, ", "))
		w.Header().Add("Allow", strings.Join(allow, ", "))
		w.WriteHeader(http.StatusNoContent)
	case MethodPropFind:
		if err := servePrincipalPropfind(w, r, options); err != nil {
			internal.ServeError(w, err)
		}
	default:
		http.Error(w, "unsupported method", http.StatusMethodNotAllowed)
	}
}

func servePrincipalPropfind(w http.ResponseWriter, r *http.Request, options *ServePrincipalOptions) error {
	var propfind internal.PropFind
	if err := internal.DecodeXMLRequest(r, &propfind); err != nil {
		return err
	}

	props := map[xml.Name]internal.PropFindFunc{
		internal.ResourceTypeName: internal.PropFindValue(internal.NewResourceType(internal.PrincipalName)),
		internal.CurrentUserPrincipalName: internal.PropFindValue(&internal.CurrentUserPrincipal{
			Href: internal.Href{Path: options.CurrentUserPrincipalPath},
		}),
	}

	// TODO: handle Depth and more properties

	for _, homeSet := range options.HomeSets {
		props[homeSet.GetXMLName()] = internal.PropFindValue(homeSet)
	}

	resp, err := internal.NewPropFindResponse(r.URL.Path, &propfind, props)
	if err != nil {
		return err
	}

	ms := internal.NewMultiStatus(*resp)

	return internal.ServeMultiStatus(w, ms)
}
