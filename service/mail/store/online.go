package store

import (
	"context"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"git.sr.ht/~bitfehler/brant"
	"git.sr.ht/~bitfehler/brant/database/dialect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/s3cache"

	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrations embed.FS

// PSQLPool is the subset of the PostgreSQL pool used by the store.
type PSQLPool interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
	Ping(ctx context.Context) error
	Close()
}

// NewPSQLPool applies migrations and opens a ready PostgreSQL pool.
func NewPSQLPool(ctx context.Context, psql string, logger *slog.Logger) (*pgxpool.Pool, error) {
	options := brant.DefaultOptions().
		WithTableName("_mail_version").
		WithFilesystem(migrations).
		WithDataSourceName(psql)

	provider, err := brant.NewProvider(logger, dialect.Postgres, options)
	if err != nil {
		return nil, fmt.Errorf("error while constructing the migration provider: %w", err)
	}

	applied, err := provider.Up(ctx)
	if err != nil {
		return nil, fmt.Errorf("error while applying migrations: %w", err)
	}

	for _, migration := range applied {
		logger.Info("applied migration", "migration", migration)
	}

	if err := provider.Close(); err != nil {
		return nil, fmt.Errorf("error while closing the migration connection: %w", err)
	}

	config, err := pgxpool.ParseConfig(psql)
	if err != nil {
		return nil, fmt.Errorf("error while parsing the psql URL: %w", err)
	}

	config.MaxConns = 8
	config.MinConns = 1

	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		return nil, fmt.Errorf("error while opening the psql pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()

		return nil, fmt.Errorf("error while connecting to psql: %w", err)
	}

	return pool, nil
}

const mailboxColumns = `
	id,
	owner,
	name,
	uid_validity,
	uid_next,
	created_at`

const getMailboxQuery = `
	SELECT ` + mailboxColumns + `
	FROM mailboxes
	WHERE owner = $1 AND name = $2 AND deleted_at IS NULL;`

const createMailboxQuery = `
	INSERT INTO mailboxes (id, owner, name, uid_validity)
	VALUES ($1, $2, $3, $4)
	RETURNING ` + mailboxColumns + `;`

const storeBlobQuery = `
	INSERT INTO blobs (sha256, etag, size)
	VALUES ($1, $2, $3)
	ON CONFLICT (sha256) DO NOTHING;`

const allocateUIDQuery = `
	UPDATE mailboxes
	SET uid_next = uid_next + 1,
	    change_seq = change_seq + 1,
	    highest_mod_seq = highest_mod_seq + 1
	WHERE id = $1 AND deleted_at IS NULL
	RETURNING uid_next - 1, change_seq, highest_mod_seq;`

const storeMessageQuery = `
	INSERT INTO messages (
		mailbox,
		uid,
		blob,
		flags,
		internal_date,
		size,
		mod_seq,
		change_seq
	)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	RETURNING mailbox, uid, flags, internal_date, size, blob;`

// Online is a PostgreSQL and S3 backed Store.
type Online struct {
	logger *slog.Logger

	pool     PSQLPool
	blob     s3cache.Blob
	notifier Notifier
	metrics  metrics
}

func NewOnline(
	pool PSQLPool,
	blob s3cache.Blob,
	notifier Notifier,
	logger *slog.Logger,
) (*Online, error) {
	if pool == nil {
		return nil, ErrPSQLPoolRequired
	}

	if blob == nil {
		return nil, ErrBlobRequired
	}

	online := &Online{
		logger:   logger,
		pool:     pool,
		blob:     blob,
		notifier: notifier,
	}
	online.metrics.initMetrics("psql")

	return online, nil
}

func scanMailbox(row pgx.Row) (*Mailbox, error) {
	var (
		mailbox     Mailbox
		uidValidity int64
		uidNext     int64
	)

	if err := row.Scan(
		&mailbox.ID,
		&mailbox.Owner,
		&mailbox.Name,
		&uidValidity,
		&uidNext,
		&mailbox.CreatedAt,
	); err != nil {
		return nil, err
	}

	mailbox.UIDValidity = uint32(uidValidity) //nolint:gosec
	mailbox.UIDNext = uint32(uidNext)         //nolint:gosec

	return &mailbox, nil
}

func (o *Online) GetMailbox(ctx context.Context, owner, name string) (*Mailbox, error) {
	mailbox, err := scanMailbox(o.pool.QueryRow(ctx, getMailboxQuery, owner, CanonicalMailboxName(name)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrMailboxNotFound
		}

		return nil, fmt.Errorf("error while getting mailbox: %w", err)
	}

	return mailbox, nil
}

