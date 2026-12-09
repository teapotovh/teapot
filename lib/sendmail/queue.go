package sendmail

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/cenkalti/backoff/v5"

	"github.com/teapotovh/teapot/lib/run"
)

const (
	queueSize            = 64
	retryMaxTries        = 6
	retryMaxElapsedTime  = 20 * time.Minute
	retryInitialInterval = 30 * time.Second
	retryMaxInterval     = 5 * time.Minute
	shutdownTimeout      = 5 * time.Second
)

// ErrQueueFull means the mail queue cannot accept more messages.
var ErrQueueFull = errors.New("the mail queue is full")

type unit struct{}

type message struct {
	to      string
	subject string
	body    string
}

// Queue sends emails in the background.
type Queue struct {
	mailer   Mailer
	logger   *slog.Logger
	messages chan message
}

// NewQueue creates a Queue that sends emails with the given Mailer.
func NewQueue(mailer Mailer, logger *slog.Logger) *Queue {
	return &Queue{
		mailer:   mailer,
		logger:   logger,
		messages: make(chan message, queueSize),
	}
}

// Ensure *Queue implements Mailer.
var _ Mailer = (*Queue)(nil)

// Send queues a plain text email and returns at once.
func (q *Queue) Send(_ context.Context, to, subject, body string) error {
	select {
	case q.messages <- message{to: to, subject: subject, body: body}:
		return nil
	default:
		return ErrQueueFull
	}
}

// Run implements run.Runnable.
func (q *Queue) Run(step run.Step) error {
	ctx := step.Context()

	step.Notify()

	for {
		select {
		case <-ctx.Done():
			q.drain()
			return nil
		case msg := <-q.messages:
			q.send(ctx, msg)
		}
	}
}

// drain sends the remaining messages before the process stops.
func (q *Queue) drain() {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-q.messages:
			q.send(ctx, msg)
		default:
			return
		}
	}
}

func (q *Queue) send(ctx context.Context, msg message) {
	if err := q.mailer.Send(ctx, msg.to, msg.subject, msg.body); err == nil {
		return
	}

	go q.retry(ctx, msg)
}

func (q *Queue) retry(ctx context.Context, msg message) {
	backOff := backoff.NewExponentialBackOff()
	backOff.InitialInterval = retryInitialInterval
	backOff.Multiplier = 2
	backOff.MaxInterval = retryMaxInterval

	_, err := backoff.Retry(
		ctx,
		func() (unit, error) {
			return unit{}, q.mailer.Send(ctx, msg.to, msg.subject, msg.body)
		},
		backoff.WithBackOff(backOff),
		backoff.WithMaxTries(retryMaxTries),
		backoff.WithMaxElapsedTime(retryMaxElapsedTime),
	)
	if err != nil && ctx.Err() == nil {
		q.logger.ErrorContext(ctx, "error while sending mail", "err", err)
	}
}
