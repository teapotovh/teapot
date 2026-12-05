//nolint:paralleltest // the live tests share one database.
package integration

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"
	"uuid"

	postgres "github.com/fergusstrange/embedded-postgres/v2"
	"github.com/fergusstrange/embedded-postgres/v2/eptest"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/s3cache"
	"github.com/teapotovh/teapot/service/calendar/store"
)

var errBlobNotFound = errors.New("blob not found")

type memBlob struct {
	data map[string][]byte
}

// Ensure *memBlob implements s3cache.Blob.
var _ s3cache.Blob = (*memBlob)(nil)

func newMemBlob() *memBlob {
	return &memBlob{data: map[string][]byte{}}
}

type memWriter struct {
	blob   *memBlob
	key    string
	data   []byte
	hash   s3cache.Hash
	done   bool
	closed bool
}

func (b *memBlob) Put(_ context.Context, key string) (s3cache.Writer, error) {
	return &memWriter{blob: b, key: key}, nil
}

// WriteAt implements s3cache.Writer.
func (w *memWriter) WriteAt(p []byte, off int64) (int, error) {
	if end := off + int64(len(p)); end > int64(len(w.data)) {
		data := make([]byte, end)
		copy(data, w.data)
		w.data = data
	}

	copy(w.data[off:], p)

	return len(p), nil
}

// Close implements s3cache.Writer.
func (w *memWriter) Close() error {
	w.hash = s3cache.HashBytes(w.data)
	w.done = true
	w.blob.data[w.key] = w.data

	return nil
}

// Hash implements s3cache.Writer.
func (w *memWriter) Hash() (s3cache.Hash, bool) {
	return w.hash, w.done
}

// Abort implements s3cache.Writer.
func (w *memWriter) Abort() error {
	w.closed = true

	return nil
}

func (b *memBlob) Get(_ context.Context, key string, _ s3cache.Hash) (io.ReadSeekCloser, s3cache.Hash, error) {
	data, ok := b.data[key]
	if !ok {
		return nil, s3cache.ZeroHash, errBlobNotFound
	}

	return &seekCloser{Reader: bytes.NewReader(data)}, s3cache.HashBytes(data), nil
}

func (b *memBlob) Remove(_ context.Context, key string) error {
	delete(b.data, key)
	return nil
}

func (b *memBlob) reset() {
	b.data = map[string][]byte{}
}

type seekCloser struct {
	*bytes.Reader
}

func (s *seekCloser) Close() error {
	return nil
}

var (
	testPSQLURL string
	testOnline  *store.Online
	testBlob    *memBlob
	errTestPSQL error
)

func TestMain(m *testing.M) {
	code := eptest.Run(m, func(pg *postgres.EmbeddedPostgres) {
		testPSQLURL = pg.ConnectionURL()
		logger := slog.New(slog.DiscardHandler)

		pool, err := store.NewPSQLPool(context.Background(), testPSQLURL, logger)
		if err != nil {
			errTestPSQL = err

			return
		}

		testBlob = newMemBlob()

		testOnline, errTestPSQL = store.NewOnline(pool, testBlob, logger)
		if errTestPSQL != nil {
			pool.Close()
		}
	})
	os.Exit(code)
}

func newIntegrationOnline(t *testing.T) (*store.Online, *memBlob) {
	t.Helper()

	require.NoError(t, errTestPSQL)
	require.NotNil(t, testOnline)

	testBlob.reset()

	conn := testPostgresConn(t)

	if _, err := conn.Exec(t.Context(), "TRUNCATE calendars, object_refs"); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}

	return testOnline, testBlob
}

func testPostgresConn(t *testing.T) *pgx.Conn {
	t.Helper()

	conn, err := pgx.Connect(t.Context(), testPSQLURL)
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, conn.Close(context.Background()))
	})

	return conn
}

