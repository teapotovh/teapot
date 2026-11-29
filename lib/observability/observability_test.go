package observability

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/run"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(discardWriter{}, nil))
}

type discardWriter struct{}

func (discardWriter) Write(p []byte) (int, error) { return len(p), nil }

type stubStep struct {
	ctx      context.Context
	notified chan struct{}
}

func (s stubStep) Context() context.Context { return s.ctx }

func (s stubStep) Notify() {
	select {
	case s.notified <- struct{}{}:
	default:
	}
}

func (stubStep) Add(string, run.Runnable) {}

func (stubStep) Wait() {}

// TestObservabilityShutdownReturns ensures that Run returns after the context
// is canceled instead of blocking on the server result.
func TestObservabilityShutdownReturns(t *testing.T) {
	t.Parallel()

	obs, err := NewObservability(ObservabilityConfig{
		Address: "127.0.0.1:0",
	}, testLogger())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	step := stubStep{ctx: ctx, notified: make(chan struct{}, 1)}
	done := make(chan error, 1)

	go func() { done <- obs.Run(step) }()

	select {
	case <-step.notified:
	case <-time.After(5 * time.Second):
		t.Fatal("observability did not start in time")
	}

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Observability.Run did not return within 5s of cancellation: shutdown hangs")
	}
}
