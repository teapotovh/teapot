package files

import (
	"github.com/prometheus/client_golang/prometheus"
)

// Metrics implements observability.Metrics.
func (f *Files) Metrics() []prometheus.Collector {
	collectors := f.store.Metrics()
	collectors = append(collectors, f.ldapFactory.Metrics()...)

	return collectors
}
