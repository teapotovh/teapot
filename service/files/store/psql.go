package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/observability"
)

// ErrInvalidKind reports an unknown inode kind.
var ErrInvalidKind = errors.New("invalid inode kind")

const uniqueViolationCode = "23505"

// PSQL is the PostgreSQL metadata backend.
type PSQL struct {
	pool  *pgxpool.Pool
	quota int64
}

// NewPSQLDB creates a PostgreSQL metadata backend from a connection URL.
func NewPSQLDB(ctx context.Context, url string, quota int64) (*PSQL, error) {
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

	return &PSQL{pool: pool, quota: quota}, nil
}

const (
	inodeColumns = `inodes.uid, inodes.node_id, inodes.revision, inodes.parent_id, inodes.name,
		inodes.kind, inodes.ref, inodes.hash, inodes.size, inodes.mtime`

	revisionQuery = `
		INSERT INTO revisions (uid, value) VALUES ($1, 1)
		ON CONFLICT (uid) DO UPDATE SET value = revisions.value + 1
		RETURNING value;
	`

	resolveQuery = `
		WITH RECURSIVE resolve(node_id, depth) AS (
			SELECT $2::BIGINT, 0
			UNION ALL
			SELECT inodes.node_id, resolve.depth + 1
			FROM resolve
			JOIN inodes ON inodes.uid = $1
				AND inodes.parent_id = resolve.node_id
				AND inodes.name = ($3::TEXT[])[resolve.depth + 1]
			WHERE resolve.depth < CARDINALITY($3::TEXT[])
		)
		SELECT ` + inodeColumns + `
		FROM resolve
		JOIN inodes ON inodes.uid = $1
			AND inodes.node_id = resolve.node_id
		WHERE resolve.depth = CARDINALITY($3::TEXT[])
		LIMIT 1;
	`

	listQuery = `
		SELECT ` + inodeColumns + `
		FROM inodes
		WHERE uid = $1
			AND parent_id = $2
			AND name > $3
		ORDER BY name
		LIMIT $4;
	`

	usageQuery = `
		SELECT COALESCE(SUM(size), 0)
		FROM inodes
		WHERE uid = $1
			AND kind = $2
			AND node_id <> $3;
	`

	upsertQuery = `
		INSERT INTO inodes (uid, node_id, revision, parent_id, name, kind, ref, hash, size, mtime)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (uid, node_id) DO UPDATE SET
			parent_id = EXCLUDED.parent_id,
			name = EXCLUDED.name,
			kind = EXCLUDED.kind,
			size = EXCLUDED.size,
			mtime = EXCLUDED.mtime,
			hash = EXCLUDED.hash,
			ref = EXCLUDED.ref,
			revision = EXCLUDED.revision;
	`

	deleteInodeQuery = `DELETE FROM inodes WHERE uid = $1 AND node_id = $2;`

	renameQuery = `
		UPDATE inodes SET parent_id = $1, name = $2, revision = $3, mtime = $4
		WHERE uid = $5 AND node_id = $6;
	`
)

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Resolve implements DB.
func (p *PSQL) Resolve(ctx context.Context, uid int64, pth string) (Inode, error) {
	return resolve(ctx, p.pool, uid, pth)
}

// List implements DB.
func (p *PSQL) List(
	ctx context.Context,
	uid int64,
	parentID uint64,
	after string,
	limit int,
) ([]Inode, error) {
	rows, err := p.pool.Query(ctx, listQuery, uid, int64(parentID), after, limit) //nolint:gosec
	if err != nil {
		return nil, fmt.Errorf("error while listing inodes: %w", err)
	}

	return scanInodes(rows)
}

// Put implements DB.
func (p *PSQL) Put(
	ctx context.Context,
	uid int64,
	pth, s3Key string,
	hash Hash,
	size int64,
) (inode *Inode, err error) {
	parentPath, name, err := splitPath(pth)
	if err != nil {
		return nil, err
	}

	clean := path.Join(parentPath, name)

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("error while starting transaction: %w", err)
	}

	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback(ctx))
		}
	}()

	revision, err := allocateRevision(ctx, tx, uid)
	if err != nil {
		return nil, err
	}

	parent, err := resolveParent(ctx, tx, uid, parentPath)
	if err != nil {
		return nil, err
	}

	existing, err := resolve(ctx, tx, uid, clean)
	switch {
	case err == nil:
		if existing.Kind == KindDirectory {
			return nil, ErrIsDirectory
		}
	case errors.Is(err, ErrNotFound):
		existing = Inode{}
	default:
		return nil, err
	}

	if p.quota > 0 {
		used, err := usage(ctx, tx, uid, existing.NodeID)
		if err != nil {
			return nil, err
		}

		if used+size > p.quota {
			return nil, ErrQuotaExceeded
		}
	}

	nodeID := existing.NodeID
	if nodeID == 0 {
		nodeID = revision
	}

	stored := Inode{
		UID:      uid,
		NodeID:   nodeID,
		ParentID: parent.NodeID,
		Name:     name,
		Kind:     KindFile,
		Size:     size,
		ModTime:  time.Now().UTC(),
		Hash:     hash,
		S3Key:    s3Key,
		Revision: revision,
	}

	if err := storeInode(ctx, tx, stored); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &stored, nil
}

