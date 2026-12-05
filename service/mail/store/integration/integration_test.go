//nolint:paralleltest // the tests share one embedded PostgreSQL instance.
package integration

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"
	"uuid"

	postgres "github.com/fergusstrange/embedded-postgres/v2"
	"github.com/fergusstrange/embedded-postgres/v2/eptest"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/s3cache"
	"github.com/teapotovh/teapot/service/mail/store"
)

var errBlobNotFound = errors.New("blob not found")

type memBlob struct {
	mu   sync.Mutex
	data map[string][]byte
}

// Ensure *memBlob implements s3cache.Blob.
var _ s3cache.Blob = (*memBlob)(nil)

func newMemBlob() *memBlob {
	return &memBlob{data: map[string][]byte{}}
}

type memWriter struct {
	blob *memBlob
	key  string
	data []byte
	hash s3cache.Hash
	done bool
}

func (b *memBlob) Put(_ context.Context, key string) (s3cache.Writer, error) {
	return &memWriter{blob: b, key: key}, nil
}

// WriteAt implements s3cache.Writer.
func (w *memWriter) WriteAt(data []byte, offset int64) (int, error) {
	end := offset + int64(len(data))
	if end > int64(len(w.data)) {
		buf := make([]byte, end)
		copy(buf, w.data)
		w.data = buf
	}

	copy(w.data[offset:], data)

	return len(data), nil
}

// Close implements s3cache.Writer.
func (w *memWriter) Close() error {
	w.hash = s3cache.HashBytes(w.data)
	w.done = true

	w.blob.mu.Lock()
	defer w.blob.mu.Unlock()

	w.blob.data[w.key] = append([]byte(nil), w.data...)

	return nil
}

// Hash implements s3cache.Writer.
func (w *memWriter) Hash() (s3cache.Hash, bool) {
	return w.hash, w.done
}

// Abort implements s3cache.Writer.
func (w *memWriter) Abort() error {
	return nil
}

func (b *memBlob) Get(_ context.Context, key string, _ s3cache.Hash) (io.ReadSeekCloser, s3cache.Hash, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	data, ok := b.data[key]
	if !ok {
		return nil, s3cache.ZeroHash, errBlobNotFound
	}

	return &seekCloser{Reader: bytes.NewReader(data)}, s3cache.HashBytes(data), nil
}

func (b *memBlob) Remove(_ context.Context, key string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	delete(b.data, key)

	return nil
}

func (b *memBlob) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.data = map[string][]byte{}
}

type seekCloser struct {
	*bytes.Reader
}

func (s *seekCloser) Close() error {
	return nil
}

type recordingNotifier struct {
	mu        sync.Mutex
	channels  []string
	mailboxes []uuid.UUID
}

// Notify implements store.Notifier.
func (n *recordingNotifier) Notify(
	_ context.Context,
	_ pgx.Tx,
	channel string,
	payload []byte,
) error {
	if len(payload) != len(uuid.UUID{}) {
		return store.ErrInvalidMessage
	}

	var id uuid.UUID
	copy(id[:], payload)

	n.mu.Lock()
	defer n.mu.Unlock()

	n.channels = append(n.channels, channel)
	n.mailboxes = append(n.mailboxes, id)

	return nil
}

func (n *recordingNotifier) reset() {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.channels = nil
	n.mailboxes = nil
}

var (
	testPSQLURL string
	testOnline  *store.Online
	testBlob    *memBlob
	testNotifer *recordingNotifier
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
		testNotifer = &recordingNotifier{}

		testOnline, errTestPSQL = store.NewOnline(pool, testBlob, testNotifer, logger)
		if errTestPSQL != nil {
			pool.Close()
		}
	})
	os.Exit(code)
}

