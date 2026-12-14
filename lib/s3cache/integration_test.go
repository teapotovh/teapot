package s3cache

import (
	"bytes"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/s3"
)

const testS3Bucket = "bucket"

func newIntegrationCache(t *testing.T) *S3Cache {
	t.Helper()

	backend := s3mem.New()
	require.NoError(t, backend.CreateBucket(testS3Bucket))

	server := httptest.NewServer(gofakes3.New(
		backend,
		gofakes3.WithAutoBucket(true),
	).Server())
	t.Cleanup(server.Close)

	client, err := minio.New(server.Listener.Addr().String(), &minio.Options{
		Creds:        credentials.NewStaticV4("key", "secret", ""),
		Secure:       false,
		Region:       "us-east-1",
		BucketLookup: minio.BucketLookupPath,
	})
	require.NoError(t, err)

	cache, err := NewS3Cache(
		S3CacheConfig{Bucket: testS3Bucket, Path: t.TempDir()},
		client,
		slog.New(slog.DiscardHandler),
	)
	require.NoError(t, err)

	return cache
}

func TestS3CachePutIntegration(t *testing.T) {
	t.Parallel()

	cache := newIntegrationCache(t)
	ctx := t.Context()

	tests := []struct {
		name string
		size int
	}{
		{name: "empty", size: 0},
		{name: "small", size: 1024},
		{name: "one part", size: uploadPartSize},
		{name: "two parts", size: uploadPartSize + 1024},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data := bytes.Repeat([]byte("0123456789abcdef"), tt.size/16+1)[:tt.size]
			key := "put-" + tt.name

			writer, err := cache.Put(ctx, key)
			require.NoError(t, err)

			if len(data) > 0 {
				_, err = writer.WriteAt(data, 0)
				require.NoError(t, err)
			}

			require.NoError(t, writer.Close())

			_, ok := writer.Hash()
			require.True(t, ok)

			reader, _, err := cache.Get(ctx, key, s3.ZeroHash)
			require.NoError(t, err)

			got, err := io.ReadAll(reader)
			require.NoError(t, err)
			require.NoError(t, reader.Close())

			assert.Equal(t, data, got)
		})
	}
}

func TestS3CacheAbortIntegration(t *testing.T) {
	t.Parallel()

	cache := newIntegrationCache(t)
	ctx := t.Context()
	key := "aborted"

	writer, err := cache.Put(ctx, key)
	require.NoError(t, err)

	_, err = writer.WriteAt([]byte("partial"), 0)
	require.NoError(t, err)

	require.NoError(t, writer.Abort())

	_, _, err = cache.Get(ctx, key, s3.ZeroHash)
	require.Error(t, err)

	assert.Nil(t, cache.meta.get(key))

	require.Eventually(t, func() bool {
		for upload := range cache.client.ListIncompleteUploads(ctx, testS3Bucket, key, true) {
			// gofakes3 returns NoSuchUpload when the bucket has no uploads.
			if upload.Err == nil {
				return false
			}
		}

		return true
	}, time.Second, 10*time.Millisecond)
}
