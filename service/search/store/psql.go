package store

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"git.sr.ht/~bitfehler/brant"
	"git.sr.ht/~bitfehler/brant/database/dialect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/teapotovh/teapot/lib/run"

	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrations embed.FS

// EmbeddingDimensions is the number of dimensions of an embedding vector.
const EmbeddingDimensions = 384

const (
	iterativeScanQuery = `SET LOCAL hnsw.iterative_scan = relaxed_order;`

	searchQuery = `
		SELECT documents.id, chunks.text, documents.properties, documents.ref,
			chunks.position, 1 - (chunks.embedding <=> $2::vector)
		FROM chunks
		JOIN documents ON documents.service = chunks.service AND documents.id = chunks.id
		WHERE documents.service = $1
			AND ($3::jsonb IS NULL OR documents.properties @> $3::jsonb)
		ORDER BY chunks.embedding <=> $2::vector
		LIMIT $4 OFFSET $5;
	`

	versionQuery = `SELECT version FROM documents WHERE service = $1 AND id = $2;`

	upsertDocumentQuery = `
		INSERT INTO documents (service, id, version, properties, ref)
		VALUES ($1, $2, $3, $4::jsonb, $5::jsonb)
		ON CONFLICT (service, id) DO UPDATE SET
			version = EXCLUDED.version,
			properties = EXCLUDED.properties,
			ref = EXCLUDED.ref;
	`

	deleteDocumentChunksQuery = `DELETE FROM chunks WHERE service = $1 AND id = $2;`

	insertChunkQuery = `
		INSERT INTO chunks (service, id, ordinal, text, embedding, position)
		VALUES ($1, $2, $3, $4, $5::vector, $6::jsonb)
		ON CONFLICT (service, id, ordinal) DO UPDATE SET
			text = EXCLUDED.text,
			embedding = EXCLUDED.embedding,
			position = EXCLUDED.position;
	`

	deleteDocumentQuery = `DELETE FROM documents WHERE service = $1 AND id = $2;`
)

// PSQL is the PostgreSQL search store backend.
type PSQL struct {
	pool *pgxpool.Pool

	metrics metrics
}

// NewPSQLDB creates a PostgreSQL search store backend from a connection URL.
func NewPSQLDB(ctx context.Context, url string) (*PSQL, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("error while parsing the PostgreSQL URL: %w", err)
	}

	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		return nil, fmt.Errorf("error while opening the PostgreSQL pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()

		return nil, fmt.Errorf("error while connecting to PostgreSQL: %w", err)
	}

	return &PSQL{pool: pool}, nil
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

// NewPSQL creates a store backed by PostgreSQL.
func NewPSQL(ctx context.Context, url string, logger *slog.Logger) (*PSQL, error) {
	if err := Migrate(ctx, url, logger); err != nil {
		return nil, err
	}

	psql, err := NewPSQLDB(ctx, url)
	if err != nil {
		return nil, err
	}

	psql.metrics.initMetrics(metricsBackendPSQL)

	return psql, nil
}

// Search implements Store.
func (p *PSQL) Search(
	ctx context.Context,
	service Service,
	vector []float32,
	properties json.RawMessage,
	limit, offset int,
) (hits []Hit, err error) {
	start := time.Now()
	defer func() { p.metrics.observeOperation(metricsOperationSearch, start, err) }()

	var filter any
	if len(properties) > 0 {
		filter = string(properties)
	}

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("error while starting transaction: %w", err)
	}

	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback(ctx))
		}
	}()

	if _, err := tx.Exec(ctx, iterativeScanQuery); err != nil {
		return nil, fmt.Errorf("error while enabling iterative scan: %w", err)
	}

	rows, err := tx.Query(
		ctx,
		searchQuery,
		service,
		formatVector(vector),
		filter,
		limit,
		offset,
	)
	if err != nil {
		return nil, fmt.Errorf("error while searching the index: %w", err)
	}

	for rows.Next() {
		var (
			hit        Hit
			properties []byte
			ref        []byte
			position   []byte
			score      float64
		)

		err := rows.Scan(&hit.ID, &hit.Text, &properties, &ref, &position, &score)
		if err != nil {
			rows.Close()

			return nil, fmt.Errorf("error while scanning a search hit: %w", err)
		}

		hit.Properties = properties
		hit.Ref = ref
		hit.Position = position
		hit.Score = float32(score)

		hits = append(hits, hit)
	}

	if err := rows.Err(); err != nil {
		rows.Close()

		return nil, fmt.Errorf("error while reading search hits: %w", err)
	}

	rows.Close()

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("error while committing the search: %w", err)
	}

	return hits, nil
}

