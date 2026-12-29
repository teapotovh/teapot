package s3cache

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/s3"
)

func TestDownloadCachesFullRead(t *testing.T) {
	t.Parallel()

	cache := newTestCache(t)
	data := []byte("hello world")
	download := newTestDownload(t, cache, "key", data, "etag")

	got, err := io.ReadAll(download)
	require.NoError(t, err)
	require.Equal(t, data, got)
	require.NoError(t, download.Close())

	entry := cache.meta.get("key")
	require.NotNil(t, entry)
	require.Equal(t, s3.Hash("etag"), entry.Hash)
	require.EqualValues(t, len(data), entry.Size)

	reader, hash, err := cache.Get(context.Background(), "key", "etag")
	require.NoError(t, err)
	require.Equal(t, s3.Hash("etag"), hash)

	defer func() {
		require.NoError(t, reader.Close())
	}()

	cached, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, data, cached)
}

func TestDownloadCachesRestAfterEarlyClose(t *testing.T) {
	t.Parallel()

	cache := newTestCache(t)
	data := []byte("hello world")
	download := newTestDownload(t, cache, "key", data, "etag")

	prefix := make([]byte, 5)
	_, err := io.ReadFull(download, prefix)
	require.NoError(t, err)
	require.Equal(t, data[:5], prefix)
	require.NoError(t, download.Close())

	require.Eventually(t, func() bool {
		return cache.meta.get("key") != nil
	}, time.Second, time.Millisecond)

	reader, _, err := cache.Get(context.Background(), "key", "etag")
	require.NoError(t, err)

	defer func() {
		require.NoError(t, reader.Close())
	}()

	cached, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, data, cached)
}

func TestDownloadSeekDoesNotCache(t *testing.T) {
	t.Parallel()

	cache := newTestCache(t)
	data := []byte("hello world")
	download := newTestDownload(t, cache, "key", data, "etag")

	position, err := download.Seek(6, io.SeekStart)
	require.NoError(t, err)
	require.EqualValues(t, 6, position)

	got, err := io.ReadAll(download)
	require.NoError(t, err)
	require.Equal(t, data[6:], got)
	require.NoError(t, download.Close())

	require.Nil(t, cache.meta.get("key"))
}

func TestDownloadCachesThroughServeContent(t *testing.T) {
	t.Parallel()

	cache := newTestCache(t)
	data := []byte("hello world")
	download := newTestDownload(t, cache, "key", data, "etag")

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	http.ServeContent(recorder, request, "file.txt", time.Time{}, download)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, data, recorder.Body.Bytes())

	_, err := download.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
	require.NoError(t, download.Close())

	reader, hash, err := cache.Get(context.Background(), "key", "etag")
	require.NoError(t, err)
	require.Equal(t, s3.Hash("etag"), hash)

	defer func() {
		require.NoError(t, reader.Close())
	}()

	cached, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, data, cached)
}

func TestDownloadCachesAfterRewind(t *testing.T) {
	t.Parallel()

	cache := newTestCache(t)
	data := []byte("hello world")
	download := newTestDownload(t, cache, "key", data, "etag")

	_, err := io.ReadFull(download, make([]byte, 5))
	require.NoError(t, err)

	_, err = download.Seek(0, io.SeekStart)
	require.NoError(t, err)

	got, err := io.ReadAll(download)
	require.NoError(t, err)
	require.Equal(t, data, got)
	require.NoError(t, download.Close())

	require.NotNil(t, cache.meta.get("key"))
}

func TestDownloadSeekClosesTempFileOnce(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	cache := newTestCache(t)
	cache.logger = slog.New(slog.NewTextHandler(&logs, nil))

	data := []byte("hello world")
	download := newTestDownload(t, cache, "key", data, "etag")

	_, err := download.Seek(6, io.SeekStart)
	require.NoError(t, err)

	got, err := io.ReadAll(download)
	require.NoError(t, err)
	require.Equal(t, data[6:], got)
	require.NoError(t, download.Close())

	require.NotContains(t, logs.String(), "could not close download file")
}

func newTestCache(t *testing.T) *S3Cache {
	t.Helper()

	path := t.TempDir()

	fs := fs.OS{}
	meta, err := newMetadataStore(fs, path)
	require.NoError(t, err)

	cache := &S3Cache{
		logger:   slog.New(slog.DiscardHandler),
		fs:       fs,
		path:     path,
		capacity: 1 << 20,
		meta:     meta,
	}
	cache.metrics.initMetrics()

	return cache
}

func newTestDownload(t *testing.T, cache *S3Cache, key string, data []byte, hash s3.Hash) *download {
	t.Helper()

	file, err := cache.fs.CreateTemp(cache.path, "test-*")
	require.NoError(t, err)

	return &download{
		ctx:       context.Background(),
		cache:     cache,
		key:       key,
		hash:      hash,
		size:      int64(len(data)),
		object:    &testObject{Reader: bytes.NewReader(data)},
		file:      file,
		path:      file.Name(),
		cacheable: true,
	}
}

type testObject struct {
	*bytes.Reader
}

func (o *testObject) Close() error {
	return nil
}
