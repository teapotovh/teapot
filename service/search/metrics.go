package search

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	metricsNamespace = "search"
	metricsSubsystem = "service"

	metricsStatusSuccess = "success"
	metricsStatusError   = "error"
)

type metrics struct {
	queryDuration *prometheus.HistogramVec
}

func (m *metrics) initMetrics() {
	m.queryDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "query_duration_seconds",
			Help:      "Duration of search queries in seconds",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"status"},
	)
}

func (m *metrics) observeQuery(start time.Time, err error) {
	status := metricsStatusSuccess
	if err != nil {
		status = metricsStatusError
	}

	m.queryDuration.WithLabelValues(status).Observe(time.Since(start).Seconds())
}

// Metrics implements observability.Metrics.
func (s *Search) Metrics() []prometheus.Collector {
	return []prometheus.Collector{s.metrics.queryDuration}
}