// Version implements Store.
func (p *PSQL) Version(ctx context.Context, service Service, id string) (version string, err error) {
	start := time.Now()
	defer func() { p.metrics.observeOperation(metricsOperationVersion, start, err) }()

	if err := p.pool.QueryRow(ctx, versionQuery, service, id).Scan(&version); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}

		return "", fmt.Errorf("error while reading the document version: %w", err)
	}

	return version, nil
}

// Put implements Store.
func (p *PSQL) Put(
	ctx context.Context,
	document Document,
	chunks []Chunk,
) (err error) {
	start := time.Now()
	defer func() { p.metrics.observeOperation(metricsOperationPut, start, err) }()

	if err := validateChunks(document, chunks); err != nil {
		return err
	}

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("error while starting transaction: %w", err)
	}

	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback(ctx))
		}
	}()

	if _, err := tx.Exec(
		ctx,
		upsertDocumentQuery,
		document.Service,
		document.ID,
		document.Version,
		string(normalizeJSON(document.Properties)),
		string(normalizeJSON(document.Ref)),
	); err != nil {
		return fmt.Errorf("error while writing a document: %w", err)
	}

	if _, err := tx.Exec(ctx, deleteDocumentChunksQuery, document.Service, document.ID); err != nil {
		return fmt.Errorf("error while deleting old chunks: %w", err)
	}

	for _, chunk := range chunks {
		if _, err := tx.Exec(
			ctx,
			insertChunkQuery,
			chunk.Service,
			chunk.ID,
			chunk.Ordinal,
			chunk.Text,
			formatVector(chunk.Embedding),
			string(normalizeJSON(chunk.Position)),
		); err != nil {
			return fmt.Errorf("error while writing a chunk: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("error while committing a document: %w", err)
	}

	return nil
}

// Delete implements Store.
func (p *PSQL) Delete(
	ctx context.Context,
	service Service,
	id string,
) (err error) {
	start := time.Now()
	defer func() { p.metrics.observeOperation(metricsOperationDelete, start, err) }()

	if _, err := p.pool.Exec(ctx, deleteDocumentQuery, service, id); err != nil {
		return fmt.Errorf("error while deleting a document: %w", err)
	}

	return nil
}

// Ping implements Store.
func (p *PSQL) Ping(ctx context.Context) error {
	if err := p.pool.Ping(ctx); err != nil {
		return fmt.Errorf("error while pinging PostgreSQL: %w", err)
	}

	return nil
}

// Close closes the database connections.
func (p *PSQL) Close() {
	p.pool.Close()
}

// Run implements run.Runnable.
func (p *PSQL) Run(step run.Step) error {
	defer p.Close()

	step.Notify()

	<-step.Context().Done()

	return nil
}

func formatVector(vector []float32) string {
	var b strings.Builder

	b.WriteByte('[')

	for i, value := range vector {
		if i > 0 {
			b.WriteByte(',')
		}

		b.WriteString(strconv.FormatFloat(float64(value), 'f', -1, 32))
	}

	b.WriteByte(']')

	return b.String()
}

// Ensure *PSQL implements Store.
var _ Store = (*PSQL)(nil)
