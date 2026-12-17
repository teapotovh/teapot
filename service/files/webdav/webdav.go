package webdav

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/cors"

	"github.com/teapotovh/teapot/lib/httpauth"
	"github.com/teapotovh/teapot/lib/httplog"
	libwebdav "github.com/teapotovh/teapot/lib/webdav"
	"github.com/teapotovh/teapot/service/files"
)

type WebDav struct {
	logger *slog.Logger

	files    *files.Files
	httpLog  *httplog.HTTPLog
	httpAuth *httpauth.BasicAuth

	cors *cors.Cors
}

type WebDavConfig struct {
	HTTPLog httplog.HTTPLogConfig
}

func NewWebDav(files *files.Files, config WebDavConfig, logger *slog.Logger) (*WebDav, error) {
	httpLog, err := httplog.NewHTTPLog(config.HTTPLog, logger.With("component", "httplog"))
	if err != nil {
		return nil, fmt.Errorf("error while constructing httplog: %w", err)
	}

	cors := cors.New(cors.Options{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{
			http.MethodHead,
			http.MethodGet,
			http.MethodPost,
			http.MethodPut,
			http.MethodPatch,
			http.MethodDelete,
		},
		AllowedHeaders:   []string{"*"},
		AllowCredentials: true,
	})
	wd := WebDav{
		logger: logger,

		files:   files,
		httpLog: httpLog,
		httpAuth: httpauth.NewBasicAuth(
			files.LDAPFactory(),
			httpauth.DefaultBasicAuthErrorHandler,
			logger.With("component", "auth"),
		),

		cors: cors,
	}

	return &wd, nil
}

// Handler implements httpsrv.HTTPService.
func (wd *WebDav) Handler(prefix string) http.Handler {
	handler := http.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := httpauth.MustGetAuth(r)

		session, err := wd.files.Session(r.Context(), auth.Username)
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}

		handler := &libwebdav.Handler{
			FileSystem: newFileSystem(session.FS()),
			Prefix:     prefix,
		}

		handler.ServeHTTP(w, r)
	}))

	handler = wd.httpAuth.Required(handler)
	handler = wd.httpAuth.Middleware(handler)
	handler = wd.httpLog.LogMiddleware(handler)
	handler = wd.httpLog.ExtractMiddleware(handler)
	handler = wd.cors.Handler(handler)

	return handler
}

// Metrics implements observability.Metrics.
func (wd *WebDav) Metrics() []prometheus.Collector {
	// The LDAP factory metrics are owned and exposed by files.Files.
	return wd.httpAuth.Metrics()
}
