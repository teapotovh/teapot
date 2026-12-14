package s3

import (
	"bytes"
	"io"
	"net/http/httptest"
	"testing"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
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

	client, err := minio.New(server.Listener.Addr().String(), &minio.Options{
		Creds:        credentials.NewStaticV4("key", "secret", ""),
		Secure:       false,
		Region:       "us-east-1",
		BucketLookup: minio.BucketLookupPath,
	})
	require.NoError(t, err)

	direct, err := NewDirect(client, testBucket)
	require.NoError(t, err)

	return direct, client
}

func TestHashBytes(t *testing.T) {
	t.Parallel()

	require.Equal(t, Hash("5d41402abc4b2a76b9719d911017c592"), HashBytes([]byte("hello")))
}

func TestNewDirect(t *testing.T) {
	t.Parallel()

	_, err := NewDirect(nil, testBucket)
	require.ErrorIs(t, err, ErrClientRequired)

	_, err = NewDirect(&minio.Client{}, "")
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
