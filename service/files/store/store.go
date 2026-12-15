package store

import (
	"context"
	"embed"
	"fmt"
	"log/slog"

	"git.sr.ht/~bitfehler/brant"
	"git.sr.ht/~bitfehler/brant/database/dialect"

	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/s3"
	"github.com/teapotovh/teapot/lib/s3cache"

	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrations embed.FS

// S3Config is the configuration for the S3 blob store.
type S3Config struct {
	// URL is the S3 endpoint with optional credentials.
	URL string
	// Region is the S3 region.
	Region string
	// Cache is the S3 cache configuration.
	Cache s3cache.S3CacheConfig
}

// Config is the configuration for the store.
type Config struct {
	// URL is the PostgreSQL connection string.
	URL string
	// S3 is the blob store configuration.
	S3 S3Config
	// Quota is the maximum number of bytes each user can store. Zero means no limit.
	Quota int64
}

// DB is the metadata database used by the store.
type DB interface {
	// Resolve returns the inode at path. It returns ErrNotFound if path is missing.
	Resolve(ctx context.Context, uid int64, path string) (Inode, error)
	// List returns up to limit children of parentID ordered by name, with names greater than after.
	List(ctx context.Context, uid int64, parentID uint64, after string, limit int) ([]Inode, error)
	// Put stores a file at path. It updates the inode if path exists and
	// returns the stored inode.
	Put(ctx context.Context, uid int64, path, s3Key string, hash Hash, size int64) (*Inode, error)
	// Mkdir creates path, including any missing parents.
	Mkdir(ctx context.Context, uid int64, path string) error
	// Delete removes path.
	Delete(ctx context.Context, uid int64, path string) error
	// Rename moves oldPath to newPath.
	Rename(ctx context.Context, uid int64, oldPath, newPath string) error
	// Close closes the database connections.
	Close()
}

// Blob stores and reads S3 objects.
type Blob interface {
	s3.Reader
	s3.Writer
}

// Store is the authoritative file store.
type Store struct {
	db   DB
	blob Blob

	metrics metrics
}

// NewStore creates a store from its dependencies.
func NewStore(db DB, blob Blob) (*Store, error) {
	store := &Store{
		db:   db,
		blob: blob,
	}

	store.metrics.initMetrics()

	return store, nil
}

// Migrate applies the store schema migrations.
func Migrate(ctx context.Context, url string, logger *slog.Logger) error {
	options := brant.DefaultOptions().
		WithTableName("_version").
		WithFilesystem(migrations).
		WithDataSourceName(url)

	provider, err := brant.NewProvider(logger, dialect.Postgres, options)
	if err != nil {
		return fmt.Errorf("error while constructing the migration provider: %w", err)
	}

	applied, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("error while applying migrations: %w", err)
	}

	for _, migration := range applied {
		logger.Info("applied migration", "migration", migration)
	}

	if err := provider.Close(); err != nil {
		return fmt.Errorf("error while closing the migration connection: %w", err)
	}

	return nil
}

// NewPSQL creates a store backed by PostgreSQL and S3.
func NewPSQL(ctx context.Context, config Config, logger *slog.Logger) (*Store, error) {
	if err := Migrate(ctx, config.URL, logger); err != nil {
		return nil, err
	}

	db, err := NewPSQLDB(ctx, config.URL, config.Quota)
	if err != nil {
		return nil, err
	}

	client, err := s3.NewClient(config.S3.URL, config.S3.Region, nil)
	if err != nil {
		db.Close()

		return nil, fmt.Errorf("could not create S3 client: %w", err)
	}

	blob, err := s3cache.NewS3Cache(config.S3.Cache, client, logger.With("component", "s3cache"))
	if err != nil {
		db.Close()

		return nil, fmt.Errorf("could not create S3 cache: %w", err)
	}

	store, err := NewStore(db, blob)
	if err != nil {
		db.Close()

		return nil, err
	}

	return store, nil
}

// For returns the file system view for one user.
func (s *Store) For(uid int64) *FS {
	return &FS{store: s, uid: uid}
}

// Run implements run.Runnable.
func (s *Store) Run(step run.Step) error {
	defer s.db.Close()

	step.Notify()

	<-step.Context().Done()

	return nil
}

// Ensure the store implements the run interface.
var _ run.Runnable = (*Store)(nil)
