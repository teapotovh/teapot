package s3

import (
	"context"
	"io"
)

// Reader reads S3 objects.
type Reader interface {
	// Get opens the object for key and returns its hash.
	Get(ctx context.Context, key string, expected Hash) (io.ReadSeekCloser, Hash, error)
}

// Writer stores and removes S3 objects.
type Writer interface {
	// Put starts a random-access upload for key. Call Close on the upload to complete it.
	Put(ctx context.Context, key string) (Upload, error)
	// Remove deletes key.
	Remove(ctx context.Context, key string) error
}

// Upload is a random-access upload to S3.
type Upload interface {
	io.WriterAt
	io.Closer
	// Abort cancels the upload without completing it.
	Abort() error
	// Hash returns the hash of the uploaded object. The second value is false
	// until Close completes successfully.
	Hash() (Hash, bool)
}
