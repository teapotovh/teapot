package s3

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/minio/minio-go/v7"

	"github.com/teapotovh/teapot/lib/wideevent"
)

// Direct reads S3 objects without a local cache.
type Direct struct {
	client *minio.Client
	bucket string
}

// NewDirect creates a direct S3 reader.
func NewDirect(client *minio.Client, bucket string) (*Direct, error) {
	if client == nil {
		return nil, ErrClientRequired
	}

	if bucket == "" {
		return nil, ErrBucketRequired
	}

	return &Direct{client: client, bucket: bucket}, nil
}

// Get implements Reader. It always reads from S3 and ignores the expected hash.
func (d *Direct) Get(
	ctx context.Context,
	key string,
	expected Hash,
) (reader io.ReadSeekCloser, hash Hash, err error) {
	ctx, we, handle := wideevent.Start[GetWideEvent](ctx, "Get")
	defer func() {
		we.Hash = hash

		handle.End(err)
	}()

	we.Bucket = d.bucket
	we.Key = key
	we.Expected = expected

	object, err := d.client.GetObject(ctx, d.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, ZeroHash, fmt.Errorf("error while getting object %q: %w", key, err)
	}

	info, err := object.Stat()
	if err != nil {
		return nil, ZeroHash, fmt.Errorf(
			"error while reading object metadata for %q: %w",
			key,
			errors.Join(err, object.Close()),
		)
	}

	return object, Hash(info.ETag), nil
}

// Ensure Direct implements Reader.
var _ Reader = (*Direct)(nil)
