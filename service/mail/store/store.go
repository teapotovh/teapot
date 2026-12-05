package store

import (
	"context"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/s3cache"
)

// Notifier publishes mailbox changes.
type Notifier interface {
	// Notify sends a notification inside a transaction.
	Notify(ctx context.Context, tx pgx.Tx, channel string, payload []byte) error
}

// Store provides the write operations required by LMTP delivery.
type Store interface {
	run.Runnable
	observability.Metrics
	observability.ReadinessChecks

	// GetMailbox fetches a single mailbox by owner and name.
	GetMailbox(ctx context.Context, owner, name string) (*Mailbox, error)

	// CreateMailbox creates a mailbox.
	CreateMailbox(ctx context.Context, owner, name string) (*Mailbox, error)

	// Append stores a message and returns its allocated UID.
	Append(
		ctx context.Context,
		mailboxID uuid.UUID,
		data []byte,
		flags []string,
		internalDate time.Time,
	) (*Message, error)
}

// StoreConfig configures a mail store.
type StoreConfig struct {
	Timeout time.Duration
	Type    string

	URL      string
	S3       StoreS3Config
	Notifier Notifier
}

// StoreS3Config configures S3 blob storage.
type StoreS3Config struct {
	URL    string
	Region string
	Cache  s3cache.S3CacheConfig
}

func NewStore(config StoreConfig, logger *slog.Logger) (Store, error) {
	ctx, cancel := context.WithTimeout(context.Background(), config.Timeout)
	defer cancel()

	switch config.Type {
	case "mem":
		return NewMem(), nil
	case "online":
		pool, err := NewPSQLPool(ctx, config.URL, logger)
		if err != nil {
			return nil, err
		}

		client, err := s3cache.NewClient(config.S3.URL, config.S3.Region, nil)
		if err != nil {
			pool.Close()

			return nil, fmt.Errorf("error while creating the S3 client: %w", err)
		}

		blob, err := s3cache.NewS3Cache(config.S3.Cache, client, logger.With("component", "s3cache"))
		if err != nil {
			pool.Close()

			return nil, fmt.Errorf("error while building the S3 cache: %w", err)
		}

		store, err := NewOnline(pool, blob, config.Notifier, logger)
		if err != nil {
			pool.Close()

			return nil, err
		}

		return store, nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrInvalidBackend, config.Type)
	}
}
