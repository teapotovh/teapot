package indexer

import (
	"github.com/prometheus/client_golang/prometheus"
)

const (
	metricsNamespace = "files"
	metricsSubsystem = "indexer"
)

type metrics struct {
	indexed prometheus.Counter
	skipped prometheus.Counter
	errors  prometheus.Counter
}

func (m *metrics) initMetrics() {
	m.indexed = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: metricsSubsystem,
		Name:      "indexed_documents_total",
		Help:      "Total number of indexed documents",
	})

	m.skipped = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: metricsSubsystem,
		Name:      "skipped_documents_total",
		Help:      "Total number of skipped documents",
	})

	m.errors = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: metricsSubsystem,
		Name:      "errors_total",
		Help:      "Total number of indexer errors",
	})
}

func (m *metrics) incIndexed() {
	m.indexed.Inc()
}

func (m *metrics) incSkipped() {
	m.skipped.Inc()
}

func (m *metrics) incErrors() {
	m.errors.Inc()
}

// Metrics implements observability.Metrics.
func (i *Indexer) Metrics() []prometheus.Collector {
	return []prometheus.Collector{
		i.metrics.indexed,
		i.metrics.skipped,
		i.metrics.errors,
	}
}
