package s3cache

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/s3"
)

func TestNewS3CacheCreatesPath(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "cache", "s3")

	cache, err := NewS3Cache(
		fs.OS{},
		Config{
			S3: s3.Config{
				URL:    "http://127.0.0.1:9000",
				Region: "us-east-1",
				Bucket: "bucket",
			},
			Path: path,
		},
		slog.New(slog.DiscardHandler),
	)
	require.NoError(t, err)
	require.NotNil(t, cache)

	info, err := os.Stat(path)
	require.NoError(t, err)
	require.True(t, info.IsDir())
}
