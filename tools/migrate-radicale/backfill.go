package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"log/slog"
	"maps"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/teapotovh/teapot/lib/webdav/caldav"
	"github.com/teapotovh/teapot/service/calendar/store"
)

// legacyCalendarMetadata is the calendar metadata JSON written before
// calendar properties were stored in a single map. It exists only to read old
// rows during the backfill.
//
//nolint:tagliatelle
type legacyCalendarMetadata struct {
	Name                  string           `json:"name,omitempty"`
	Description           string           `json:"description,omitempty"`
	SupportedComponentSet []string         `json:"supported-component-set,omitempty"`
	MaxResourceSize       int64            `json:"max-resource-size,omitempty"`
	Color                 string           `json:"color,omitempty"`
	Tag                   string           `json:"tag,omitempty"`
	DeadProperties        []legacyProperty `json:"dead-properties,omitempty"`
}

// legacyProperty is one entry of the old dead-properties array.
type legacyProperty struct {
	Name  xml.Name `json:"name"`
	Value string   `json:"value"`
}

// backfillStats summarizes the calendar metadata format conversion.
type backfillStats struct {
	Scanned   int `json:"scanned"`
	Current   int `json:"current"`
	Legacy    int `json:"legacy"`
	Converted int `json:"converted"`
}

// legacyCalendar is one row that still uses the old metadata format.
type legacyCalendar struct {
	Path       string
	Properties store.CalendarProperties
}

// backfillProperties converts calendar metadata rows from the old typed JSON
// format to the property map format. The conversion applies to every row and
// ignores the user filter, because it is a storage format change rather than a
// data import.
//
// The backfill is idempotent: rows that already contain a "properties" key are
// left untouched. With apply set to false it only reports what it would do.
func backfillProperties(
	ctx context.Context,
	pool *pgxpool.Pool,
	apply bool,
	logger *slog.Logger,
) (backfillStats, error) {
	stats := backfillStats{}

	rows, err := pool.Query(ctx, `SELECT path, metadata FROM calendars ORDER BY path;`)
	if err != nil {
		return stats, fmt.Errorf("could not list calendar metadata: %w", err)
	}

	var legacy []legacyCalendar

	for rows.Next() {
		var (
			path string
			raw  []byte
		)

		if err := rows.Scan(&path, &raw); err != nil {
			rows.Close()

			return stats, fmt.Errorf("could not scan calendar metadata: %w", err)
		}

		stats.Scanned++

		current, properties, err := decodeCalendarMetadata(raw)
		if err != nil {
			rows.Close()

			return stats, fmt.Errorf("%w: calendar %q: %w", errInvalidMetadata, path, err)
		}

		if current {
			stats.Current++

			continue
		}

		stats.Legacy++

		legacy = append(legacy, legacyCalendar{Path: path, Properties: properties})
	}

	if err := rows.Err(); err != nil {
		rows.Close()

		return stats, fmt.Errorf("could not read all calendar metadata: %w", err)
	}

	rows.Close()

	if !apply {
		logger.Info(
			"scanned calendar metadata",
			"scanned", stats.Scanned,
			"current", stats.Current,
			"legacy", stats.Legacy,
		)

		return stats, nil
	}

	if err := writeBackfill(ctx, pool, legacy, logger); err != nil {
		return stats, err
	}

	stats.Converted = len(legacy)

	if err := verifyBackfill(ctx, pool); err != nil {
		return stats, err
	}

	logger.Info(
		"backfilled calendar metadata",
		"scanned", stats.Scanned,
		"current", stats.Current,
		"converted", stats.Converted,
	)

	return stats, nil
}

// decodeCalendarMetadata reports whether a row already uses the property map
// format. For old rows it returns the converted properties.
func decodeCalendarMetadata(raw []byte) (bool, store.CalendarProperties, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return false, nil, err
	}

	if _, ok := fields["properties"]; ok {
		return true, nil, nil
	}

	var legacy legacyCalendarMetadata
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return false, nil, err
	}

	properties, err := legacyCalendarProperties(legacy)
	if err != nil {
		return false, nil, err
	}

	// Some old rows also contain raw Radicale property keys as top-level
	// fields, for example "ICAL:calendar-order". Convert them the same way as
	// keys read directly from Radicale.
	for key, rawValue := range fields {
		if knownLegacyField(key) {
			continue
		}

		var value string
		if err := json.Unmarshal(rawValue, &value); err != nil {
			return false, nil, fmt.Errorf("property %q is not a string: %w", key, err)
		}

		name, err := parsePropertyKey(key)
		if err != nil {
			return false, nil, err
		}

		if err := setRadicaleProperty(properties, name, value); err != nil {
			return false, nil, err
		}
	}

	return false, properties.Values(), nil
}