// Available implements DB.
func (p *PSQL) Available(ctx context.Context, uid int64, pth string) (int64, error) {
	if p.quota <= 0 {
		return math.MaxInt64, nil
	}

	existing, err := resolve(ctx, p.pool, uid, pth)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return 0, err
	}

	used, err := usage(ctx, p.pool, uid, existing.NodeID)
	if err != nil {
		return 0, err
	}

	return max(p.quota-used, 0), nil
}

// Mkdir implements DB.
func (p *PSQL) Mkdir(ctx context.Context, uid int64, pth string) (err error) {
	clean, err := fs.CleanPath(pth)
	if err != nil {
		return err
	}

	if clean == fs.PathSeparator {
		return ErrInvalidPath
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

	parent := syntheticRoot(uid)

	revision, err := allocateRevision(ctx, tx, uid)
	if err != nil {
		return err
	}

	usedRevision := false
	names := strings.Split(strings.TrimPrefix(clean, fs.PathSeparator), fs.PathSeparator)
	parentPath := fs.PathSeparator

	for i, rawName := range names {
		name, err := NormalizeName(rawName)
		if err != nil {
			return err
		}

		if parent.Kind != KindDirectory {
			return ErrNotDirectory
		}

		childPath := path.Join(parentPath, name)

		child, err := resolve(ctx, tx, uid, childPath)
		switch {
		case err == nil:
			if i == len(names)-1 {
				return ErrAlreadyExists
			}

			parent = child
		case errors.Is(err, ErrNotFound):
			if usedRevision {
				revision, err = allocateRevision(ctx, tx, uid)
				if err != nil {
					return err
				}
			}

			usedRevision = true

			child = Inode{
				UID:      uid,
				NodeID:   revision,
				ParentID: parent.NodeID,
				Name:     name,
				Kind:     KindDirectory,
				ModTime:  time.Now().UTC(),
				Revision: revision,
			}

			if err := storeInode(ctx, tx, child); err != nil {
				return err
			}

			parent = child
		default:
			return err
		}

		parentPath = childPath
	}

	return tx.Commit(ctx)
}

// Delete implements DB.
func (p *PSQL) Delete(ctx context.Context, uid int64, pth string) (err error) {
	parentPath, name, err := splitPath(pth)
	if err != nil {
		return err
	}

	clean := path.Join(parentPath, name)

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("error while starting transaction: %w", err)
	}

	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback(ctx))
		}
	}()

	if _, err := allocateRevision(ctx, tx, uid); err != nil {
		return err
	}

	inode, err := resolve(ctx, tx, uid, clean)
	if err != nil {
		return err
	}

	if inode.Kind == KindDirectory {
		rows, err := tx.Query(ctx, listQuery, uid, int64(inode.NodeID), "", 1) //nolint:gosec
		if err != nil {
			return fmt.Errorf("error while listing inodes: %w", err)
		}

		children, err := scanInodes(rows)
		if err != nil {
			return err
		}

		if len(children) > 0 {
			return ErrNotEmpty
		}
	}

	if _, err := tx.Exec(ctx, deleteInodeQuery, uid, int64(inode.NodeID)); err != nil { //nolint:gosec
		return fmt.Errorf("error while deleting the inode: %w", err)
	}

	return tx.Commit(ctx)
}

// Rename implements DB.
func (p *PSQL) Rename(ctx context.Context, uid int64, oldPath, newPath string) (err error) {
	oldParent, oldName, err := splitPath(oldPath)
	if err != nil {
		return err
	}

	newParentPath, newName, err := splitPath(newPath)
	if err != nil {
		return err
	}

	oldClean := path.Join(oldParent, oldName)
	newClean := path.Join(newParentPath, newName)

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("error while starting transaction: %w", err)
	}

	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback(ctx))
		}
	}()

	revision, err := allocateRevision(ctx, tx, uid)
	if err != nil {
		return err
	}

	inode, err := resolve(ctx, tx, uid, oldClean)
	if err != nil {
		return err
	}

	parent, err := resolveParent(ctx, tx, uid, newParentPath)
	if err != nil {
		return err
	}

	_, err = resolve(ctx, tx, uid, newClean)
	switch {
	case err == nil:
		return ErrAlreadyExists
	case !errors.Is(err, ErrNotFound):
		return err
	}

	if inode.Kind == KindDirectory &&
		(newClean == oldClean || strings.HasPrefix(newClean, oldClean+fs.PathSeparator)) {
		return ErrInvalidPath
	}

	_, err = tx.Exec(
		ctx,
		renameQuery,
		int64(parent.NodeID), //nolint:gosec
		newName,
		int64(revision), //nolint:gosec
		time.Now().UTC(),
		uid,
		int64(inode.NodeID), //nolint:gosec
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrAlreadyExists
		}

		return fmt.Errorf("error while renaming the inode: %w", err)
	}

	return tx.Commit(ctx)
}

