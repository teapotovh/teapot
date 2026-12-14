package s3

import "errors"

var (
	// ErrClientRequired reports a nil S3 client.
	ErrClientRequired = errors.New("client is required")
	// ErrBucketRequired reports an empty bucket name.
	ErrBucketRequired = errors.New("bucket is required")
	// ErrSparseUpload reports a gap in the written range.
	ErrSparseUpload = errors.New("upload has gaps")
)
