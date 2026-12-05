package sshsrv

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	metricsNamespace = "sshsrv"

	metricsSubsystemConnections = "connections"
	metricsSubsystemAuth        = "auth"

	metricsStatusSuccess = "success"
	metricsStatusError   = "error"
)

type metrics struct {
	active      prometheus.Gauge
	connections *prometheus.CounterVec
	auth        *prometheus.HistogramVec
}

func (m *metrics) initMetrics() {
	m.active = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystemConnections,
			Name:      "active",
			Help:      "Current number of active SSH connections",
		},
	)

	m.connections = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystemConnections,
			Name:      "total",
			Help:      "Total number of SSH connection attempts",
		},
		[]string{"status"},
	)

	m.auth = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystemAuth,
			Name:      "duration_seconds",
			Help:      "SSH authentication latency in seconds",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"status"},
	)
}

func (m *metrics) incActive() {
	m.active.Inc()
}

func (m *metrics) decActive() {
	m.active.Dec()
}

func (m *metrics) incConnections(err error) {
	status := metricsStatusSuccess
	if err != nil {
		status = metricsStatusError
	}

	m.connections.WithLabelValues(status).Inc()
}

func (m *metrics) observeAuth(start time.Time, err error) {
	status := metricsStatusSuccess
	if err != nil {
		status = metricsStatusError
	}

	m.auth.WithLabelValues(status).Observe(time.Since(start).Seconds())
}

// Metrics implements observability.Metrics.
func (s *SSHSrv) Metrics() []prometheus.Collector {
	return []prometheus.Collector{
		s.metrics.active,
		s.metrics.connections,
		s.metrics.auth,
	}
}