// knownLegacyField reports whether a top-level metadata key belongs to the old
// typed metadata structure.
func knownLegacyField(key string) bool {
	switch key {
	case "name", "description", "supported-component-set", "max-resource-size", "color", "tag", "dead-properties":
		return true
	default:
		return false
	}
}

// legacyProperties converts the old typed metadata fields into full XML
// property values.
func legacyProperties(legacy legacyCalendarMetadata) (store.CalendarProperties, error) {
	properties, err := legacyCalendarProperties(legacy)
	if err != nil {
		return nil, err
	}

	return properties.Values(), nil
}

// legacyCalendarProperties converts the old typed metadata fields into a
// property map.
func legacyCalendarProperties(legacy legacyCalendarMetadata) (*caldav.CalendarProperties, error) {
	properties := caldav.NewCalendarProperties(nil)

	if legacy.Name != "" {
		if err := properties.SetDisplayName(legacy.Name); err != nil {
			return nil, err
		}
	}

	if legacy.Description != "" {
		if err := properties.SetDescription(legacy.Description); err != nil {
			return nil, err
		}
	}

	if len(legacy.SupportedComponentSet) > 0 {
		if err := properties.SetSupportedComponentSet(legacy.SupportedComponentSet); err != nil {
			return nil, err
		}
	}

	if legacy.MaxResourceSize > 0 {
		if err := properties.SetMaxResourceSize(legacy.MaxResourceSize); err != nil {
			return nil, err
		}
	}

	if legacy.Color != "" {
		if err := properties.SetColor(legacy.Color); err != nil {
			return nil, err
		}
	}

	// Dead properties were already stored as full XML values, so they are
	// copied unchanged.
	for _, property := range legacy.DeadProperties {
		properties.Set(property.Name, property.Value)
	}

	return &properties, nil
}

// writeBackfill stores the converted metadata for every legacy row in one
// transaction.
func writeBackfill(
	ctx context.Context,
	pool *pgxpool.Pool,
	legacy []legacyCalendar,
	logger *slog.Logger,
) error {
	if len(legacy) == 0 {
		return nil
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("could not begin metadata backfill transaction: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }()

	for _, calendar := range legacy {
		encoded, err := encodeCalendarMetadata(calendar.Properties)
		if err != nil {
			return fmt.Errorf("calendar %q: %w", calendar.Path, err)
		}

		_, err = tx.Exec(ctx, `UPDATE calendars SET metadata = $2 WHERE path = $1;`, calendar.Path, encoded)
		if err != nil {
			return fmt.Errorf("could not update calendar %q metadata: %w", calendar.Path, err)
		}

		logger.Debug("converted calendar metadata", "path", calendar.Path)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("could not commit metadata backfill transaction: %w", err)
	}

	return nil
}

// encodeCalendarMetadata marshals properties in the calendar store format and
// checks that the same code path can read the result back.
func encodeCalendarMetadata(properties store.CalendarProperties) ([]byte, error) {
	encoded, err := json.Marshal(store.CalendarMetadata{Properties: properties})
	if err != nil {
		return nil, fmt.Errorf("could not marshal calendar metadata: %w", err)
	}

	var decoded store.CalendarMetadata
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return nil, fmt.Errorf("could not decode encoded calendar metadata: %w", err)
	}

	if !maps.Equal(properties, decoded.Properties) {
		return nil, fmt.Errorf("%w: encoded metadata does not round-trip", errInvalidMetadata)
	}

	return encoded, nil
}

// verifyBackfill confirms that no calendar row is left in the old format.
func verifyBackfill(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, `SELECT path, metadata FROM calendars;`)
	if err != nil {
		return fmt.Errorf("could not verify calendar metadata: %w", err)
	}

	defer rows.Close()

	legacy := 0

	for rows.Next() {
		var (
			path string
			raw  []byte
		)

		if err := rows.Scan(&path, &raw); err != nil {
			return fmt.Errorf("could not scan calendar metadata during verification: %w", err)
		}

		current, _, err := decodeCalendarMetadata(raw)
		if err != nil {
			return fmt.Errorf("%w: calendar %q: %w", errVerificationFailed, path, err)
		}

		if !current {
			legacy++
		}
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("could not read all calendar metadata during verification: %w", err)
	}

	if legacy > 0 {
		return fmt.Errorf("%w: %d calendar(s) still use the old metadata format", errBackfillIncomplete, legacy)
	}

	return nil
}