func testCalendar(path store.Path) store.Calendar {
	return store.Calendar{
		Path: path,
		Metadata: store.CalendarMetadata{
			Properties: store.CalendarProperties{
				{Space: "DAV:", Local: "displayname"}:                                   `<displayname xmlns="DAV:">Test calendar</displayname>`,
				{Space: "urn:ietf:params:xml:ns:caldav", Local: "calendar-description"}: `<calendar-description xmlns="urn:ietf:params:xml:ns:caldav">A calendar used in tests</calendar-description>`,
				{Space: "urn:ietf:params:xml:ns:caldav", Local: "supported-calendar-component-set"}: `<supported-calendar-component-set xmlns="urn:ietf:params:xml:ns:caldav">` +
					`<comp name="VEVENT"></comp><comp name="VTODO"></comp></supported-calendar-component-set>`,
				{Space: "urn:ietf:params:xml:ns:caldav", Local: "max-resource-size"}: `<max-resource-size xmlns="urn:ietf:params:xml:ns:caldav">1024</max-resource-size>`,
				{Space: "http://apple.com/ns/ical/", Local: "calendar-color"}:        `<calendar-color xmlns="http://apple.com/ns/ical/">#ff0000</calendar-color>`,
				{Space: "DAV:", Local: "details"}:                                    "<details xmlns=\"DAV:\">My Name</details>",
			},
		},
	}
}

func putCalendar(t *testing.T, o *store.Online, calendar store.Calendar) bool {
	t.Helper()

	created, err := o.PutCalendar(t.Context(), calendar)
	require.NoError(t, err)

	return created
}

func TestOnlineIntegrationCalendarJSONRoundTrip(t *testing.T) {
	o, _ := newIntegrationOnline(t)
	calendar := testCalendar("/user/calendars/test")

	assert.True(t, putCalendar(t, o, calendar))

	got, err := o.GetCalendar(t.Context(), calendar.Path)
	require.NoError(t, err)
	assert.Equal(t, calendar, *got)
}

func TestOnlineIntegrationCalendarNotFound(t *testing.T) {
	o, _ := newIntegrationOnline(t)

	_, err := o.GetCalendar(t.Context(), "/user/calendars/missing")
	require.ErrorIs(t, err, store.ErrCalendarNotFound)
}

func TestOnlineIntegrationCalendarPrefixOrdering(t *testing.T) {
	o, _ := newIntegrationOnline(t)

	calendars := []store.Calendar{
		testCalendar("/user/calendars/b"),
		testCalendar("/user/calendars/a/event"),
		testCalendar("/other"),
		testCalendar("/user/calendars/a"),
	}

	for _, calendar := range calendars {
		putCalendar(t, o, calendar)
	}

	got, err := o.ListCalendars(t.Context(), "")
	require.NoError(t, err)
	require.Len(t, got, len(calendars))

	assert.Equal(t, store.Path("/other"), got[0].Path)
	assert.Equal(t, store.Path("/user/calendars/a"), got[1].Path)
	assert.Equal(t, store.Path("/user/calendars/a/event"), got[2].Path)
	assert.Equal(t, store.Path("/user/calendars/b"), got[3].Path)

	got, err = o.ListCalendars(t.Context(), "/user/calendars/a")
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, store.Path("/user/calendars/a"), got[0].Path)
	assert.Equal(t, store.Path("/user/calendars/a/event"), got[1].Path)
}

func TestOnlineIntegrationCalendarUpdate(t *testing.T) {
	o, _ := newIntegrationOnline(t)
	calendar := testCalendar("/user/calendars/test")

	assert.True(t, putCalendar(t, o, calendar))

	calendar.Metadata.Properties[displayNameProperty] = `<displayname xmlns="DAV:">Updated calendar</displayname>`
	assert.False(t, putCalendar(t, o, calendar))

	got, err := o.GetCalendar(t.Context(), calendar.Path)
	require.NoError(t, err)
	assert.Equal(t, "Updated calendar", displayName(got.Metadata.Properties))
}

var displayNameProperty = xml.Name{Space: "DAV:", Local: "displayname"}

