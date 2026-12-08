package calendar

import (
	"github.com/prometheus/client_golang/prometheus"
)

// Metrics implements observability.Metrics.
func (c *Calendar) Metrics() []prometheus.Collector {
	collectors := []prometheus.Collector{}

	collectors = append(collectors, c.httpAuth.Metrics()...)
	collectors = append(collectors, c.ldapFactory.Metrics()...)
	collectors = append(collectors, c.store.Metrics()...)

	return collectors
}
