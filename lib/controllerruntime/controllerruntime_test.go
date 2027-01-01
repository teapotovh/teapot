package controllerruntime

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/teapotovh/teapot/lib/run"
)

var errStartFailed = errors.New("start failed")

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

type fakeManager struct {
	ctrl.Manager

	elected chan struct{}
	start   func(ctx context.Context) error
}

func (f *fakeManager) Start(ctx context.Context) error {
	return f.start(ctx)
}

func (f *fakeManager) Elected() <-chan struct{} {
	return f.elected
}

func TestManagerRunNotifiesAfterElected(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	fake := &fakeManager{
		elected: make(chan struct{}),
		start: func(ctx context.Context) error {
			close(started)
			<-ctx.Done()

			return nil
		},
	}

	mgr := &Manager{
		logger: testLogger(),
		inner:  fake,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	step := stubStep{ctx: ctx, notified: make(chan struct{}, 1)}
	done := make(chan error, 1)

	go func() { done <- mgr.Run(step) }()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("manager did not start in time")
	}

	select {
	case <-step.notified:
		t.Fatal("manager notified before it was elected")
	default:
	}

	close(fake.elected)

	select {
	case <-step.notified:
	case <-time.After(5 * time.Second):
		t.Fatal("manager did not notify after it was elected")
	}

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("manager did not stop in time")
	}
}

func TestManagerRunReturnsStartError(t *testing.T) {
	t.Parallel()

	startErr := errStartFailed
	fake := &fakeManager{
		elected: make(chan struct{}),
		start: func(ctx context.Context) error {
			return startErr
		},
	}

	mgr := &Manager{
		logger: testLogger(),
		inner:  fake,
	}

	step := stubStep{ctx: context.Background(), notified: make(chan struct{}, 1)}

	err := mgr.Run(step)
	require.ErrorIs(t, err, startErr)
}

func TestManagerChecks(t *testing.T) {
	t.Parallel()

	fake := &fakeManager{
		elected: make(chan struct{}),
	}
	mgr := &Manager{
		logger: testLogger(),
		inner:  fake,
	}

	ctx := context.Background()
	readiness := mgr.ReadinessChecks()
	liveness := mgr.LivenessChecks()

	require.ErrorIs(t, readiness["controllerruntime/started"].Check(ctx), ErrNotStartedYet)
	require.ErrorIs(t, liveness["controllerruntime/running"].Check(ctx), ErrNotRunning)

	mgr.running.Store(true)
	require.ErrorIs(t, readiness["controllerruntime/started"].Check(ctx), ErrNotStartedYet)
	require.NoError(t, liveness["controllerruntime/running"].Check(ctx))

	close(fake.elected)
	require.NoError(t, readiness["controllerruntime/started"].Check(ctx))
}
