//nolint:paralleltest // the test starts one embedded PostgreSQL instance.
package main

import (
	"encoding/json"
	"log/slog"
	"os"
	"testing"

	postgres "github.com/fergusstrange/embedded-postgres/v2"
	"github.com/fergusstrange/embedded-postgres/v2/eptest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/webdav/caldav"
	"github.com/teapotovh/teapot/service/calendar/store"
)

var testPSQLURL string

func TestMain(m *testing.M) {
	code := eptest.Run(m, func(pg *postgres.EmbeddedPostgres) {
		testPSQLURL = pg.ConnectionURL()
	})

	os.Exit(code)
}

func TestBackfillIntegration(t *testing.T) {
	ctx := t.Context()
	logger := slog.New(slog.DiscardHandler)

	pool, err := store.NewPSQLPool(ctx, testPSQLURL, logger)
	require.NoError(t, err)

	t.Cleanup(pool.Close)

	_, err = pool.Exec(ctx, `TRUNCATE calendars, object_refs;`)
	require.NoError(t, err)

	legacyPath := "/luca/calendars/legacy"
	minimalPath := "/luca/calendars/minimal"
	currentPath := "/luca/calendars/current"

	currentProperties := caldav.NewCalendarProperties(nil)
	require.NoError(t, currentProperties.SetDisplayName("Current"))
	currentMetadata, err := json.Marshal(store.CalendarMetadata{Properties: currentProperties.Values()})
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO calendars (path, metadata)
		VALUES ($1, $2), ($3, $4), ($5, $6);
	`, legacyPath, []byte(legacyMetadataJSON),
		minimalPath, []byte(`{"name": "Minimal"}`),
		currentPath, currentMetadata,
	)
	require.NoError(t, err)

	dryRun, err := backfillProperties(ctx, pool, false, logger)
	require.NoError(t, err)
	require.Equal(t, backfillStats{Scanned: 3, Current: 1, Legacy: 2}, dryRun)

	applied, err := backfillProperties(ctx, pool, true, logger)
	require.NoError(t, err)
	require.Equal(t, backfillStats{Scanned: 3, Current: 1, Legacy: 2, Converted: 2}, applied)

	online, err := store.NewOnline(pool, nil, logger)
	require.NoError(t, err)

	legacy, err := online.GetCalendar(ctx, store.Path(legacyPath))
	require.NoError(t, err)

	properties := caldav.NewCalendarProperties(legacy.Metadata.Properties)
	assert.Equal(t, "Personal", properties.DisplayName())
	assert.Equal(t, "My calendar", properties.Description())
	assert.Equal(t, "#15296cff", properties.Color())

	components, err := properties.SupportedComponentSet()
	require.NoError(t, err)
	assert.Equal(t, []string{"VEVENT", "VTODO"}, components)

	size, err := properties.MaxResourceSize()
	require.NoError(t, err)
	assert.Equal(t, int64(1048576), size)

	minimal, err := online.GetCalendar(ctx, store.Path(minimalPath))
	require.NoError(t, err)
	assert.Equal(t, "Minimal", caldav.NewCalendarProperties(minimal.Metadata.Properties).DisplayName())

	current, err := online.GetCalendar(ctx, store.Path(currentPath))
	require.NoError(t, err)
	assert.Equal(t, currentProperties.Values(), current.Metadata.Properties)

	// A second run must not change anything.
	again, err := backfillProperties(ctx, pool, true, logger)
	require.NoError(t, err)
	require.Equal(t, backfillStats{Scanned: 3, Current: 3}, again)
}