func displayName(properties store.CalendarProperties) string {
	value := properties[displayNameProperty]
	raw := struct {
		Name string `xml:",chardata"`
	}{}

	if err := xml.Unmarshal([]byte(value), &raw); err != nil {
		return ""
	}

	return raw.Name
}

func TestOnlineIntegrationCalendarCommitRollback(t *testing.T) {
	o, _ := newIntegrationOnline(t)
	committed := testCalendar("/user/calendars/commit")
	discarded := testCalendar("/user/calendars/rollback")

	tx, err := o.Begin(t.Context())
	require.NoError(t, err)
	require.NoError(t, tx.StoreCalendar(t.Context(), committed))
	require.NoError(t, tx.Commit(t.Context()))

	_, err = o.GetCalendar(t.Context(), committed.Path)
	require.NoError(t, err)

	tx, err = o.Begin(t.Context())
	require.NoError(t, err)
	require.NoError(t, tx.StoreCalendar(t.Context(), discarded))
	require.NoError(t, tx.Rollback(t.Context()))

	_, err = o.GetCalendar(t.Context(), discarded.Path)
	require.ErrorIs(t, err, store.ErrCalendarNotFound)
}

func TestOnlineIntegrationGetCalendarObject(t *testing.T) {
	o, _ := newIntegrationOnline(t)
	object := store.Object{
		Path:    "/user/calendars/test/event.ics",
		ModTime: time.Date(2026, time.January, 15, 10, 30, 0, 0, time.UTC),
		Data:    []byte("calendar object"),
	}

	created, err := o.PutCalendarObject(t.Context(), object)
	require.NoError(t, err)
	assert.True(t, created)

	got, err := o.GetCalendarObject(t.Context(), object.Path)
	require.NoError(t, err)
	assert.Equal(t, object.Path, got.Path)
	assert.Equal(t, object.ModTime, got.ModTime.UTC())
	assert.Equal(t, object.Data, got.Data)
	assert.Equal(t, s3cache.HashBytes(object.Data).String(), got.ETag)
}

func TestOnlineIntegrationGetCalendarObjectNotFound(t *testing.T) {
	o, _ := newIntegrationOnline(t)

	_, err := o.GetCalendarObject(t.Context(), "/user/calendars/test/missing.ics")
	require.ErrorIs(t, err, store.ErrCalendarObjectNotFound)
}

func TestOnlineIntegrationListCalendarObjects(t *testing.T) {
	o, _ := newIntegrationOnline(t)
	objects := []store.Object{
		{
			Path:    "/user/calendars/test/b.ics",
			ModTime: time.Date(2026, time.January, 15, 10, 30, 0, 0, time.UTC),
			Data:    []byte("event b"),
		},
		{
			Path:    "/user/calendars/test/a.ics",
			ModTime: time.Date(2026, time.January, 15, 11, 30, 0, 0, time.UTC),
			Data:    []byte("event a"),
		},
		{
			Path:    "/user/calendars/other/c.ics",
			ModTime: time.Date(2026, time.January, 15, 12, 30, 0, 0, time.UTC),
			Data:    []byte("event c"),
		},
	}

	for _, object := range objects {
		created, err := o.PutCalendarObject(t.Context(), object)
		require.NoError(t, err)
		assert.True(t, created)
	}

	got, err := o.ListCalendarObjects(t.Context(), "/user/calendars/test")
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, store.Path("/user/calendars/test/a.ics"), got[0].Path)
	assert.Equal(t, []byte("event a"), got[0].Data)
	assert.Equal(t, store.Path("/user/calendars/test/b.ics"), got[1].Path)
	assert.Equal(t, []byte("event b"), got[1].Data)
}

