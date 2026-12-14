package s3cache

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/s3"
)

var errTestS3 = errors.New("s3 test error")

type errorTransport struct{}

func (t *errorTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errTestS3
}

func collectMetrics(t *testing.T, collectors []prometheus.Collector) string {
	t.Helper()

	registry := prometheus.NewRegistry()

	for _, collector := range collectors {
		require.NoError(t, registry.Register(collector))
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	promhttp.HandlerFor(registry, promhttp.HandlerOpts{}).ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code)

	return recorder.Body.String()
}

func TestS3CacheMetricsCacheHit(t *testing.T) {
	t.Parallel()

	cache := newTestCache(t)
	data := []byte("hello world")
	path := filepath.Join(cache.path, "upload")
	require.NoError(t, os.WriteFile(path, data, 0o600))
	require.NoError(t, cache.adopt(context.Background(), "key", path, int64(len(data)), s3.Hash("etag")))

	reader, hash, err := cache.Get(context.Background(), "key", s3.Hash("etag"))
	require.NoError(t, err)
	require.Equal(t, s3.Hash("etag"), hash)

	defer func() {
		require.NoError(t, reader.Close())
	}()

	metrics := collectMetrics(t, cache.Metrics())
	require.Contains(
		t,
		metrics,
		`s3cache_operation_duration_seconds_count{operation="get",result="hit",status="success"} 1`,
	)
}

func TestS3CacheMetricsCacheMiss(t *testing.T) {
	t.Parallel()

	cache := newTestCache(t)

	client, err := minio.New("s3.test", &minio.Options{
		Creds:      credentials.NewStaticV4("key", "secret", ""),
		Region:     "us-east-1",
		Transport:  &errorTransport{},
		MaxRetries: 1,
	})
	require.NoError(t, err)

	cache.client = client

	_, _, err = cache.Get(context.Background(), "key", s3.Hash("etag"))
	require.Error(t, err)

	metrics := collectMetrics(t, cache.Metrics())
	require.Contains(
		t,
		metrics,
		`s3cache_operation_duration_seconds_count{operation="get",result="miss",status="error"} 1`,
	)
}
