package store

import (
	"context"
	"fmt"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/teapotovh/teapot/lib/observability"
)

// Metrics implements observability.Metrics.
func (o *Online) Metrics() []prometheus.Collector {
	return o.metrics.collectors()
}

// ReadinessChecks implements observability.ReadinessChecks.
func (o *Online) ReadinessChecks() map[string]observability.Check {
	return map[string]observability.Check{
		"mail/store/psql": observability.CheckFunc(func(ctx context.Context) error {
			if err := o.pool.Ping(ctx); err != nil {
				return fmt.Errorf("error while pinging psql: %w", err)
			}

			return nil
		}),
	}
}

// Metrics implements observability.Metrics.
func (m *Mem) Metrics() []prometheus.Collector {
	return m.metrics.collectors()
}

// ReadinessChecks implements observability.ReadinessChecks.
func (m *Mem) ReadinessChecks() map[string]observability.Check {
	return map[string]observability.Check{}
}