func (o *Online) CreateMailbox(ctx context.Context, owner, name string) (*Mailbox, error) {
	name = CanonicalMailboxName(name)
	if !validMailboxName(name) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidMailboxName, name)
	}

	id := uuid.New()

	mailbox, err := scanMailbox(o.pool.QueryRow(
		ctx,
		createMailboxQuery,
		id,
		owner,
		name,
		randomUIDValidity(),
	))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrMailboxAlreadyExists
		}

		return nil, fmt.Errorf("error while creating mailbox: %w", err)
	}

	return mailbox, nil
}

func blobKey(digest []byte) string {
	raw := hex.EncodeToString(digest)

	return "mail/" + raw[:2] + "/" + raw[2:4] + "/" + raw
}

//nolint:funcorder
func (o *Online) storeBlob(ctx context.Context, data []byte) ([]byte, string, error) {
	digest := digestBytes(data)
	key := blobKey(digest)

	writer, err := o.blob.Put(ctx, key)
	if err != nil {
		return nil, "", fmt.Errorf("error while starting the S3 upload: %w", err)
	}

	if len(data) > 0 {
		if _, err := writer.WriteAt(data, 0); err != nil {
			return nil, "", errors.Join(
				fmt.Errorf("error while writing the S3 object: %w", err),
				writer.Abort(),
			)
		}
	}

	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("error while completing the S3 upload: %w", err)
	}

	etag, ok := writer.Hash()
	if !ok {
		return nil, "", ErrMissingETag
	}

	return digest, etag.String(), nil
}

func (o *Online) Append(
	ctx context.Context,
	mailboxID uuid.UUID,
	data []byte,
	flags []string,
	internalDate time.Time,
) (*Message, error) {
	start := time.Now()

	message, err := o.append(ctx, mailboxID, data, flags, internalDate)

	status := metricsStatusSuccess
	if err != nil {
		status = metricsStatusError
	}

	o.metrics.observeAppend(status, time.Since(start))

	return message, err
}

//nolint:funcorder
func (o *Online) append(
	ctx context.Context,
	mailboxID uuid.UUID,
	data []byte,
	flags []string,
	internalDate time.Time,
) (*Message, error) {
	digest, etag, err := o.storeBlob(ctx, data)
	if err != nil {
		return nil, err
	}

	if internalDate.IsZero() {
		internalDate = time.Now().UTC()
	}

	tx, err := o.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("error while beginning transaction: %w", err)
	}

	defer func() {
		if err := tx.Rollback(context.Background()); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			o.logger.WarnContext(ctx, "error while rolling back append transaction", "err", err)
		}
	}()

	if _, err := tx.Exec(ctx, storeBlobQuery, digest, etag, len(data)); err != nil {
		return nil, fmt.Errorf("error while storing blob metadata: %w", err)
	}

	var (
		uid       int64
		changeSeq int64
		modSeq    int64
	)

	if err := tx.QueryRow(ctx, allocateUIDQuery, mailboxID).Scan(&uid, &changeSeq, &modSeq); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrMailboxNotFound
		}

		return nil, fmt.Errorf("error while allocating a message UID: %w", err)
	}

	message := Message{
		MailboxID:    mailboxID,
		UID:          uint32(uid), //nolint:gosec
		Flags:        normalizeFlags(flags),
		InternalDate: internalDate.UTC(),
		Size:         int64(len(data)),
		Digest:       digest,
	}

	if err := tx.QueryRow(
		ctx,
		storeMessageQuery,
		mailboxID,
		uid,
		digest,
		message.Flags,
		message.InternalDate,
		message.Size,
		modSeq,
		changeSeq,
	).Scan(
		&message.MailboxID,
		&message.UID,
		&message.Flags,
		&message.InternalDate,
		&message.Size,
		&message.Digest,
	); err != nil {
		return nil, fmt.Errorf("error while storing message: %w", err)
	}

	if o.notifier != nil {
		if err := o.notifier.Notify(ctx, tx, ChannelMailChanges, mailboxID[:]); err != nil {
			return nil, fmt.Errorf("error while notifying mailbox change: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("error while committing message: %w", err)
	}

	return &message, nil
}

func (o *Online) Run(step run.Step) error {
	defer o.pool.Close()

	step.Notify()
	<-step.Context().Done()

	return nil
}

var (
	_ Store                         = (*Online)(nil)
	_ run.Runnable                  = (*Online)(nil)
	_ observability.Metrics         = (*Online)(nil)
	_ observability.ReadinessChecks = (*Online)(nil)
	_ PSQLPool                      = (*pgxpool.Pool)(nil)
)
