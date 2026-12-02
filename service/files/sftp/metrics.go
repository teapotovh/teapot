package sftp

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	metricsNamespace = "files"
	metricsSubsystem = "sftp"

	metricsStatusSuccess = "success"
	metricsStatusError   = "error"
)

type metrics struct {
	operationDuration *prometheus.HistogramVec
}

func (m *metrics) initMetrics() {
	m.operationDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "operation_duration_seconds",
			Help:      "Duration of SFTP operations in seconds",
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
func (s *SFTP) Metrics() []prometheus.Collector {
	return []prometheus.Collector{
		s.metrics.operationDuration,
	}
}
