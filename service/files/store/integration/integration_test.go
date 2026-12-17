//nolint:paralleltest // the integration tests share one database.
package integration

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	postgres "github.com/fergusstrange/embedded-postgres/v2"
	"github.com/fergusstrange/embedded-postgres/v2/eptest"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/s3"
	"github.com/teapotovh/teapot/service/files/store"
)

type memBlob struct {
	data map[string][]byte
}

func newMemBlob() *memBlob {
	return &memBlob{data: map[string][]byte{}}
}

// Ensure *memBlob implements store.Blob.
var _ store.Blob = (*memBlob)(nil)

type memWriter struct {
	blob   *memBlob
	key    string
	data   []byte
	hash   s3.Hash
	done   bool
	closed bool
}

func (b *memBlob) Put(_ context.Context, key string) (s3.Upload, error) {
	return &memWriter{blob: b, key: key}, nil
}

// WriteAt implements s3.Upload.
func (w *memWriter) WriteAt(p []byte, off int64) (int, error) {
	if end := off + int64(len(p)); end > int64(len(w.data)) {
		data := make([]byte, end)
		copy(data, w.data)
		w.data = data
	}

	copy(w.data[off:], p)

	return len(p), nil
}

// Close implements s3.Upload.
func (w *memWriter) Close() error {
	w.hash = s3.HashBytes(w.data)
	w.done = true
	w.blob.data[w.key] = w.data

	return nil
}

// Hash implements s3.Upload.
func (w *memWriter) Hash() (s3.Hash, bool) {
	return w.hash, w.done
}

// Abort implements s3.Upload.
func (w *memWriter) Abort() error {
	w.closed = true

	return nil
}

func (b *memBlob) Get(_ context.Context, key string, _ s3.Hash) (io.ReadSeekCloser, s3.Hash, error) {
	data, ok := b.data[key]
	if !ok {
		return nil, s3.ZeroHash, os.ErrNotExist
	}

	return &readSeekCloser{Reader: bytes.NewReader(data)}, s3.HashBytes(data), nil
}

func (b *memBlob) Remove(_ context.Context, key string) error {
	delete(b.data, key)

	return nil
}

type readSeekCloser struct {
	*bytes.Reader
}

func (r *readSeekCloser) Close() error {
	return nil
}

var (
	testPSQLURL string
	errTestPSQL error
)

