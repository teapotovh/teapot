package alert

import (
	"github.com/prometheus/client_golang/prometheus"
)

const (
	metricsNamespace = "alert"
	metricsSubsystem = "github"
)

type metrics struct {
	total    *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

func (a *Alert) initMetrics() {
	a.metrics.total = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "calls_total",
			Help:      "Total number of GitHub API calls",
		},
		[]string{"code"},
	)

	a.metrics.duration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "calls_duration",
			Help:      "GitHub API calls latency",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"code"},
	)
}

// Metrics implements observability.Metrics.
func (a *Alert) Metrics() []prometheus.Collector {
	return []prometheus.Collector{
		a.metrics.total,
		a.metrics.duration,
	}
}
