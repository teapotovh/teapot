package httpsrv

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path"
	"sync/atomic"
	"time"

	"github.com/kataras/requestid"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace"

	"github.com/teapotovh/teapot/lib/httptrace"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/wideevent"
)

type HTTPSrvConfig struct {
	Address       string
	ShutdownDelay time.Duration
}

type HTTPSrv struct {
	logger *slog.Logger

	inner         *http.Server
	running       atomic.Bool
	mux           *http.ServeMux
	httpTrace     *httptrace.HTTPTrace
	httpWideEvent *wideevent.HTTPWideEvent
	metrics       metrics

	shutdownDelay time.Duration
}

func NewHTTPSrv(config HTTPSrvConfig, logger *slog.Logger) (*HTTPSrv, error) {
	mux := http.NewServeMux()
	handler := requestid.Handler(mux)

	inner := http.Server{
		Handler:           handler,
		ReadHeaderTimeout: time.Minute,
		Addr:              config.Address,
	}

	httpTrace := httptrace.NewHTTPTrace()
	httpWideEvent := wideevent.NewHTTPWideEvent(logger.With("component", "wideevent"))

	srv := HTTPSrv{
		logger: logger,

		shutdownDelay: config.ShutdownDelay,
		inner:         &inner,
		mux:           mux,
		httpTrace:     httpTrace,
		httpWideEvent: httpWideEvent,
	}

	srv.initMetrics()

	return &srv, nil
}

type HTTPService interface {
	// Handler returns an http.Handler for that service being rooted at `prefix`.
	Handler(prefix string) http.Handler
}

func (h *HTTPSrv) Register(name string, service HTTPService, prefix string) {
	handler := service.Handler(prefix)
	handler = h.metricsMiddleware(handler)
	handler = h.httpTrace.TracerMiddleware(handler)
	handler = h.httpWideEvent.Middleware(handler)

	h.logger.Info("registering HTTP service", "name", name, "prefix", prefix)

	if prefix != "/" {
		handler = http.StripPrefix(prefix, handler)
	}

	h.mux.Handle(path.Join(prefix, "{path...}"), handler)
}

// Run implements run.Runnable.
func (h *HTTPSrv) Run(step run.Step) error {
	ctx := step.Context()

	ch := make(chan error, 1)
	defer close(ch)

	h.inner.BaseContext = func(l net.Listener) context.Context { return ctx }

	go func() {
		h.logger.Info("opening HTTP server", "address", h.inner.Addr)
		h.running.Store(true)
		step.Notify()

		if err := h.inner.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			ch <- err
		} else {
			ch <- nil
		}

		h.running.Store(false)
	}()

	for {
		select {
		case <-ctx.Done():
			ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(h.shutdownDelay))
			defer cancel()

			h.running.Store(false)

			if err := h.inner.Shutdown(ctx); err != nil {
				return fmt.Errorf("error while shutting down the HTTP server: %w", err)
			}

			return <-ch
		case err := <-ch:
			if err != nil {
				return fmt.Errorf("error while running the HTTP server: %w", err)
			}

			return nil
		}
	}
}

// WithTracing implements observability.Tracing.
func (h *HTTPSrv) WithTracing(tp trace.TracerProvider, tracer trace.Tracer) {
	h.httpTrace.WithTracing(tp, tracer)
}

func (h *HTTPSrv) initMetrics() {
	// Request metrics
	h.metrics.total = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Name:      "requests_total",
			Help:      "Total number of HTTP requests",
		},
		[]string{"method", "status"},
	)

	h.metrics.duration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Name:      "request_duration_seconds",
			Help:      "HTTP request latency in seconds",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"method"},
	)

	h.metrics.requestSize = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Name:      "request_size_bytes",
			Help:      "HTTP request size in bytes",
			Buckets:   httpSizeBucket,
		},
		[]string{"method"},
	)

	h.metrics.responseSize = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Name:      "response_size_bytes",
			Help:      "HTTP response size in bytes",
			Buckets:   httpSizeBucket,
		},
		[]string{"method"},
	)

	h.metrics.active = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Namespace: metricsNamespace,
			Name:      "requests_active",
			Help:      "Current number of HTTP requests being served",
		},
	)
}