func TestMain(m *testing.M) {
	code := eptest.Run(m, func(pg *postgres.EmbeddedPostgres) {
		testPSQLURL = pg.ConnectionURL()

		errTestPSQL = store.Migrate(
			context.Background(),
			testPSQLURL,
			slog.New(slog.DiscardHandler),
		)
	})
	os.Exit(code)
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

func truncate(t *testing.T) {
	t.Helper()

	conn := testPostgresConn(t)

	_, err := conn.Exec(t.Context(), "TRUNCATE inodes")
	require.NoError(t, err)

	_, err = conn.Exec(t.Context(), "TRUNCATE revisions")
	require.NoError(t, err)
}

func newIntegrationDB(t *testing.T, quota int64) *store.PSQL {
	t.Helper()

	require.NoError(t, errTestPSQL)

	truncate(t)

	db, err := store.NewPSQLDB(t.Context(), testPSQLURL, quota)
	require.NoError(t, err)

	t.Cleanup(db.Close)

	return db
}

func newIntegrationStore(t *testing.T, quota int64) *store.Store {
	t.Helper()

	require.NoError(t, errTestPSQL)

	truncate(t)

	db, err := store.NewPSQLDB(t.Context(), testPSQLURL, quota)
	require.NoError(t, err)

	logger := slog.New(slog.DiscardHandler)

	st, err := store.NewStore(db, newMemBlob())
	if err != nil {
		db.Close()
	}

	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(testReady, 1)
	errs := make(chan error, 1)

	runner := run.NewRun(run.RunConfig{Timeout: 10 * time.Second}, logger)
	runner.Add("store", st, nil)
	runner.Add("ready", ready, nil)

	go func() {
		errs <- runner.Run(ctx)
	}()

	select {
	case <-ready:
	case err := <-errs:
		cancel()
		t.Fatalf("Run: %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("store did not become ready")
	}

	t.Cleanup(func() {
		cancel()

		select {
		case err := <-errs:
			if err != nil {
				t.Errorf("Run returned an error: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("store did not stop")
		}
	})

	return st
}

type testReady chan struct{}

func (r testReady) Run(step run.Step) error {
	select {
	case r <- struct{}{}:
	default:
	}

	step.Notify()

	<-step.Context().Done()

	return nil
}

func TestPSQLIntegrationResolve(t *testing.T) {
	db := newIntegrationDB(t, 0)
	uid := int64(1000)

	root, err := db.Resolve(t.Context(), uid, "/")
	require.NoError(t, err)
	assert.EqualValues(t, store.RootNodeID, root.NodeID)
	assert.Zero(t, root.Revision)

	_, err = db.Resolve(t.Context(), uid, "/a")
	require.ErrorIs(t, err, store.ErrNotFound)

	_, err = db.Resolve(t.Context(), uid, "relative")
	require.ErrorIs(t, err, store.ErrInvalidPath)

	require.ErrorIs(t, db.Mkdir(t.Context(), uid, "/a/b", false), store.ErrParentNotFound)
	require.NoError(t, db.Mkdir(t.Context(), uid, "/a/b", true))
	_, err = db.Put(t.Context(), uid, "/a/b/c", "", "", 0)
	require.NoError(t, err)

	a, err := db.Resolve(t.Context(), uid, "/a")
	require.NoError(t, err)
	b, err := db.Resolve(t.Context(), uid, "/a/b")
	require.NoError(t, err)
	c, err := db.Resolve(t.Context(), uid, "/a/b/c")
	require.NoError(t, err)

	assert.Equal(t, a.NodeID, b.ParentID)
	assert.Equal(t, b.NodeID, c.ParentID)
	assert.Equal(t, "c", c.Name)

	root, err = db.Resolve(t.Context(), uid, "/")
	require.NoError(t, err)
	assert.EqualValues(t, store.RootNodeID, root.NodeID)

	_, err = db.Resolve(t.Context(), uid, "/a/missing")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestPSQLIntegrationList(t *testing.T) {
	db := newIntegrationDB(t, 0)
	uid := int64(1001)

	for _, name := range []string{"c", "a", "b"} {
		_, err := db.Put(t.Context(), uid, "/"+name, "", "", 0)
		require.NoError(t, err)
	}

	root, err := db.Resolve(t.Context(), uid, "/")
	require.NoError(t, err)

	page, err := db.List(t.Context(), uid, root.NodeID, "", 2)
	require.NoError(t, err)
	require.Len(t, page, 2)
	assert.Equal(t, "a", page[0].Name)
	assert.Equal(t, "b", page[1].Name)

	page, err = db.List(t.Context(), uid, root.NodeID, "b", 2)
	require.NoError(t, err)
	require.Len(t, page, 1)
	assert.Equal(t, "c", page[0].Name)

	page, err = db.List(t.Context(), uid, root.NodeID, "c", 2)
	require.NoError(t, err)
	assert.Empty(t, page)
}

func TestPSQLIntegrationQuota(t *testing.T) {
	db := newIntegrationDB(t, 10)
	uid := int64(1002)
	ctx := t.Context()

	require.NoError(t, db.Mkdir(ctx, uid, "/a", false))
	_, err := db.Put(ctx, uid, "/a/f", "", "", 6)
	require.NoError(t, err)

	_, err = db.Put(ctx, uid, "/a/g", "", "", 5)
	require.ErrorIs(t, err, store.ErrQuotaExceeded)

	_, err = db.Resolve(ctx, uid, "/a/g")
	require.ErrorIs(t, err, store.ErrNotFound)

	_, err = db.Put(ctx, uid, "/a/f", "", "", 10)
	require.NoError(t, err)

	_, err = db.Put(ctx, uid, "/a/g", "", "", 1)
	require.ErrorIs(t, err, store.ErrQuotaExceeded)

	require.NoError(t, db.Delete(ctx, uid, "/a/f"))
	_, err = db.Put(ctx, uid, "/a/g", "", "", 10)
	require.NoError(t, err)
}

func TestPSQLIntegrationUniqueChild(t *testing.T) {
	db := newIntegrationDB(t, 0)
	uid := int64(1005)
	ctx := t.Context()

	require.NoError(t, db.Mkdir(ctx, uid, "/a", false))
	require.ErrorIs(t, db.Mkdir(ctx, uid, "/a", false), store.ErrAlreadyExists)

	_, err := db.Put(ctx, uid, "/a/f", "", "", 1)
	require.NoError(t, err)
	first, err := db.Resolve(ctx, uid, "/a/f")
	require.NoError(t, err)

	_, err = db.Put(ctx, uid, "/a/f", "", "", 2)
	require.NoError(t, err)
	second, err := db.Resolve(ctx, uid, "/a/f")
	require.NoError(t, err)

	assert.Equal(t, first.NodeID, second.NodeID)
	assert.EqualValues(t, 2, second.Size)

	require.NoError(t, db.Mkdir(ctx, uid, "/a/b", false))
	_, err = db.Put(ctx, uid, "/a/b", "", "", 1)
	require.ErrorIs(t, err, store.ErrIsDirectory)
}

func TestPSQLIntegrationConcurrentWrites(t *testing.T) {
	db := newIntegrationDB(t, 0)
	uid := int64(1006)
	ctx := t.Context()

	const workers = 8

	var wg sync.WaitGroup

	errs := make(chan error, workers*2)

	for i := range workers {
		wg.Go(func() {
			errs <- db.Mkdir(ctx, uid, fmt.Sprintf("/dir%d", i), false)

			_, err := db.Put(ctx, uid, fmt.Sprintf("/dir%d/file", i), "", "", 1)
			errs <- err
		})
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}

	for i := range workers {
		_, err := db.Resolve(ctx, uid, fmt.Sprintf("/dir%d/file", i))
		require.NoError(t, err)
	}

	errs = make(chan error, workers)

	for range workers {
		wg.Go(func() {
			errs <- db.Mkdir(ctx, uid, "/same", false)
		})
	}

	wg.Wait()
	close(errs)

	created := 0

	for err := range errs {
		switch {
		case err == nil:
			created++
		case !errors.Is(err, store.ErrAlreadyExists):
			t.Fatalf("Mkdir same path error = %v, want already exists", err)
		}
	}

	assert.Equal(t, 1, created)
}

func TestPSQLIntegrationWriteFlow(t *testing.T) {
	st := newIntegrationStore(t, 0)
	fs := st.For(2004)

	require.NoError(t, fs.MkdirAll(t.Context(), "/a/b"))
	require.NoError(t, putFile(t.Context(), fs, "/a/b/file", bytes.NewBufferString("hello")))

	inode, err := fs.Stat(t.Context(), "/a/b/file")
	require.NoError(t, err)
	assert.EqualValues(t, 5, inode.Size)

	page, err := fs.List(t.Context(), "/a/b", nil)
	require.NoError(t, err)
	require.Len(t, page.Inodes, 1)
	assert.Equal(t, "file", page.Inodes[0].Name)

	require.NoError(t, fs.Rename(t.Context(), "/a/b/file", "/a/b/renamed"))

	_, err = fs.Stat(t.Context(), "/a/b/file")
	require.ErrorIs(t, err, store.ErrNotFound)

	inode, err = fs.Stat(t.Context(), "/a/b/renamed")
	require.NoError(t, err)
	assert.Equal(t, "renamed", inode.Name)

	require.NoError(t, fs.Delete(t.Context(), "/a/b/renamed"))

	page, err = fs.List(t.Context(), "/a/b", nil)
	require.NoError(t, err)
	assert.Empty(t, page.Inodes)
}

func putFile(ctx context.Context, fs *store.FS, path string, r io.Reader) error {
	writer, err := fs.Put(ctx, path)
	if err != nil {
		return err
	}

	if _, err := io.Copy(writer, r); err != nil {
		return errors.Join(err, writer.Abort())
	}

	return writer.Close()
}