func TestOnlineIntegrationListCalendarObjectsAll(t *testing.T) {
	o, _ := newIntegrationOnline(t)
	objects := []store.Object{
		{
			Path:    "/user/calendars/test/b.ics",
			ModTime: time.Date(2026, time.January, 15, 10, 30, 0, 0, time.UTC),
			Data:    []byte("event b"),
		},
		{
			Path:    "/user/calendars/test/a.ics",
			ModTime: time.Date(2026, time.January, 15, 11, 30, 0, 0, time.UTC),
			Data:    []byte("event a"),
		},
		{
			Path:    "/user/calendars/other/c.ics",
			ModTime: time.Date(2026, time.January, 15, 12, 30, 0, 0, time.UTC),
			Data:    []byte("event c"),
		},
	}

	for _, object := range objects {
		created, err := o.PutCalendarObject(t.Context(), object)
		require.NoError(t, err)
		assert.True(t, created)
	}

	got, err := o.ListCalendarObjects(t.Context(), "")
	require.NoError(t, err)
	require.Len(t, got, 3)
	assert.Equal(t, store.Path("/user/calendars/other/c.ics"), got[0].Path)
	assert.Equal(t, []byte("event c"), got[0].Data)
	assert.Equal(t, store.Path("/user/calendars/test/a.ics"), got[1].Path)
	assert.Equal(t, []byte("event a"), got[1].Data)
	assert.Equal(t, store.Path("/user/calendars/test/b.ics"), got[2].Path)
	assert.Equal(t, []byte("event b"), got[2].Data)
}

func TestOnlineIntegrationPutCalendarObjectUpdate(t *testing.T) {
	o, blob := newIntegrationOnline(t)
	conn := testPostgresConn(t)
	path := store.Path("/user/calendars/test/event.ics")
	modTime := time.Date(2026, time.January, 15, 10, 30, 0, 0, time.UTC)

	created, err := o.PutCalendarObject(t.Context(), store.Object{
		Path:    path,
		ModTime: modTime,
		Data:    []byte("first event"),
	})
	require.NoError(t, err)
	assert.True(t, created)

	before := readObjectRef(t, conn, path)
	require.Len(t, blob.data, 1)
	assert.Contains(t, blob.data, before.Ref.String())
	assert.Equal(t, []byte("first event"), blob.data[before.Ref.String()])

	updatedModTime := modTime.Add(time.Hour)
	created, err = o.PutCalendarObject(t.Context(), store.Object{
		Path:    path,
		ModTime: updatedModTime,
		Data:    []byte("second event"),
	})
	require.NoError(t, err)
	assert.False(t, created)

	after := readObjectRef(t, conn, path)
	assert.Equal(t, before.Ref, after.Ref)
	assert.Equal(t, updatedModTime, after.ModTime.UTC())
	assert.Equal(t, s3cache.HashBytes([]byte("second event")).String(), after.ETag.String())
	require.Len(t, blob.data, 1)
	assert.Contains(t, blob.data, after.Ref.String())
	assert.Equal(t, []byte("second event"), blob.data[after.Ref.String()])
}

func TestOnlineIntegrationObjectRefLifecycle(t *testing.T) {
	o, _ := newIntegrationOnline(t)
	conn := testPostgresConn(t)
	path := store.Path("/user/calendars/test/event.ics")
	modTime := time.Date(2026, time.January, 15, 10, 30, 0, 0, time.UTC)
	ref := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	tx, err := o.Begin(t.Context())
	require.NoError(t, err)
	require.NoError(t, tx.StoreObjectRef(t.Context(), store.ObjectRef{
		Path:    path,
		ModTime: modTime,
		Ref:     ref,
		ETag:    "etag",
	}))
	require.NoError(t, tx.Commit(t.Context()))

	got := readObjectRef(t, conn, path)
	assert.Equal(t, modTime, got.ModTime.UTC())
	assert.Equal(t, ref, got.Ref)
	assert.Equal(t, "etag", got.ETag.String())

	updatedModTime := modTime.Add(time.Hour)
	tx, err = o.Begin(t.Context())
	require.NoError(t, err)
	require.NoError(t, tx.StoreObjectRef(t.Context(), store.ObjectRef{
		Path:    path,
		ModTime: updatedModTime,
		Ref:     ref,
		ETag:    "updated-etag",
	}))
	require.NoError(t, tx.Commit(t.Context()))

	got = readObjectRef(t, conn, path)
	assert.Equal(t, updatedModTime, got.ModTime.UTC())
	assert.Equal(t, "updated-etag", got.ETag.String())

	tx, err = o.Begin(t.Context())
	require.NoError(t, err)
	require.NoError(t, tx.DeleteObjectRef(t.Context(), path))
	require.NoError(t, tx.Commit(t.Context()))

	var count int
	require.NoError(t, conn.QueryRow(t.Context(), "SELECT COUNT(*) FROM object_refs").Scan(&count))
	assert.Zero(t, count)
}

