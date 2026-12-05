package sshsrv

import (
	"context"
	"errors"

	"github.com/teapotovh/teapot/lib/observability"
)

var (
	// ErrNotStartedYet reports that the server has not started.
	ErrNotStartedYet = errors.New("not started yet")
	// ErrNotRunning reports that the server is not running.
	ErrNotRunning = errors.New("server is not running")
)

func (s *SSHSrv) hasServerStarted(ctx context.Context) error {
	if !s.running.Load() {
		return ErrNotStartedYet
	}

	return nil
}

// ReadinessChecks implements observability.ReadinessChecks.
func (s *SSHSrv) ReadinessChecks() map[string]observability.Check {
	return map[string]observability.Check{
		"sshsrv/started": observability.CheckFunc(s.hasServerStarted),
	}
}

func (s *SSHSrv) isServerRunning(ctx context.Context) error {
	if !s.running.Load() {
		return ErrNotRunning
	}

	return nil
}

// LivenessChecks implements observability.LivenessChecks.
func (s *SSHSrv) LivenessChecks() map[string]observability.Check {
	return map[string]observability.Check{
		"sshsrv/running": observability.CheckFunc(s.isServerRunning),
	}
}
