package store

import (
	"maps"

	"github.com/teapotovh/teapot/lib/observability"
)

// ReadinessChecks implements observability.ReadinessChecks.
func (s *Store) ReadinessChecks() map[string]observability.Check {
	checks := map[string]observability.Check{}

	if readiness, ok := s.db.(observability.ReadinessChecks); ok { // The memory DB does not support checks.
		maps.Copy(checks, readiness.ReadinessChecks())
	}

	if readiness, ok := s.blob.(observability.ReadinessChecks); ok { // The memory blob does not support checks.
		maps.Copy(checks, readiness.ReadinessChecks())
	}

	return checks
}

// LivenessChecks implements observability.LivenessChecks.
func (s *Store) LivenessChecks() map[string]observability.Check {
	return map[string]observability.Check{}
}
