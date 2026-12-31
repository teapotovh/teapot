package alert

import (
	"context"
	"time"

	"github.com/cenkalti/backoff/v5"
)

const (
	retryInitialInterval = 100 * time.Millisecond
	retryMaxInterval     = 30 * time.Second
	retryMultiplier      = 2
)

func retry[T any](ctx context.Context, maxRetries uint64, operation func() (T, error)) (T, error) {
	if maxRetries == 0 {
		maxRetries = 1
	}

	expoBackoff := backoff.NewExponentialBackOff()
	expoBackoff.InitialInterval = retryInitialInterval
	expoBackoff.Multiplier = retryMultiplier
	expoBackoff.MaxInterval = retryMaxInterval

	return backoff.Retry(
		ctx,
		operation,
		backoff.WithBackOff(expoBackoff),
		backoff.WithMaxTries(uint(maxRetries)),
	)
}
