package indexer

import (
	"errors"
	"sync"
)

type tally struct {
	mu           sync.Mutex
	errs         []error
	successCount int
}

func (t *tally) join() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	return errors.Join(t.errs...)
}

func (t *tally) successes() int {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.successCount
}

func (t *tally) add(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if err == nil {
		t.successCount++

		return
	}

	t.errs = append(t.errs, err)
}
