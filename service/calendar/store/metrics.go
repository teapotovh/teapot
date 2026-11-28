package store

import (
	"errors"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	metricsNamespace = "calendar"
	metricsSubsystem = "store"

	metricsStatusSuccess  = "success"
	metricsStatusError    = "error"
	metricsStatusNotFound = "not_found"

	metricsOperationList     = "list"
	metricsOperationGet      = "get"
	metricsOperationRange    = "range"
	metricsOperationBegin    = "begin"
	metricsOperationStore    = "store"
	metricsOperationDelete   = "delete"
	metricsOperationCommit   = "commit"
	metricsOperationRollback = "rollback"
)

type metrics struct {
	backend           *prometheus.CounterVec
	operationDuration *prometheus.HistogramVec
}

// blobMetrics is implemented by object caches that expose metrics.
type blobMetrics interface {
	Metrics() []prometheus.Collector
}

func (m *metrics) initMetrics(backend string) {
	m.backend = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "backend_total",
			Help:      "Number of calendar store backends",
		},
		[]string{"backend"},
	)

	m.operationDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "operation_duration_seconds",
			Help:      "Duration of calendar store operations in seconds",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"operation", "status"},
	)

	// This tracks which backend the current calendar instance uses.
	m.backend.WithLabelValues(backend).Add(1)
}

func status(err error) string {
	switch {
	case err == nil:
		return metricsStatusSuccess
	case errors.Is(err, ErrNotFound):
		return metricsStatusNotFound
	default:
		return metricsStatusError
	}
}

func (m *metrics) observeOperation(operation string, start time.Time, err error) {
	m.operationDuration.WithLabelValues(operation, status(err)).Observe(time.Since(start).Seconds())
}

// Metrics implements observability.Metrics.
func (o *Online) Metrics() []prometheus.Collector {
	collectors := []prometheus.Collector{o.metrics.operationDuration, o.metrics.backend}

	// The blob interface does not expose metrics, so check for them separately.
	if m, ok := o.objectCache.(blobMetrics); ok {
		collectors = append(collectors, m.Metrics()...)
	}

	return collectors
}

// Metrics implements observability.Metrics.
func (m *Mem) Metrics() []prometheus.Collector {
	return []prometheus.Collector{m.metrics.backend}
}
