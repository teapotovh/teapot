package indexer

import (
	"github.com/prometheus/client_golang/prometheus"
)

const (
	metricsNamespace = "files"
	metricsSubsystem = "indexer"

	metricsStatusSuccess = "success"
	metricsStatusSkipped = "skipped"
	metricsStatusError   = "error"
)

type metrics struct {
	indexed *prometheus.CounterVec
}

func (m *metrics) initMetrics() {
	m.indexed = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "indexed_documents_total",
			Help:      "Total number of indexed documents",
		},
		[]string{"status"},
	)
}

func (m *metrics) observe(err error, outcome string) {
	switch {
	case err != nil:
		m.incErrors()
	case outcome == OutcomeSkipped:
		m.incSkipped()
	default:
		m.incIndexed()
	}
}

func (m *metrics) incIndexed() {
	m.indexed.WithLabelValues(metricsStatusSuccess).Inc()
}

func (m *metrics) incSkipped() {
	m.indexed.WithLabelValues(metricsStatusSkipped).Inc()
}

func (m *metrics) incErrors() {
	m.indexed.WithLabelValues(metricsStatusError).Inc()
}

// Metrics implements observability.Metrics.
func (i *Indexer) Metrics() []prometheus.Collector {
	return []prometheus.Collector{i.metrics.indexed}
}
