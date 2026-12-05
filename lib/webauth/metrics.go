package webauth

import (
	"github.com/prometheus/client_golang/prometheus"
)

const (
	metricsNamespace = "webauth"

	metricsStatusSuccess = "success"
	metricsStatusInvalid = "invalid"
	metricsStatusError   = "error"
	metricsStatusMissing = "missing"
)

type metrics struct {
	logins  *prometheus.CounterVec
	logouts prometheus.Counter
}

func (m *metrics) init() {
	m.logins = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Name:      "logins_total",
			Help:      "Total number of login attempts",
		},
		[]string{"status"},
	)

	m.logouts = prometheus.NewCounter(
		prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Name:      "logouts_total",
			Help:      "Total number of logout requests",
		},
	)
}

func (m *metrics) incLogin(status string) {
	m.logins.WithLabelValues(status).Inc()
}

func (m *metrics) incLogout() {
	m.logouts.Inc()
}

// Metrics implements observability.Metrics.
func (wa *WebAuth) Metrics() []prometheus.Collector {
	collectors := []prometheus.Collector{
		wa.metrics.logins,
		wa.metrics.logouts,
	}

	return append(collectors, wa.auth.Metrics()...)
}
