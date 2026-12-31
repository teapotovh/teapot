// Package users lists and caches LDAP users.
package users

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/run"
)

// ErrInvalidInterval reports a refresh interval that is not positive.
var ErrInvalidInterval = errors.New("refresh interval must be positive")

// List lists all users.
type List interface {
	// List returns all users.
	List(ctx context.Context) ([]ldap.User, error)
}

// Get gets a single user.
type Get interface {
	// Get returns the user with the given username.
	Get(ctx context.Context, username string) (*ldap.User, error)
}

// Direct lists users directly from LDAP.
type Direct struct {
	factory *ldap.Factory
}

// NewDirect creates a direct user lister.
func NewDirect(factory *ldap.Factory) *Direct {
	return &Direct{factory: factory}
}

// List implements List.
func (d *Direct) List(ctx context.Context) ([]ldap.User, error) {
	client, err := d.factory.NewClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("could not create LDAP client: %w", err)
	}

	defer client.Close()

	return client.Users(ctx)
}

// Get implements Get.
func (d *Direct) Get(ctx context.Context, username string) (*ldap.User, error) {
	client, err := d.factory.NewClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("could not create LDAP client: %w", err)
	}

	defer client.Close()

	return client.User(ctx, username)
}

// Run implements run.Runnable.
func (d *Direct) Run(step run.Step) error {
	return d.factory.Run(step)
}

// CacheConfig configures the user cache.
type CacheConfig struct {
	// Interval is the time between two user list refreshes.
	Interval time.Duration
}

type snapshot struct {
	list   []ldap.User
	byName map[string]int
}

// Cache keeps the user list in memory and refreshes it periodically.
type Cache struct {
	logger *slog.Logger

	factory  *ldap.Factory
	lister   List
	interval time.Duration

	state atomic.Pointer[snapshot]
}

// NewCache creates a cached user lister.
func NewCache(config CacheConfig, factory *ldap.Factory, logger *slog.Logger) (*Cache, error) {
	return newCache(config, factory, NewDirect(factory), logger)
}

func newCache(
	config CacheConfig,
	factory *ldap.Factory,
	lister List,
	logger *slog.Logger,
) (*Cache, error) {
	if config.Interval <= 0 {
		return nil, ErrInvalidInterval
	}

	return &Cache{
		logger: logger,

		factory:  factory,
		lister:   lister,
		interval: config.Interval,
	}, nil
}

// List implements List.
func (c *Cache) List(_ context.Context) ([]ldap.User, error) {
	current := c.state.Load()
	if current == nil {
		return nil, nil
	}

	return slices.Clone(current.list), nil
}

// Get implements Get.
func (c *Cache) Get(_ context.Context, username string) (*ldap.User, error) {
	current := c.state.Load()
	if current == nil {
		return nil, ldap.ErrEntityNotFound
	}

	index, ok := current.byName[strings.ToLower(username)]
	if !ok {
		return nil, ldap.ErrEntityNotFound
	}

	user := current.list[index]

	return &user, nil
}

// UID returns the uid of a username and reports whether the user is cached.
// The username is compared without case, as LDAP compares uid values.
func (c *Cache) UID(username string) (int64, bool) {
	current := c.state.Load()
	if current == nil {
		return 0, false
	}

	index, ok := current.byName[strings.ToLower(username)]
	if !ok {
		return 0, false
	}

	return int64(current.list[index].UID), true
}

// Run implements run.Runnable.
func (c *Cache) Run(step run.Step) error {
	if c.factory != nil {
		step.Add("ldap", c.factory)
		step.Wait()
	}

	ctx := step.Context()

	if err := c.refresh(ctx); err != nil {
		return fmt.Errorf("could not refresh user cache: %w", err)
	}

	step.Notify()

	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := c.refresh(ctx); err != nil {
				c.logger.WarnContext(ctx, "could not refresh user cache", "err", err)
			}
		}
	}
}

func (c *Cache) refresh(ctx context.Context) error {
	list, err := c.lister.List(ctx)
	if err != nil {
		return fmt.Errorf("could not list users: %w", err)
	}

	byName := make(map[string]int, len(list))

	for i, user := range list {
		byName[strings.ToLower(user.Username)] = i
	}

	c.state.Store(&snapshot{
		list:   slices.Clone(list),
		byName: byName,
	})

	return nil
}

// Ensure *Direct implements List.
var _ List = (*Direct)(nil)

// Ensure *Direct implements Get.
var _ Get = (*Direct)(nil)

// Ensure *Direct implements run.Runnable.
var _ run.Runnable = (*Direct)(nil)

// Ensure *Cache implements List.
var _ List = (*Cache)(nil)

// Ensure *Cache implements Get.
var _ Get = (*Cache)(nil)

// Ensure *Cache implements run.Runnable.
var _ run.Runnable = (*Cache)(nil)
