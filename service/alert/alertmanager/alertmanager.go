package alertmanager

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/teapotovh/teapot/lib/httphandler"
	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/alert"
)

const PathWebHook = "/webhook"

type AlertManager struct {
	alert       *alert.Alert
	httpLog     *httplog.HTTPLog
	httpHandler *httphandler.HTTPHandler

	httpWideEvent *wideevent.HTTPWideEvent

	grafanaURL        string
	grafanaDatasource string

	metrics metrics
}

type AlertManagerConfig struct {
	HTTPLog           httplog.HTTPLogConfig
	HTTPHandler       httphandler.HTTPHandlerConfig
	GrafanaURL        string
	GrafanaDatasource string
}

func NewAlertManager(alert *alert.Alert, config AlertManagerConfig, logger *slog.Logger) (*AlertManager, error) {
	httplog, err := httplog.NewHTTPLog(config.HTTPLog, logger.With("component", "httplog"))
	if err != nil {
		return nil, fmt.Errorf("error while initializing component httplog: %w", err)
	}

	httpHandler := httphandler.NewHTTPHandler(
		config.HTTPHandler,
		httphandler.DefaultErrorHandlers,
		logger.With("component", "httphandler"),
	)

	httpWideEvent := wideevent.NewHTTPWideEvent(logger.With("component", "wideevent"))

	am := AlertManager{
		alert:       alert,
		httpLog:     httplog,
		httpHandler: httpHandler,

		httpWideEvent: httpWideEvent,

		grafanaURL:        config.GrafanaURL,
		grafanaDatasource: config.GrafanaDatasource,
	}

	am.initMetrics()

	return &am, nil
}

// Handler implements httpsrv.HTTPService.
func (am *AlertManager) Handler(prefix string) http.Handler {
	mux := http.NewServeMux()

	mux.Handle(PathWebHook, am.httpHandler.Adapt(am.Webhook))

	var handler http.Handler = mux

	handler = am.httpLog.LogMiddleware(handler)
	handler = am.httpLog.ExtractMiddleware(handler)
	handler = am.httpWideEvent.Middleware(handler)

	return handler
}
