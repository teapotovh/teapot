package ldapsrv

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const metricsNamespace = "ldapsrv"

type metrics struct {
	active   prometheus.Gauge
	total    prometheus.Counter
	duration *prometheus.HistogramVec
}

func (s *LDAPSrv[T]) initMetrics() {
	s.metrics.active = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Namespace: metricsNamespace,
			Name:      "connections_active",
			Help:      "Current number of active LDAP connections",
		},
	)

	s.metrics.total = prometheus.NewCounter(
		prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Name:      "connections_total",
			Help:      "Total number of LDAP connection attempts",
		},
	)

	// Operation metrics
	s.metrics.duration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Name:      "operation_duration_seconds",
			Help:      "LDAP operation latency",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"operation", "status"},
	)
}

func (m *metrics) incActive() {
	m.active.Inc()
}

func (m *metrics) decActive() {
	m.active.Dec()
}

func (m *metrics) incTotal() {
	m.total.Add(1)
}

func (m *metrics) observeOperation(operation, status string, duration time.Duration) {
	m.duration.WithLabelValues(operation, status).Observe(duration.Seconds())
}

// Metrics implements observability.Metrics.
func (s *LDAPSrv[T]) Metrics() []prometheus.Collector {
	return []prometheus.Collector{
		s.metrics.active,
		s.metrics.total,
		s.metrics.duration,
	}
}
