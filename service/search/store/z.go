package store

import "github.com/teapotovh/teapot/lib/observability"

// ReadinessChecks implements observability.ReadinessChecks.
func (p *PSQL) ReadinessChecks() map[string]observability.Check {
	return map[string]observability.Check{
		"search/store/psql": observability.CheckFunc(p.Ping),
	}
}

// ReadinessChecks implements observability.ReadinessChecks.
//
// This is a no-op.
func (m *Mem) ReadinessChecks() map[string]observability.Check {
	return map[string]observability.Check{}
}