func TestOnlineIntegrationObjectRefRollback(t *testing.T) {
	o, _ := newIntegrationOnline(t)
	conn := testPostgresConn(t)
	path := store.Path("/user/calendars/test/event.ics")

	tx, err := o.Begin(t.Context())
	require.NoError(t, err)
	require.NoError(t, tx.StoreObjectRef(t.Context(), store.ObjectRef{
		Path:    path,
		ModTime: time.Date(2026, time.January, 15, 10, 30, 0, 0, time.UTC),
		Ref:     uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		ETag:    "etag",
	}))
	require.NoError(t, tx.Rollback(t.Context()))

	var count int
	require.NoError(t, conn.QueryRow(t.Context(), "SELECT COUNT(*) FROM object_refs").Scan(&count))
	assert.Zero(t, count)
}

func TestOnlineIntegrationObjectRefPrefixOrdering(t *testing.T) {
	o, _ := newIntegrationOnline(t)
	conn := testPostgresConn(t)
	paths := []store.Path{
		"/user/calendars/test/b.ics",
		"/user/calendars/test/a.ics",
		"/user/calendars/other/c.ics",
	}

	tx, err := o.Begin(t.Context())
	require.NoError(t, err)

	for i, path := range paths {
		require.NoError(t, tx.StoreObjectRef(t.Context(), store.ObjectRef{
			Path:    path,
			ModTime: time.Date(2026, time.January, 15+i, 10, 30, 0, 0, time.UTC),
			Ref:     uuid.New(),
			ETag:    "etag",
		}))
	}

	require.NoError(t, tx.Commit(t.Context()))

	rows, err := conn.Query(t.Context(), "SELECT path FROM object_refs ORDER BY path")
	require.NoError(t, err)

	defer rows.Close()

	var got []store.Path

	for rows.Next() {
		var path string
		require.NoError(t, rows.Scan(&path))
		got = append(got, store.Path(path))
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, []store.Path{
		"/user/calendars/other/c.ics",
		"/user/calendars/test/a.ics",
		"/user/calendars/test/b.ics",
	}, got)
}

func TestOnlineIntegrationPathCollation(t *testing.T) {
	newIntegrationOnline(t)
	conn := testPostgresConn(t)

	for _, table := range []string{"calendars", "object_refs"} {
		var collation string

		err := conn.QueryRow(
			t.Context(),
			`SELECT c.collname
			FROM pg_attribute a
			JOIN pg_collation c ON c.oid = a.attcollation
			WHERE a.attrelid = $1::regclass
				AND a.attname = 'path';`,
			table,
		).Scan(&collation)
		require.NoError(t, err)
		assert.Equal(t, "C", collation)
	}
}

func readObjectRef(t *testing.T, conn *pgx.Conn, path store.Path) store.ObjectRef {
	t.Helper()

	var (
		ref   store.ObjectRef
		refID pgtype.UUID
	)

	err := conn.QueryRow(
		t.Context(),
		"SELECT path, mod_time, ref, etag FROM object_refs WHERE path = $1",
		path.String(),
	).Scan(&ref.Path, &ref.ModTime, &refID, &ref.ETag)
	require.NoError(t, err)

	ref.Ref = uuid.UUID(refID.Bytes)

	return ref
}