// Close implements DB.
func (p *PSQL) Close() {
	p.pool.Close()
}

func storeInode(ctx context.Context, tx pgx.Tx, inode Inode) error {
	kind, err := storedKindOf(inode.Kind)
	if err != nil {
		return err
	}

	_, err = tx.Exec(
		ctx,
		upsertQuery,
		inode.UID,
		int64(inode.NodeID),   //nolint:gosec
		int64(inode.Revision), //nolint:gosec
		int64(inode.ParentID), //nolint:gosec
		inode.Name,
		kind,
		inode.S3Key,
		string(inode.Hash),
		inode.Size,
		inode.ModTime,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrAlreadyExists
		}

		return fmt.Errorf("error while storing the inode: %w", err)
	}

	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError

	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode
}

func resolveParent(ctx context.Context, q querier, uid int64, pth string) (Inode, error) {
	if pth == fs.PathSeparator {
		return syntheticRoot(uid), nil
	}

	inode, err := resolve(ctx, q, uid, pth)
	if err != nil {
		return Inode{}, err
	}

	if inode.Kind != KindDirectory {
		return Inode{}, ErrNotDirectory
	}

	return inode, nil
}

func usage(ctx context.Context, q querier, uid int64, exclude uint64) (int64, error) {
	var used int64

	err := q.QueryRow(ctx, usageQuery, uid, storedFile, int64(exclude)).Scan(&used) //nolint:gosec
	if err != nil {
		return 0, fmt.Errorf("error while reading the usage: %w", err)
	}

	return used, nil
}

func resolve(ctx context.Context, q querier, uid int64, pth string) (Inode, error) {
	clean, err := fs.CleanPath(pth)
	if err != nil {
		return Inode{}, err
	}

	if clean == fs.PathSeparator {
		return syntheticRoot(uid), nil
	}

	names := strings.Split(strings.TrimPrefix(clean, fs.PathSeparator), fs.PathSeparator)

	inode, err := scanInode(q.QueryRow(ctx, resolveQuery, uid, int64(RootNodeID), names))
	if errors.Is(err, pgx.ErrNoRows) {
		return Inode{}, ErrNotFound
	}

	if err != nil {
		return Inode{}, fmt.Errorf("error while resolving the path: %w", err)
	}

	return inode, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanInode(row scanner) (Inode, error) {
	var (
		inode    Inode
		nodeID   int64
		parentID int64
		kind     int16
		hash     string
		revision int64
	)

	err := row.Scan(
		&inode.UID,
		&nodeID,
		&revision,
		&parentID,
		&inode.Name,
		&kind,
		&inode.S3Key,
		&hash,
		&inode.Size,
		&inode.ModTime,
	)
	if err != nil {
		return Inode{}, err
	}

	switch storedKind(kind) {
	case storedDirectory:
		inode.Kind = KindDirectory
	case storedFile:
		inode.Kind = KindFile
	default:
		return Inode{}, ErrInvalidKind
	}

	inode.NodeID = uint64(nodeID)     //nolint:gosec
	inode.ParentID = uint64(parentID) //nolint:gosec
	inode.Hash = Hash(hash)
	inode.Revision = uint64(revision) //nolint:gosec

	return inode, nil
}

func scanInodes(rows pgx.Rows) ([]Inode, error) {
	defer rows.Close()

	inodes := make([]Inode, 0)

	for rows.Next() {
		inode, err := scanInode(rows)
		if err != nil {
			return nil, fmt.Errorf("error while scanning inode: %w", err)
		}

		inodes = append(inodes, inode)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error while reading inodes: %w", err)
	}

	return inodes, nil
}

// Ensure *PSQL implements DB.
var _ DB = (*PSQL)(nil)

// ReadinessChecks implements observability.ReadinessChecks.
func (p *PSQL) ReadinessChecks() map[string]observability.Check {
	return map[string]observability.Check{
		"files/store/psql": observability.CheckFunc(p.ping),
	}
}

func (p *PSQL) ping(ctx context.Context) error {
	if err := p.pool.Ping(ctx); err != nil {
		return fmt.Errorf("error while pinging PostgreSQL: %w", err)
	}

	return nil
}

func allocateRevision(ctx context.Context, tx pgx.Tx, uid int64) (uint64, error) {
	var revision uint64

	if err := tx.QueryRow(ctx, revisionQuery, uid).Scan(&revision); err != nil {
		return 0, fmt.Errorf("error while allocating the revision: %w", err)
	}

	return revision, nil
}
