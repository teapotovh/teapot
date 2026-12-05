package store

import (
	"crypto/sha256"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	metricsNamespace = "mail"
	metricsSubsystem = "store"

	metricsStatusSuccess = "success"
	metricsStatusError   = "error"
)

type metrics struct {
	backend     *prometheus.CounterVec
	appendCount *prometheus.CounterVec
	appendTime  *prometheus.HistogramVec
}

func (m *metrics) initMetrics(backend string) {
	m.backend = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "backend_total",
			Help:      "Number of mail store backends",
		},
		[]string{"backend"},
	)
	m.appendCount = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "append_total",
			Help:      "Number of message append operations",
		},
		[]string{"status"},
	)
	m.appendTime = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "append_duration_seconds",
			Help:      "Duration of message append operations",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"status"},
	)

	m.backend.WithLabelValues(backend).Add(1)
}

func (m *metrics) observeAppend(status string, duration time.Duration) {
	m.appendCount.WithLabelValues(status).Inc()
	m.appendTime.WithLabelValues(status).Observe(duration.Seconds())
}

func (m *metrics) collectors() []prometheus.Collector {
	return []prometheus.Collector{m.backend, m.appendCount, m.appendTime}
}

func digestBytes(data []byte) []byte {
	sum := sha256.Sum256(data)

	return append([]byte(nil), sum[:]...)
}
