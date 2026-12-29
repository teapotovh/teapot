package s3cache

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/s3"
)

type fakeUploader func(
	ctx context.Context,
	bucketName, objectName string,
	reader io.Reader,
	size int64,
	opts minio.PutObjectOptions,
) (minio.UploadInfo, error)

func (f fakeUploader) PutObject(
	ctx context.Context,
	bucketName, objectName string,
	reader io.Reader,
	size int64,
	opts minio.PutObjectOptions,
) (minio.UploadInfo, error) {
	return f(ctx, bucketName, objectName, reader, size, opts)
}

func newTestWriter(t *testing.T, upload fakeUploader) *s3Writer {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())

	m := &metrics{}
	m.initMetrics()

	return &s3Writer{
		ctx:     ctx,
		cancel:  cancel,
		client:  upload,
		metrics: m,
		bucket:  "bucket",
		key:     "key",
		pipe:    newWriteAtPipe(),
		start:   time.Now(),
		state:   writerOpen,
	}
}

func TestS3WriterWriteAndClose(t *testing.T) {
	t.Parallel()

	data := make(chan string, 1)

	writer := newTestWriter(t, func(
		_ context.Context,
		bucket, key string,
		reader io.Reader,
		size int64,
		opts minio.PutObjectOptions,
	) (minio.UploadInfo, error) {
		assert.Equal(t, "bucket", bucket)
		assert.Equal(t, "key", key)
		assert.EqualValues(t, -1, size)
		assert.EqualValues(t, uploadPartSize, opts.PartSize)

		b, err := io.ReadAll(reader)
		data <- string(b)

		return minio.UploadInfo{ETag: "etag"}, err
	})

	_, err := writer.WriteAt([]byte("world"), 6)
	require.NoError(t, err)

	_, err = writer.WriteAt([]byte("hello "), 0)
	require.NoError(t, err)

	require.NoError(t, writer.Close())
	assert.Equal(t, "hello world", <-data)

	hash, ok := writer.Hash()
	assert.True(t, ok)
	assert.Equal(t, s3.Hash("etag"), hash)

	require.NoError(t, writer.Close())
}

func TestS3WriterEmpty(t *testing.T) {
	t.Parallel()

	called := make(chan struct{}, 1)

	writer := newTestWriter(t, func(
		_ context.Context,
		_, _ string,
		reader io.Reader,
		size int64,
		opts minio.PutObjectOptions,
	) (minio.UploadInfo, error) {
		b, err := io.ReadAll(reader)
		assert.Empty(t, b)
		assert.EqualValues(t, 0, size)
		assert.Zero(t, opts.PartSize)

		called <- struct{}{}

		return minio.UploadInfo{ETag: "empty"}, err
	})

	require.NoError(t, writer.Close())
	<-called

	hash, ok := writer.Hash()
	assert.True(t, ok)
	assert.Equal(t, s3.Hash("empty"), hash)
}

func TestS3WriterAbort(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})

	writer := newTestWriter(t, func(
		_ context.Context,
		_, _ string,
		reader io.Reader,
		_ int64,
		_ minio.PutObjectOptions,
	) (minio.UploadInfo, error) {
		close(started)

		_, err := io.Copy(io.Discard, reader)

		return minio.UploadInfo{}, err
	})

	_, err := writer.WriteAt([]byte("data"), 0)
	require.NoError(t, err)

	<-started
	require.NoError(t, writer.Abort())

	_, ok := writer.Hash()
	assert.False(t, ok)

	require.NoError(t, writer.Abort())
}

func TestS3WriterCloseError(t *testing.T) {
	t.Parallel()

	writer := newTestWriter(t, func(
		_ context.Context,
		_, _ string,
		reader io.Reader,
		_ int64,
		_ minio.PutObjectOptions,
	) (minio.UploadInfo, error) {
		_, _ = io.Copy(io.Discard, reader)

		return minio.UploadInfo{}, io.ErrUnexpectedEOF
	})

	_, err := writer.WriteAt([]byte("data"), 0)
	require.NoError(t, err)

	assert.ErrorIs(t, writer.Close(), io.ErrUnexpectedEOF)

	_, ok := writer.Hash()
	assert.False(t, ok)
}