func newIntegrationOnline(t *testing.T) *store.Online {
	t.Helper()

	require.NoError(t, errTestPSQL)
	require.NotNil(t, testOnline)

	testBlob.reset()
	testNotifer.reset()

	conn := testPostgresConn(t)

	_, err := conn.Exec(t.Context(), "TRUNCATE messages, blobs, mailboxes")
	require.NoError(t, err)

	return testOnline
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

func TestCreateAndGetMailbox(t *testing.T) {
	online := newIntegrationOnline(t)

	inbox, err := online.CreateMailbox(t.Context(), "alice", "inbox")
	require.NoError(t, err)
	assert.Equal(t, store.InboxName, inbox.Name)
	assert.NotZero(t, inbox.UIDValidity)
	assert.EqualValues(t, 1, inbox.UIDNext)

	got, err := online.GetMailbox(t.Context(), "alice", store.InboxName)
	require.NoError(t, err)
	assert.Equal(t, *inbox, *got)
}

func TestCreateMailboxAlreadyExists(t *testing.T) {
	online := newIntegrationOnline(t)

	_, err := online.CreateMailbox(t.Context(), "alice", store.InboxName)
	require.NoError(t, err)

	_, err = online.CreateMailbox(t.Context(), "alice", store.InboxName)
	require.ErrorIs(t, err, store.ErrMailboxAlreadyExists)
}

func TestGetMailboxNotFound(t *testing.T) {
	online := newIntegrationOnline(t)

	_, err := online.GetMailbox(t.Context(), "alice", store.InboxName)
	require.ErrorIs(t, err, store.ErrMailboxNotFound)
}

func TestAppend(t *testing.T) {
	online := newIntegrationOnline(t)
	inbox := createInbox(t, online)

	data := []byte("From: a@example.org\r\nSubject: test\r\n\r\nhello\r\n")

	message, err := online.Append(t.Context(), inbox.ID, data, []string{`\Seen`}, time.Time{})
	require.NoError(t, err)
	assert.EqualValues(t, 1, message.UID)
	assert.Equal(t, []string{`\Seen`}, message.Flags)
	assert.EqualValues(t, len(data), message.Size)
	assert.NotEmpty(t, message.Digest)

	conn := testPostgresConn(t)

	var (
		uid       int64
		size      int64
		flags     []string
		blobSize  int64
		changeSeq int64
	)

	err = conn.QueryRow(
		t.Context(),
		"SELECT uid, size, flags, change_seq FROM messages WHERE mailbox = $1",
		inbox.ID,
	).Scan(&uid, &size, &flags, &changeSeq)
	require.NoError(t, err)
	assert.EqualValues(t, 1, uid)
	assert.EqualValues(t, len(data), size)
	assert.Equal(t, []string{`\Seen`}, flags)
	assert.EqualValues(t, 1, changeSeq)

	err = conn.QueryRow(t.Context(), "SELECT size FROM blobs WHERE sha256 = $1", message.Digest).Scan(&blobSize)
	require.NoError(t, err)
	assert.EqualValues(t, len(data), blobSize)

	box, err := online.GetMailbox(t.Context(), "alice", store.InboxName)
	require.NoError(t, err)
	assert.EqualValues(t, 2, box.UIDNext)
}

func TestAppendMultipleMessages(t *testing.T) {
	online := newIntegrationOnline(t)
	inbox := createInbox(t, online)

	for i := 1; i <= 3; i++ {
		message, err := online.Append(t.Context(), inbox.ID, []byte{byte(i)}, nil, time.Time{})
		require.NoError(t, err)
		assert.EqualValues(t, i, message.UID)
	}

	box, err := online.GetMailbox(t.Context(), "alice", store.InboxName)
	require.NoError(t, err)
	assert.EqualValues(t, 4, box.UIDNext)

	conn := testPostgresConn(t)

	var count int

	err = conn.QueryRow(t.Context(), "SELECT count(*) FROM messages WHERE mailbox = $1", inbox.ID).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 3, count)
}

func TestAppendNotifiesMailbox(t *testing.T) {
	online := newIntegrationOnline(t)
	inbox := createInbox(t, online)

	_, err := online.Append(t.Context(), inbox.ID, []byte("message"), nil, time.Time{})
	require.NoError(t, err)

	testNotifer.mu.Lock()
	defer testNotifer.mu.Unlock()

	require.Len(t, testNotifer.channels, 1)
	assert.Equal(t, store.ChannelMailChanges, testNotifer.channels[0])
	require.Len(t, testNotifer.mailboxes, 1)
	assert.Equal(t, inbox.ID, testNotifer.mailboxes[0])
}

func TestAppendMissingMailbox(t *testing.T) {
	online := newIntegrationOnline(t)

	_, err := online.Append(t.Context(), uuid.New(), []byte("message"), nil, time.Time{})
	require.ErrorIs(t, err, store.ErrMailboxNotFound)
}

func createInbox(t *testing.T, online *store.Online) *store.Mailbox {
	t.Helper()

	inbox, err := online.CreateMailbox(t.Context(), "alice", store.InboxName)
	require.NoError(t, err)

	return inbox
}
