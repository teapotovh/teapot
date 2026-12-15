package s3

import (
	"bytes"
	"io"
	"net/http/httptest"
	"testing"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/require"
)

const testBucket = "bucket"

func newTestDirect(t *testing.T) (*Direct, *minio.Client) {
	t.Helper()

	backend := s3mem.New()
	require.NoError(t, backend.CreateBucket(testBucket))

	server := httptest.NewServer(gofakes3.New(
		backend,
		gofakes3.WithAutoBucket(true),
	).Server())
	t.Cleanup(server.Close)

	config := Config{
		URL:    "http://key:secret@" + server.Listener.Addr().String(),
		Region: "us-east-1",
		Bucket: testBucket,
	}

	client, err := NewClient(config, nil)
	require.NoError(t, err)

	direct, err := NewDirect(config)
	require.NoError(t, err)

	return direct, client
}

func TestHashBytes(t *testing.T) {
	t.Parallel()

	require.Equal(t, Hash("5d41402abc4b2a76b9719d911017c592"), HashBytes([]byte("hello")))
}

func TestNewDirect(t *testing.T) {
	t.Parallel()

	_, err := NewDirect(Config{URL: "http://localhost:9000"})
	require.ErrorIs(t, err, ErrBucketRequired)
}

func TestDirectGet(t *testing.T) {
	t.Parallel()

	direct, client := newTestDirect(t)
	ctx := t.Context()

	_, err := client.PutObject(
		ctx, testBucket, "key", bytes.NewReader([]byte("hello")), 5, minio.PutObjectOptions{},
	)
	require.NoError(t, err)

	reader, hash, err := direct.Get(ctx, "key", ZeroHash)
	require.NoError(t, err)
	require.NotEqual(t, ZeroHash, hash)

	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, "hello", string(data))
	require.NoError(t, reader.Close())
}
