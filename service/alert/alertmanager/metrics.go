package alertmanager

import (
	"github.com/prometheus/client_golang/prometheus"
)

type metrics struct {
	total  *prometheus.CounterVec
	alerts *prometheus.CounterVec
}

const (
	metricsNamespace = "alert"
	metricsSubsystem = "alertmanager"

	metricsStatusSuccess = "success"
	metricsStatusFailed  = "failed"
)

func (am *AlertManager) initMetrics() {
	am.metrics.total = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "webhook_total",
			Help:      "Total number of AlertManager webhook invocations",
		},
		[]string{"status"},
	)

	am.metrics.alerts = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "webhook_alerts",
			Help:      "Number of alerts received from AlertManager grouped by status",
		},
		[]string{"status"},
	)
}

func (m *metrics) incTotal(status string) {
	m.total.WithLabelValues(status).Add(1)
}

func (m *metrics) incAlerts(status string) {
	m.alerts.WithLabelValues(status).Add(1)
}

// Metrics implements observability.Metrics.
func (am *AlertManager) Metrics() []prometheus.Collector {
	return []prometheus.Collector{
		am.metrics.total,
		am.metrics.alerts,
	}
}
