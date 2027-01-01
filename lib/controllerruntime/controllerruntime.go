package controllerruntime

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/teapotovh/teapot/lib/kubeclient"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
)

const disabledAddress = "0"

// Controller is a controller that can be registered with a manager.
type Controller interface {
	// Register registers the controller with the manager.
	Register(mgr ctrl.Manager) error
}

// Manager wraps a controller-runtime manager with teapot lifecycle and
// observability support.
type Manager struct {
	logger  *slog.Logger
	inner   ctrl.Manager
	metrics prometheus.Collector
	tracer  *observability.MaybeTracer
	running atomic.Bool
}

// NewManager creates a controller runtime manager from the configuration.
func NewManager(config ManagerConfig, logger *slog.Logger) (*Manager, error) {
	cfg, err := kubeclient.GetConfig(config.KubeClient, logger.With("component", "kubeclient"))
	if err != nil {
		return nil, fmt.Errorf("error while getting kubernetes config: %w", err)
	}

	tracer := &observability.MaybeTracer{}

	mgr, err := ctrl.NewManager(cfg, ctrl.Options{
		Logger:                  logr.FromSlogHandler(logger.Handler()),
		LeaderElection:          config.LeaderElection,
		LeaderElectionID:        config.LeaderElectionID,
		LeaderElectionNamespace: config.LeaderElectionNamespace,
		BaseContext: func() context.Context {
			return observability.ContextWithTracer(context.Background(), tracer)
		},
		Metrics: metricsserver.Options{
			BindAddress: disabledAddress,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("error while creating controller manager: %w", err)
	}

	return &Manager{
		logger: logger,
		inner:  mgr,
		metrics: &gathererCollector{
			logger:   logger,
			gatherer: metrics.Registry,
		},
		tracer: tracer,
	}, nil
}

// Register registers a controller with the manager.
func (m *Manager) Register(controller Controller) error {
	if err := controller.Register(m.inner); err != nil {
		return fmt.Errorf("error while registering controller: %w", err)
	}

	return nil
}

// Metrics implements observability.Metrics.
func (m *Manager) Metrics() []prometheus.Collector {
	return []prometheus.Collector{m.metrics}
}

// Run implements run.Runnable.
func (m *Manager) Run(step run.Step) error {
	ctx := step.Context()

	m.running.Store(true)
	defer m.running.Store(false)

	m.logger.Debug("starting controller runtime manager")

	ch := make(chan error, 1)

	go func() {
		ch <- m.inner.Start(ctx)
	}()

	select {
	case <-m.inner.Elected():
		step.Notify()
	case err := <-ch:
		if err != nil {
			return fmt.Errorf("error while running controller manager: %w", err)
		}

		return nil
	case <-ctx.Done():
	}

	if err := <-ch; err != nil {
		return fmt.Errorf("error while running controller manager: %w", err)
	}

	return nil
}

// WithTracing implements observability.Tracing.
func (m *Manager) WithTracing(tp trace.TracerProvider, tracer trace.Tracer) {
	m.tracer.Set(tp, tracer)
}

// Ensure *Manager implements run.Runnable.
var _ run.Runnable = (*Manager)(nil)

// Ensure *Manager implements observability.Metrics.
var _ observability.Metrics = (*Manager)(nil)

// Ensure *Manager implements observability.ReadinessChecks.
var _ observability.ReadinessChecks = (*Manager)(nil)

// Ensure *Manager implements observability.LivenessChecks.
var _ observability.LivenessChecks = (*Manager)(nil)

// Ensure *Manager implements observability.Tracing.
var _ observability.Tracing = (*Manager)(nil)
