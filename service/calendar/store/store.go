package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/s3"
	"github.com/teapotovh/teapot/lib/s3cache"
)

var (
	ErrInvalidBackend = errors.New("invalid backend")

	ErrNotFound               = errors.New("not found")
	ErrCalendarNotFound       = fmt.Errorf("calendar: %w", ErrNotFound)
	ErrCalendarObjectNotFound = fmt.Errorf("calendar object: %w", ErrNotFound)
	ErrNoHash                 = errors.New("upload completed without a hash")
)

// Store provides an interface implemented by all types of stores for LDAP entries.
type Store interface {
	run.Runnable
	observability.Metrics
	observability.ReadinessChecks

	// Ping allows pinging the store to verify that it is ready to accept requests.
	Ping(ctx context.Context) error

	// ListCalendars returns a list of all calendar resources below the given path.
	ListCalendars(ctx context.Context, basePath Path) ([]Calendar, error)

	// GetCalendar fetches a single calendar from the store.
	GetCalendar(ctx context.Context, path Path) (*Calendar, error)

	// PutCalendar inserts a calendar into the store, or replaces it when a
	// calendar already exists at the same path. It reports whether the calendar
	// was created.
	PutCalendar(ctx context.Context, calendar Calendar) (created bool, err error)

	// PutCalendarObject inserts a calendar object into the store, or replaces it
	// when an object already exists at the same path. It reports whether the
	// object was created.
	PutCalendarObject(ctx context.Context, object Object) (created bool, err error)

	// ListCalendarObjects lists all calendar object under the given path from the store.
	ListCalendarObjects(ctx context.Context, path Path) ([]Object, error)

	// GetCalendarObject fetches a single calendar object from the store.
	GetCalendarObject(ctx context.Context, path Path) (*Object, error)

	// DeleteCalendarObject removes a calendar object from the store.
	DeleteCalendarObject(ctx context.Context, path Path) error
}

type StoreConfig struct {
	Timeout time.Duration
	Type    string

	URL string
	S3  StoreS3Config
}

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

		client, err := s3.NewClient(config.S3.URL, config.S3.Region, nil)
		if err != nil {
			pool.Close()

			return nil, fmt.Errorf("error while creating the S3 client: %w", err)
		}

		blob, err := s3cache.NewS3Cache(config.S3.Cache, client, logger.With("component", "s3cache"))
		if err != nil {
			pool.Close()

			return nil, fmt.Errorf("error while building S3 cache: %w", err)
		}

		store, err := NewOnline(pool, blob, logger)
		if err != nil {
			pool.Close()

			return nil, err
		}

		return store, nil
	default:
		return nil, fmt.Errorf("error instantiating store of type %q: %w", config.Type, ErrInvalidBackend)
	}
}
