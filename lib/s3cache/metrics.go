package s3cache

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	metricsNamespace = "s3cache"

	metricsStatusSuccess = "success"
	metricsStatusError   = "error"

	metricsResultHit  = "hit"
	metricsResultMiss = "miss"
	metricsResultNone = "none"

	metricsOperationGet    = "get"
	metricsOperationPut    = "put"
	metricsOperationRemove = "remove"

	metricsBucketMin   = 0.0001
	metricsBucketMax   = 60
	metricsBucketCount = 10
)

type metrics struct {
	operationDuration *prometheus.HistogramVec
}

func (m *metrics) initMetrics() {
	m.operationDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Name:      "operation_duration_seconds",
			Help:      "Duration of S3 cache operations in seconds",
			Buckets:   prometheus.ExponentialBucketsRange(metricsBucketMin, metricsBucketMax, metricsBucketCount),
		},
		[]string{"operation", "result", "status"},
	)
}

func (m *metrics) observeOperation(operation, result string, start time.Time, err error) {
	status := metricsStatusSuccess
	if err != nil {
		status = metricsStatusError
	}

	m.operationDuration.WithLabelValues(operation, result, status).Observe(time.Since(start).Seconds())
}

// Metrics implements observability.Metrics.
func (c *S3Cache) Metrics() []prometheus.Collector {
	return []prometheus.Collector{
		c.metrics.operationDuration,
	}
}
