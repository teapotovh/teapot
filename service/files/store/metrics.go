package store

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	metricsNamespace = "files"
	metricsSubsystem = "store"

	metricsStatusSuccess = "success"
	metricsStatusError   = "error"

	metricsOperationStat   = "stat"
	metricsOperationList   = "list"
	metricsOperationOpen   = "open"
	metricsOperationPut    = "put"
	metricsOperationMkdir  = "mkdir"
	metricsOperationDelete = "delete"
	metricsOperationRename = "rename"
)

// blobMetrics is implemented by blob stores that expose metrics.
type blobMetrics interface {
	Metrics() []prometheus.Collector
}

type metrics struct {
	operationDuration *prometheus.HistogramVec
}

func (m *metrics) initMetrics() {
	m.operationDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "operation_duration_seconds",
			Help:      "Duration of file store operations in seconds",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"operation", "status"},
	)
}

func (m *metrics) observeOperation(operation string, start time.Time, err error) {
	status := metricsStatusSuccess
	if err != nil {
		status = metricsStatusError
	}

	m.operationDuration.WithLabelValues(operation, status).Observe(time.Since(start).Seconds())
}

// Metrics implements observability.Metrics.
func (s *Store) Metrics() []prometheus.Collector {
	collectors := []prometheus.Collector{s.metrics.operationDuration}

	// The blob interface does not expose metrics, so check for them separately.
	if m, ok := s.blob.(blobMetrics); ok {
		collectors = append(collectors, m.Metrics()...)
	}

	return collectors
}
