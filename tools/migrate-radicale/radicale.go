package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// radicaleCollection is one row of the Radicale collection table, enriched
// with its materialized path.
type radicaleCollection struct {
	ID       string
	ParentID string
	Modified time.Time
	Name     string

	// Path is the Radicale path without leading or trailing slashes, for
	// example "luca/calendars" or an empty string for the root collection.
	Path string

	Metadata map[string]string
}

// radicaleItem is one row of the Radicale item table.
type radicaleItem struct {
	ID           string
	CollectionID string
	Modified     time.Time
	Name         string
	Data         []byte
}

// radicaleStorage holds a consistent snapshot of the Radicale database.
type radicaleStorage struct {
	Collections map[string]*radicaleCollection
	Items       []radicaleItem
}

func (storage *radicaleStorage) sortedCollections() []*radicaleCollection {
	collections := make([]*radicaleCollection, 0, len(storage.Collections))
	for _, collection := range storage.Collections {
		collections = append(collections, collection)
	}

	sort.Slice(collections, func(i, j int) bool {
		return collections[i].Path < collections[j].Path
	})

	return collections
}

// readRadicale reads the whole Radicale SQL storage inside a single read-only
// transaction. The transaction uses repeatable read so that collections,
// metadata and items belong to the same snapshot.
func readRadicale(ctx context.Context, pool interface {
	BeginTx(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error)
}) (*radicaleStorage, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return nil, fmt.Errorf("could not begin read-only radicale transaction: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }()

	collections, err := readRadicaleCollections(ctx, tx)
	if err != nil {
		return nil, err
	}

	if err := readRadicaleMetadata(ctx, tx, collections); err != nil {
		return nil, err
	}

	items, err := readRadicaleItems(ctx, tx)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("could not commit read-only radicale transaction: %w", err)
	}

	storage := &radicaleStorage{
		Collections: collections,
		Items:       items,
	}

	if err := storage.buildPaths(); err != nil {
		return nil, err
	}

	return storage, nil
}

func readRadicaleCollections(ctx context.Context, tx pgx.Tx) (map[string]*radicaleCollection, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, COALESCE(parent_id::text, ''), modified, COALESCE(name, '')
		FROM collection
		ORDER BY id;
	`)
	if err != nil {
		return nil, fmt.Errorf("could not list radicale collections: %w", err)
	}

	defer rows.Close()

	collections := map[string]*radicaleCollection{}

	for rows.Next() {
		collection := &radicaleCollection{Metadata: map[string]string{}}

		if err := rows.Scan(
			&collection.ID,
			&collection.ParentID,
			&collection.Modified,
			&collection.Name,
		); err != nil {
			return nil, fmt.Errorf("could not scan radicale collection: %w", err)
		}

		collections[collection.ID] = collection
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("could not read all radicale collections: %w", err)
	}

	return collections, nil
}

func readRadicaleMetadata(
	ctx context.Context,
	tx pgx.Tx,
	collections map[string]*radicaleCollection,
) error {
	rows, err := tx.Query(ctx, `
		SELECT collection_id::text, key, COALESCE(value, '')
		FROM collection_metadata
		ORDER BY collection_id, key;
	`)
	if err != nil {
		return fmt.Errorf("could not list radicale metadata: %w", err)
	}

	defer rows.Close()

	for rows.Next() {
		var (
			collectionID string
			key          string
			value        string
		)

		if err := rows.Scan(&collectionID, &key, &value); err != nil {
			return fmt.Errorf("could not scan radicale metadata: %w", err)
		}

		collection, ok := collections[collectionID]
		if !ok {
			return fmt.Errorf("%w: %s", errOrphanMetadata, collectionID)
		}

		collection.Metadata[key] = value
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("could not read all radicale metadata: %w", err)
	}

	return nil
}

func readRadicaleItems(ctx context.Context, tx pgx.Tx) ([]radicaleItem, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, collection_id::text, modified, COALESCE(name, ''), data
		FROM item
		WHERE data IS NOT NULL;
	`)
	if err != nil {
		return nil, fmt.Errorf("could not list radicale items: %w", err)
	}

	defer rows.Close()

	var items []radicaleItem

	for rows.Next() {
		var item radicaleItem

		if err := rows.Scan(
			&item.ID,
			&item.CollectionID,
			&item.Modified,
			&item.Name,
			&item.Data,
		); err != nil {
			return nil, fmt.Errorf("could not scan radicale item: %w", err)
		}

		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("could not read all radicale items: %w", err)
	}

	return items, nil
}

// buildPaths materializes the path of every collection by walking up the
// parent chain. The Radicale root collection has no parent and an empty name.
func (storage *radicaleStorage) buildPaths() error {
	for _, collection := range storage.Collections {
		materialized, err := storage.materializePath(collection.ID)
		if err != nil {
			return err
		}

		collection.Path = materialized
	}

	return nil
}

func (storage *radicaleStorage) materializePath(id string) (string, error) {
	var parts []string

	seen := map[string]struct{}{}

	current := id
	for {
		if _, loop := seen[current]; loop {
			return "", fmt.Errorf("%w: %s", errCollectionCycle, current)
		}

		seen[current] = struct{}{}

		collection, ok := storage.Collections[current]
		if !ok {
			return "", fmt.Errorf("%w: %s", errMissingCollection, current)
		}

		if collection.ParentID == "" {
			if collection.Name != "" {
				return "", fmt.Errorf("%w: %q", errInvalidRootCollection, collection.Name)
			}

			break
		}

		if collection.Name == "" {
			return "", fmt.Errorf("%w: %s", errEmptyCollectionName, collection.ID)
		}

		parts = append(parts, collection.Name)

		current = collection.ParentID
	}

	for left, right := 0, len(parts)-1; left < right; left, right = left+1, right-1 {
		parts[left], parts[right] = parts[right], parts[left]
	}

	return strings.Join(parts, "/"), nil
}

// splitRadicalePath returns the segments of a materialized Radicale path.
func splitRadicalePath(path string) []string {
	if path == "" {
		return nil
	}

	return strings.Split(path, "/")
}
