package search

import "github.com/teapotovh/teapot/lib/observability"

// ReadinessChecks implements observability.ReadinessChecks.
func (s *Search) ReadinessChecks() map[string]observability.Check {
	return s.store.ReadinessChecks()
}

// Ensure *Search implements observability.ReadinessChecks.
var _ observability.ReadinessChecks = (*Search)(nil)
