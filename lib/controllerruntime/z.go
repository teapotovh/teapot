package controllerruntime

import (
	"context"
	"errors"

	"github.com/teapotovh/teapot/lib/observability"
)

var (
	// ErrNotStartedYet reports that the manager has not started.
	ErrNotStartedYet = errors.New("not started yet")
	// ErrNotRunning reports that the manager is not running.
	ErrNotRunning = errors.New("manager is not running")
)

func (m *Manager) hasManagerStarted(ctx context.Context) error {
	if !m.running.Load() {
		return ErrNotStartedYet
	}

	select {
	case <-m.inner.Elected():
		return nil
	default:
		return ErrNotStartedYet
	}
}

// ReadinessChecks implements observability.ReadinessChecks.
func (m *Manager) ReadinessChecks() map[string]observability.Check {
	return map[string]observability.Check{
		"controllerruntime/started": observability.CheckFunc(m.hasManagerStarted),
	}
}

func (m *Manager) isManagerRunning(ctx context.Context) error {
	if !m.running.Load() {
		return ErrNotRunning
	}

	return nil
}

// LivenessChecks implements observability.LivenessChecks.
func (m *Manager) LivenessChecks() map[string]observability.Check {
	return map[string]observability.Check{
		"controllerruntime/running": observability.CheckFunc(m.isManagerRunning),
	}
}
