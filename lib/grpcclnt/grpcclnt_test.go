package grpcclnt

import (
	"context"
	"testing"

	"google.golang.org/grpc"

	"github.com/teapotovh/teapot/lib/run"
)

func TestRun(t *testing.T) {
	t.Parallel()

	client := NewClient("127.0.0.1:1", func(_ grpc.ClientConnInterface) int { return 42 })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := client.Run(&fakeStep{ctx: ctx}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if got := client.API(); got != 42 {
		t.Fatalf("API = %d, want 42", got)
	}
}

type fakeStep struct {
	ctx context.Context
}

// Context implements run.Step.
func (s *fakeStep) Context() context.Context {
	return s.ctx
}

func (s *fakeStep) Notify() {}

func (s *fakeStep) Add(string, run.Runnable) {}

func (s *fakeStep) Wait() {}
