package grpcsrv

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

// TestGRPCSrvShutdownReturns ensures that Run returns after the context is
// canceled without panicking on a nil channel.
func TestGRPCSrvShutdownReturns(t *testing.T) {
	t.Parallel()

	srv, err := NewGRPCSrv(GRPCSrvConfig{
		Address:       "127.0.0.1:0",
		ShutdownDelay: 2 * time.Second,
	}, testLogger())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	step := stubStep{ctx: ctx, notified: make(chan struct{}, 1)}
	done := make(chan error, 1)

	go func() { done <- srv.Run(step) }()

	select {
	case <-step.notified:
	case <-time.After(5 * time.Second):
		t.Fatal("gRPC server did not start in time")
	}

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("GRPCSrv.Run did not return within 5s of cancellation: shutdown hangs")
	}
}
