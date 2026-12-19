package staticsite

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/grpcerror"
	"github.com/teapotovh/teapot/lib/remotefiles"
)

const (
	// SiteRoot is the directory that holds a user static site.
	SiteRoot = "/site.teapot.ovh"
	// IndexFile is the file served for a directory.
	IndexFile = "index.html"

	userPrefix      = "~"
	userPrefixAlias = "@"

	headerContentSecurityPolicy = "Content-Security-Policy"
	headerCrossOriginResource   = "Cross-Origin-Resource-Policy"
	headerReferrerPolicy        = "Referrer-Policy"
	headerXContentTypeOptions   = "X-Content-Type-Options"
	headerXFrameOptions         = "X-Frame-Options"

	sandboxPolicy = "sandbox allow-scripts allow-forms allow-popups allow-modals allow-downloads"
	htmlCache     = "no-cache"
	assetCache    = "public, max-age=3600"
	errorCache    = "no-store"
	defaultType   = "application/octet-stream"
)

// FileSystem is the read-only file system view of one user.
type FileSystem interface {
	// Open opens the file at path.
	Open(ctx context.Context, path string) (remotefiles.File, error)
}

// Files returns the file system view for one user.
type Files interface {
	// For returns the file system view for uid.
	For(uid int64) FileSystem
}

// Users looks up cached users.
type Users interface {
	// UID returns the uid of a username and reports whether the user is cached.
	UID(username string) (int64, bool)
}

func (s *StaticSite) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(headerContentSecurityPolicy, sandboxPolicy)
	w.Header().Set(headerXContentTypeOptions, "nosniff")
	w.Header().Set(headerReferrerPolicy, "no-referrer")
	w.Header().Set(headerXFrameOptions, "DENY")

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.Header().Set("Cache-Control", errorCache)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)

		return
	}

	username := r.PathValue("username")

	username, ok := strings.CutPrefix(username, userPrefix)
	if !ok {
		username, ok = strings.CutPrefix(username, userPrefixAlias)
	}

	if !ok {
		// The user patterns also match single-segment paths.
		s.redirectDocs(w, r)

		return
	}

	if username == "" {
		s.notFound(w, r)

		return
	}

	uid, ok := s.users.UID(username)
	if !ok {
		s.notFound(w, r)

		return
	}

	target, err := sitePath(r.PathValue("path"))
	if err != nil {
		s.notFound(w, r)

		return
	}

	if err := s.serveTarget(w, r, s.files.For(uid), target); err != nil {
		if errors.Is(err, remotefiles.ErrNotFound) {
			s.notFound(w, r)

			return
		}

		if grpcerror.IsCanceled(err) {
			return
		}

		s.logger.ErrorContext(
			r.Context(),
			"error while serving static site",
			"username", username,
			"path", target,
			"err", err,
		)

		code := httpStatus(err)

		w.Header().Set("Cache-Control", errorCache)
		http.Error(w, http.StatusText(code), code)
	}
}

func (s *StaticSite) serveTarget(
	w http.ResponseWriter,
	r *http.Request,
	files FileSystem,
	target string,
) error {
	file, err := files.Open(r.Context(), target)
	if errors.Is(err, remotefiles.ErrIsDirectory) {
		if !strings.HasSuffix(r.URL.Path, "/") {
			// The path is relative and always stays on the same host.
			http.Redirect(w, r, r.URL.EscapedPath()+"/", http.StatusFound) //nolint:gosec

			return nil
		}

		target = path.Join(target, IndexFile)

		file, err = files.Open(r.Context(), target)
		if errors.Is(err, remotefiles.ErrIsDirectory) {
			s.notFound(w, r)

			return nil
		}
	}

	if err != nil {
		return fmt.Errorf("could not open %q: %w", target, err)
	}

	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			s.logger.ErrorContext(r.Context(), "could not close static site file", "path", target, "err", closeErr)
		}
	}()

	if target == SiteRoot {
		s.notFound(w, r)

		return nil
	}

	return s.serveFile(w, r, file, target)
}

func (s *StaticSite) serveFile(
	w http.ResponseWriter,
	r *http.Request,
	file remotefiles.File,
	target string,
) error {
	inode, err := file.Stat()
	if err != nil {
		return fmt.Errorf("could not stat open file %q: %w", target, err)
	}

	extension := strings.ToLower(path.Ext(inode.Name))
	html := extension == ".html" || extension == ".htm"

	cache := assetCache
	if html {
		cache = htmlCache
	}

	w.Header().Set("Content-Type", contentType(inode.Name))
	w.Header().Set("Cache-Control", cache)

	if html {
		w.Header().Set(headerCrossOriginResource, "same-origin")
	} else {
		// A sandboxed page has an opaque origin, so it cannot load this file
		// with the same-origin policy. Other sites can also embed the file.
		w.Header().Set(headerCrossOriginResource, "cross-origin")
	}

	if inode.Hash != "" {
		etag := strings.Trim(string(inode.Hash), `"`)
		w.Header().Set("ETag", `"`+etag+`"`)
	}

	http.ServeContent(w, r, inode.Name, inode.ModTime, file)

	return nil
}

func (s *StaticSite) notFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", errorCache)
	http.NotFound(w, r)
}

func (s *StaticSite) redirectDocs(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, s.docsURL, http.StatusFound)
}

func sitePath(rest string) (string, error) {
	clean, err := fs.CleanPath(string(fs.PathSeparator) + strings.TrimPrefix(rest, string(fs.PathSeparator)))
	if err != nil {
		return "", fmt.Errorf("could not clean site path: %w", err)
	}

	return path.Join(SiteRoot, clean), nil
}

func httpStatus(err error) int {
	switch status.Code(err) { //nolint:exhaustive // All other codes map to bad gateway.
	case codes.OK:
		return http.StatusOK
	case codes.NotFound:
		return http.StatusNotFound
	case codes.Unavailable, codes.DeadlineExceeded:
		return http.StatusServiceUnavailable
	default:
		return http.StatusBadGateway
	}
}

func contentType(name string) string {
	if value := mime.TypeByExtension(path.Ext(name)); value != "" {
		return value
	}

	return defaultType
}
