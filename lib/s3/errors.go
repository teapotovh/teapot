package s3

import "errors"

var (
	// ErrBucketRequired reports an empty bucket name.
	ErrBucketRequired = errors.New("bucket is required")
	// ErrSparseUpload reports a gap in the written range.
	ErrSparseUpload = errors.New("upload has gaps")
)
