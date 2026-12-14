package staticsite

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/remotefiles"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/s3"
	"github.com/teapotovh/teapot/lib/s3cache"
	"github.com/teapotovh/teapot/lib/wellknown"
)

// S3Config configures the S3 blob store.
type S3Config struct {
	// URL is the S3 endpoint with optional credentials.
	URL string
	// Region is the S3 region.
	Region string
	// Cache is the S3 cache configuration.
	Cache s3cache.S3CacheConfig
}

// WellKnownConfig configures well-known discovery.
type WellKnownConfig struct {
	// CalendarURL is the CalDAV service URL.
	CalendarURL string
	// WebDavURL is the WebDAV service URL.
	WebDavURL string
	// DocsURL is the documentation site URL.
	DocsURL string
	// MatrixURL is the Matrix homeserver URL.
	MatrixURL string
	// MatrixServer is the Matrix server endpoint.
	MatrixServer string
}

type matrixServerTarget struct {
	Server string `json:"m.server"` //nolint:tagliatelle // Matrix protocol field.
}

type matrixHomeserver struct {
	BaseURL string `json:"base_url"` //nolint:tagliatelle // Matrix protocol field.
}

type matrixProxy struct {
	URL string `json:"url"`
}

type matrixClientTarget struct {
	Homeserver matrixHomeserver `json:"m.homeserver"`             //nolint:tagliatelle // Matrix protocol field.
	Proxy      matrixProxy      `json:"org.matrix.msc3575.proxy"` //nolint:tagliatelle // Matrix protocol field.
}

// Config configures the static site service.
type Config struct {
	HTTPLog     httplog.HTTPLogConfig
	LDAP        ldap.LDAPConfig
	Users       UserCacheConfig
	RemoteFiles remotefiles.Config
	S3          S3Config
	WellKnown   WellKnownConfig
}

// StaticSite serves static sites from the files store.
type StaticSite struct {
	logger *slog.Logger

	httpLog     *httplog.HTTPLog
	ldapFactory *ldap.Factory
	users       Users
	userCache   *UserCache
	files       Files
	remoteFiles *remotefiles.RemoteFiles
	wellKnown   wellknown.WellKnown
	docsURL     string
}

type remoteFilesAdapter struct {
	files *remotefiles.RemoteFiles
}

// For implements Files.
func (r remoteFilesAdapter) For(uid int64) FileSystem {
	return r.files.For(uid)
}

// NewStaticSite creates a static site service.
func NewStaticSite(config Config, logger *slog.Logger) (*StaticSite, error) {
	wellKnown, err := newWellKnown(config.WellKnown)
	if err != nil {
		return nil, fmt.Errorf("error while constructing well-known handlers: %w", err)
	}

	httpLog, err := httplog.NewHTTPLog(config.HTTPLog, logger.With("component", "httplog"))
	if err != nil {
		return nil, fmt.Errorf("error while constructing httplog: %w", err)
	}

	ldapFactory, err := ldap.NewFactory(config.LDAP, logger.With("component", "ldap"))
	if err != nil {
		return nil, fmt.Errorf("error while building LDAP factory: %w", err)
	}

	users, err := NewUserCache(config.Users, ldapFactory, logger.With("component", "users"))
	if err != nil {
		return nil, fmt.Errorf("error while constructing user cache: %w", err)
	}

	client, err := s3.NewClient(config.S3.URL, config.S3.Region, nil)
	if err != nil {
		return nil, fmt.Errorf("error while creating the S3 client: %w", err)
	}

	blobs, err := s3cache.NewS3Cache(config.S3.Cache, client, logger.With("component", "s3cache"))
	if err != nil {
		return nil, fmt.Errorf("error while building s3 cache: %w", err)
	}

	remoteFiles, err := remotefiles.NewRemoteFiles(
		config.RemoteFiles,
		blobs,
		logger.With("component", "remotefiles"),
	)
	if err != nil {
		return nil, fmt.Errorf("error while constructing remote files: %w", err)
	}

	return &StaticSite{
		logger: logger,

		httpLog:     httpLog,
		ldapFactory: ldapFactory,
		users:       users,
		userCache:   users,
		files:       remoteFilesAdapter{files: remoteFiles},
		remoteFiles: remoteFiles,
		wellKnown:   wellKnown,
		docsURL:     config.WellKnown.DocsURL,
	}, nil
}

func newWellKnown(config WellKnownConfig) (wellknown.WellKnown, error) {
	server, err := json.Marshal(matrixServerTarget{Server: config.MatrixServer})
	if err != nil {
		return nil, fmt.Errorf("could not encode matrix server target: %w", err)
	}

	client, err := json.Marshal(matrixClientTarget{
		Homeserver: matrixHomeserver{BaseURL: config.MatrixURL},
		Proxy:      matrixProxy{URL: config.MatrixURL},
	})
	if err != nil {
		return nil, fmt.Errorf("could not encode matrix client target: %w", err)
	}

	return wellknown.WellKnown{
		wellknown.Caldav:       wellknown.ResolverEndpoint(config.CalendarURL),
		wellknown.Webdav:       wellknown.ResolverEndpoint(config.WebDavURL),
		wellknown.MatrixServer: wellknown.ResolverJSON(json.RawMessage(server)),
		wellknown.MatrixClient: wellknown.ResolverJSON(json.RawMessage(client)),
	}, nil
}

// Handler implements httpsrv.HTTPService.
func (s *StaticSite) Handler(_ string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(wellknown.Prefix, s.wellKnown)
	mux.HandleFunc("/{username}", s.handle)
	mux.HandleFunc("/{username}/{path...}", s.handle)
	mux.HandleFunc("/{path...}", s.redirectDocs)

	handler := http.Handler(mux)
	handler = s.httpLog.LogMiddleware(handler)
	handler = s.httpLog.ExtractMiddleware(handler)

	return handler
}

// Run implements run.Runnable.
func (s *StaticSite) Run(step run.Step) error {
	step.Add("files", s.remoteFiles)
	step.Add("users", s.userCache)
	step.Wait()
	step.Notify()

	<-step.Context().Done()

	return nil
}