func TestS3WriterSparse(t *testing.T) {
	t.Parallel()

	writer := newTestWriter(t, func(
		_ context.Context,
		_, _ string,
		reader io.Reader,
		_ int64,
		_ minio.PutObjectOptions,
	) (minio.UploadInfo, error) {
		_, err := io.Copy(io.Discard, reader)

		return minio.UploadInfo{}, err
	})

	_, err := writer.WriteAt([]byte("tail"), 8)
	require.NoError(t, err)

	assert.ErrorIs(t, writer.Close(), s3.ErrSparseUpload)

	_, ok := writer.Hash()
	assert.False(t, ok)
}

func TestS3WriterWriteAfterClose(t *testing.T) {
	t.Parallel()

	writer := newTestWriter(t, func(
		_ context.Context,
		_, _ string,
		reader io.Reader,
		_ int64,
		_ minio.PutObjectOptions,
	) (minio.UploadInfo, error) {
		_, err := io.Copy(io.Discard, reader)

		return minio.UploadInfo{ETag: "empty"}, err
	})

	require.NoError(t, writer.Close())

	_, err := writer.WriteAt([]byte("data"), 0)
	assert.ErrorIs(t, err, io.ErrClosedPipe)
}

func TestS3WriterWriteError(t *testing.T) {
	t.Parallel()

	read := make(chan struct{})

	writer := newTestWriter(t, func(
		_ context.Context,
		_, _ string,
		reader io.Reader,
		_ int64,
		_ minio.PutObjectOptions,
	) (minio.UploadInfo, error) {
		one := make([]byte, 1)
		_, err := io.ReadFull(reader, one)

		close(read)

		_, readErr := io.Copy(io.Discard, reader)

		return minio.UploadInfo{}, errors.Join(err, readErr)
	})

	_, err := writer.WriteAt([]byte("hello"), 0)
	require.NoError(t, err)

	<-read

	_, err = writer.WriteAt([]byte("x"), 0)
	assert.ErrorIs(t, err, ErrOffsetConsumed)

	assert.ErrorIs(t, writer.Close(), ErrOffsetConsumed)
}

func TestS3WriterConcurrentWrites(t *testing.T) {
	t.Parallel()

	const (
		count    = 32
		alphabet = "abcdefghijklmnopqrstuvwxyz012345"
	)

	data := make(chan []byte, 1)

	writer := newTestWriter(t, func(
		_ context.Context,
		_, _ string,
		reader io.Reader,
		_ int64,
		_ minio.PutObjectOptions,
	) (minio.UploadInfo, error) {
		b, err := io.ReadAll(reader)
		data <- b

		return minio.UploadInfo{ETag: "etag"}, err
	})

	var wg sync.WaitGroup
	for i := range count {
		wg.Go(func() {
			_, err := writer.WriteAt([]byte{alphabet[i]}, int64(i))
			assert.NoError(t, err)
		})
	}

	wg.Wait()

	require.NoError(t, writer.Close())

	b := <-data
	require.Len(t, b, count)

	for i := range count {
		assert.Equal(t, alphabet[i], b[i])
	}
}

func TestS3WriterPersistsCache(t *testing.T) {
	t.Parallel()

	cache, err := NewS3Cache(
		fs.OS{},
		Config{
			S3: s3.Config{
				URL:    "http://127.0.0.1:9000",
				Region: "us-east-1",
				Bucket: "bucket",
			},
			Path: t.TempDir(),
		},
		slog.New(slog.DiscardHandler),
	)
	require.NoError(t, err)

	writer, err := cache.Put(context.Background(), "key")
	require.NoError(t, err)

	data := make(chan string, 1)

	sw := writer.(*s3Writer)
	sw.client = fakeUploader(func(
		_ context.Context,
		_, _ string,
		reader io.Reader,
		_ int64,
		_ minio.PutObjectOptions,
	) (minio.UploadInfo, error) {
		b, err := io.ReadAll(reader)
		data <- string(b)

		return minio.UploadInfo{ETag: "etag"}, err
	})

	_, err = sw.WriteAt([]byte("hello"), 0)
	require.NoError(t, err)

	require.NoError(t, sw.Close())
	assert.Equal(t, "hello", <-data)

	entry := cache.meta.get("key")
	require.NotNil(t, entry)
	assert.Equal(t, s3.Hash("etag"), entry.Hash)
	assert.EqualValues(t, 5, entry.Size)

	content, err := os.ReadFile(cache.dataPath(entry.ID))
	require.NoError(t, err)
	assert.Equal(t, "hello", string(content))
	assert.Zero(t, cache.reserved.Load())
}

