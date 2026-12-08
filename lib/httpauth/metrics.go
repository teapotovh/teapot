package httpauth

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

type metrics struct {
	duration *prometheus.HistogramVec
}

const metricsNamespace = "httpauth"

const (
	metricsSubsystemBasic = "basic"
	metricsSubsystemJWT   = "jwt"

	metricsStatusSuccess = "success"
	metricsStatusInvalid = "invalid"
	metricsStatusError   = "error"
)

func (m *metrics) init(subsystem string) {
	m.duration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Subsystem: subsystem,
			Name:      "authentication_duration_seconds",
			Help:      "Authentication attempt latency in seconds",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"status"},
	)
}

func (m *metrics) observe(status string, duration time.Duration) {
	m.duration.WithLabelValues(status).Observe(duration.Seconds())
}

// Metrics implements observability.Metrics.
func (ba *BasicAuth) Metrics() []prometheus.Collector {
	return []prometheus.Collector{ba.metrics.duration}
}

// Metrics implements observability.Metrics.
func (ja *JWTAuth) Metrics() []prometheus.Collector {
	return []prometheus.Collector{ja.metrics.duration}
}
