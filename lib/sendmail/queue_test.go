package sendmail

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/run"
)

type stubStep struct {
	ctx      context.Context
	notified chan struct{}
}

// Context implements run.Step.
func (s stubStep) Context() context.Context {
	return s.ctx
}

// Notify implements run.Step.
func (s stubStep) Notify() {
	close(s.notified)
}

// Add implements run.Step.
func (stubStep) Add(string, run.Runnable) {}

// Wait implements run.Step.
func (stubStep) Wait() {}

type testMailer struct{}

func (testMailer) Send(context.Context, string, string, string) error {
	return nil
}

func TestQueueSend(t *testing.T) {
	t.Parallel()

	address, messages := startTestSMTPServer(t)

	mailer, err := NewSendMail(SendMailConfig{
		Address: address,
		From:    "kontakte@example.com",
		Timeout: 5 * time.Second,
	})
	require.NoError(t, err)

	queue := NewQueue(mailer, slog.New(slog.DiscardHandler))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	step := stubStep{ctx: ctx, notified: make(chan struct{})}

	done := make(chan error, 1)
	go func() { done <- queue.Run(step) }()

	<-step.notified

	require.NoError(t, queue.Send(context.Background(), "alice@example.com", "Password recovery", "body"))

	select {
	case message := <-messages:
		require.Contains(t, message.from, "kontakte@example.com")
		require.Contains(t, message.to, "alice@example.com")
		require.Contains(t, message.body, "Subject: Password recovery")
	case <-time.After(5 * time.Second):
		t.Fatal("SMTP server did not receive a message")
	}

	cancel()
	require.NoError(t, <-done)
}

func TestQueueFull(t *testing.T) {
	t.Parallel()

	queue := NewQueue(testMailer{}, slog.New(slog.DiscardHandler))

	for range queueSize {
		require.NoError(t, queue.Send(context.Background(), "alice@example.com", "Subject", "body"))
	}

	require.ErrorIs(t, queue.Send(context.Background(), "alice@example.com", "Subject", "body"), ErrQueueFull)
}