func TestS3WriterAbortDiscardsCache(t *testing.T) {
	t.Parallel()

	cache, err := NewS3Cache(
		fs.OS{},
		Config{
			S3: s3.Config{
				URL:    "http://127.0.0.1:9000",
				Region: "us-east-1",
				Bucket: "bucket",
			},
			Path: t.TempDir(),
		},
		slog.New(slog.DiscardHandler),
	)
	require.NoError(t, err)

	writer, err := cache.Put(context.Background(), "key")
	require.NoError(t, err)

	sw := writer.(*s3Writer)
	sw.client = fakeUploader(func(
		_ context.Context,
		_, _ string,
		reader io.Reader,
		_ int64,
		_ minio.PutObjectOptions,
	) (minio.UploadInfo, error) {
		_, err := io.Copy(io.Discard, reader)

		return minio.UploadInfo{}, err
	})

	_, err = sw.WriteAt([]byte("hello"), 0)
	require.NoError(t, err)

	require.NoError(t, sw.Abort())
	assert.Nil(t, cache.meta.get("key"))
	assert.Zero(t, cache.reserved.Load())

	entries, err := os.ReadDir(cache.path)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestS3CacheReserve(t *testing.T) {
	t.Parallel()

	cache, err := NewS3Cache(
		fs.OS{},
		Config{
			S3: s3.Config{
				URL:    "http://127.0.0.1:9000",
				Region: "us-east-1",
				Bucket: "bucket",
			},
			Path: t.TempDir(),
		},
		slog.New(slog.DiscardHandler),
	)
	require.NoError(t, err)

	cache.capacity = 100

	require.True(t, cache.reserve(context.Background(), 80))
	require.False(t, cache.reserve(context.Background(), 40))

	cache.release(80)

	free := cache.cap()
	require.True(t, cache.reserve(context.Background(), free))
	cache.release(free)
}

func TestS3WriterCacheFull(t *testing.T) {
	t.Parallel()

	cache, err := NewS3Cache(
		fs.OS{},
		Config{
			S3: s3.Config{
				URL:    "http://127.0.0.1:9000",
				Region: "us-east-1",
				Bucket: "bucket",
			},
			Path: t.TempDir(),
		},
		slog.New(slog.DiscardHandler),
	)
	require.NoError(t, err)

	cache.capacity = 4

	writer, err := cache.Put(context.Background(), "key")
	require.NoError(t, err)

	data := make(chan string, 1)

	sw := writer.(*s3Writer)
	sw.client = fakeUploader(func(
		_ context.Context,
		_, _ string,
		reader io.Reader,
		_ int64,
		_ minio.PutObjectOptions,
	) (minio.UploadInfo, error) {
		b, err := io.ReadAll(reader)
		data <- string(b)

		return minio.UploadInfo{ETag: "etag"}, err
	})

	_, err = sw.WriteAt([]byte("hello"), 0)
	require.NoError(t, err)

	require.NoError(t, sw.Close())
	assert.Equal(t, "hello", <-data)

	assert.Nil(t, cache.meta.get("key"))
	assert.Zero(t, cache.reserved.Load())

	entries, err := os.ReadDir(cache.path)
	require.NoError(t, err)

	for _, entry := range entries {
		assert.NotContains(t, entry.Name(), "upload-")
	}
}
