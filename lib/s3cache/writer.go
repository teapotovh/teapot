package s3cache

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"

	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/s3"
	"github.com/teapotovh/teapot/lib/wideevent"
)

// uploadPartSize is the size of each multipart upload part.
const uploadPartSize = 8 << 20

var (
	// ErrCacheSizeMismatch reports a cache file of the wrong size.
	ErrCacheSizeMismatch = errors.New("cached size does not match uploaded size")
	// ErrUploadAborted reports an upload cancelled by Abort.
	ErrUploadAborted = errors.New("upload aborted")
)

// objectUploader is the subset of the S3 client used to upload an object.
type objectUploader interface {
	PutObject(
		ctx context.Context,
		bucketName, objectName string,
		reader io.Reader,
		size int64,
		opts minio.PutObjectOptions,
	) (minio.UploadInfo, error)
}

type writerState uint8

const (
	// writerOpen accepts writes and has not started the upload.
	writerOpen writerState = iota
	// writerUploading accepts writes and streams them to S3.
	writerUploading
	// writerClosing waits for an in-flight upload to finish.
	writerClosing
	// writerClosingEmpty stores an empty object without starting an upload.
	writerClosingEmpty
	// writerDone completed the upload and holds the hash.
	writerDone
	// writerFailed stopped after an error.
	writerFailed
	// writerAborted cancelled the upload without storing an object.
	writerAborted
)

type s3Writer struct {
	ctx     context.Context
	cancel  context.CancelFunc
	client  objectUploader
	metrics *metrics
	cache   *S3Cache
	fs      fs.Write
	bucket  string
	key     string
	pipe    *writeAtPipe

	file      fs.File
	path      string
	reserved  int64
	cacheSize int64

	start time.Time
	wg    sync.WaitGroup
	info  minio.UploadInfo

	state     writerState
	err       error
	uploadErr error
	hash      s3.Hash

	event     *PutWideEvent
	handle    wideevent.Handle[*PutWideEvent]
	eventDone bool

	mu sync.Mutex
}

// WriteAt implements io.WriterAt.
func (w *s3Writer) WriteAt(p []byte, off int64) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	switch w.state {
	case writerOpen, writerUploading:
	case writerClosing, writerClosingEmpty, writerDone, writerFailed, writerAborted:
		return 0, fmt.Errorf("error while writing to a closed upload: %w", io.ErrClosedPipe)
	}

	if w.err != nil {
		return 0, w.err
	}

	if len(p) == 0 {
		return 0, nil
	}

	if w.state == writerOpen {
		w.state = writerUploading

		w.wg.Go(func() {
			w.info, w.uploadErr = w.client.PutObject(
				w.ctx, w.bucket, w.key, w.pipe, -1,
				minio.PutObjectOptions{PartSize: uploadPartSize},
			)
		})
	}

	n, err := w.pipe.WriteAt(p, off)
	if err != nil {
		w.err = err

		return n, err
	}

	if w.file != nil && w.cache != nil {
		if end := off + int64(len(p)); end > w.cacheSize {
			grow := end - w.cacheSize
			if !w.cache.reserve(w.ctx, grow) {
				w.cache.logger.WarnContext(w.ctx, "not caching upload: cache is full", "key", w.key)
				w.discardCache()

				return n, nil
			}

			w.reserved += grow
			w.cacheSize = end
		}

		if _, err := w.file.WriteAt(p, off); err != nil {
			w.cache.logger.WarnContext(w.ctx, "failed to cache upload", "key", w.key, "err", err)
			w.discardCache()
		}
	}

	return n, nil
}

// Close implements io.Closer.
func (w *s3Writer) Close() (err error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	switch w.state {
	case writerOpen:
		w.state = writerClosingEmpty
	case writerUploading:
		w.state = writerClosing
	case writerClosing, writerClosingEmpty, writerDone, writerFailed, writerAborted:
		return nil
	}

	defer w.cancel()
	defer func() { w.metrics.observeOperation(metricsOperationPut, metricsResultNone, w.start, err) }()
	defer func() { w.endEvent(err) }()

	if w.state == writerClosingEmpty {
		info, putErr := w.client.PutObject(
			w.ctx, w.bucket, w.key, bytes.NewReader(nil), 0, minio.PutObjectOptions{},
		)
		if putErr != nil {
			w.discardCache()
			w.state = writerFailed

			return fmt.Errorf("error while putting empty object %q: %w", w.key, putErr)
		}

		w.hash = s3.Hash(info.ETag)
		w.persistCache()
		w.state = writerDone

		return nil
	}

	if w.err != nil {
		_, abortErr := w.stop(true)
		w.discardCache()
		w.state = writerFailed

		return errors.Join(w.err, abortErr)
	}

	if size, contiguous := w.pipe.Size(), w.pipe.Contiguous(); size != contiguous {
		_, abortErr := w.stop(true)
		w.discardCache()
		w.state = writerFailed

		return errors.Join(
			fmt.Errorf("error while uploading %q: %w", w.key, s3.ErrSparseUpload),
			abortErr,
		)
	}

	info, stopErr := w.stop(false)
	if stopErr != nil {
		w.discardCache()
		w.state = writerFailed

		return fmt.Errorf("error while uploading %q: %w", w.key, stopErr)
	}

	w.hash = s3.Hash(info.ETag)
	w.persistCache()
	w.state = writerDone

	return nil
}

// Abort implements s3.Upload.
func (w *s3Writer) Abort() (err error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	switch w.state {
	case writerOpen:
		w.state = writerAborted
		defer w.cancel()

		if w.event != nil {
			w.event.Aborted = true
		}

		defer func() { w.endEvent(err) }()

		w.discardCache()

		return nil
	case writerUploading:
		defer w.cancel()

		if w.event != nil {
			w.event.Aborted = true
		}

		defer func() { w.endEvent(err) }()

		_, err = w.stop(true)
		w.discardCache()
		w.state = writerAborted

		return err
	case writerClosing, writerClosingEmpty, writerDone, writerFailed, writerAborted:
		return nil
	}

	return nil
}

// Hash implements s3.Upload.
func (w *s3Writer) Hash() (s3.Hash, bool) { return w.hash, w.state == writerDone }

func (w *s3Writer) endEvent(err error) {
	if w.event == nil || w.eventDone {
		return
	}

	w.eventDone = true
	w.event.Size = w.pipe.Size()
	w.event.Hash = w.hash

	w.handle.End(err)
}

// persistCache moves the upload's temporary file into the local cache.
func (w *s3Writer) persistCache() {
	if w.file == nil || w.cache == nil {
		return
	}

	file := w.file
	path := w.path

	w.file, w.path = nil, ""
	defer w.releaseCache()

	size := w.pipe.Size()

	stat, err := file.Stat()
	if err != nil {
		w.cache.logger.WarnContext(
			w.ctx,
			"failed to cache upload",
			"key", w.key,
			"err", errors.Join(err, file.Close(), w.fs.Remove(path)),
		)

		return
	}

	if stat.Size() != size {
		err := fmt.Errorf("%w: cached %d, uploaded %d", ErrCacheSizeMismatch, stat.Size(), size)

		w.cache.logger.WarnContext(
			w.ctx,
			"failed to cache upload",
			"key", w.key,
			"err", errors.Join(err, file.Close(), w.fs.Remove(path)),
		)

		return
	}

	if err := file.Close(); err != nil {
		w.cache.logger.WarnContext(
			w.ctx,
			"failed to cache upload",
			"key", w.key,
			"err", errors.Join(err, w.fs.Remove(path)),
		)

		return
	}

	if err := w.cache.adoptReserved(w.ctx, w.key, path, size, w.hash); err != nil {
		w.cache.logger.WarnContext(
			w.ctx,
			"failed to persist S3 cache entry",
			"key", w.key,
			"err", errors.Join(err, w.fs.Remove(path)),
		)
	}
}

// discardCache removes the upload's temporary cache file and releases its
// capacity reservation.
func (w *s3Writer) discardCache() {
	defer w.releaseCache()

	if w.file == nil {
		return
	}

	file := w.file
	path := w.path
	w.file, w.path = nil, ""

	if err := errors.Join(file.Close(), w.fs.Remove(path)); err != nil && w.cache != nil {
		w.cache.logger.WarnContext(w.ctx, "failed to remove upload cache file", "key", w.key, "err", err)
	}
}

func (w *s3Writer) releaseCache() {
	if w.reserved > 0 && w.cache != nil {
		w.cache.release(w.reserved)
		w.reserved = 0
	}

	w.cacheSize = 0
}

// stop closes the pipe and waits for the upload to finish. When abort is set,
// it cancels the upload and discards the object.
func (w *s3Writer) stop(abort bool) (minio.UploadInfo, error) {
	if w.state != writerUploading && w.state != writerClosing {
		return minio.UploadInfo{}, nil
	}

	if abort {
		// Do not cancel the context: PutObject must abort the multipart upload.
		_ = w.pipe.CloseWithError(ErrUploadAborted)
	} else {
		_ = w.pipe.Close()
	}

	w.wg.Wait()

	if abort && (errors.Is(w.uploadErr, ErrUploadAborted) || errors.Is(w.uploadErr, context.Canceled)) {
		return minio.UploadInfo{}, nil
	}

	return w.info, w.uploadErr
}

// Ensure s3Writer implements s3.Upload.
var _ s3.Upload = (*s3Writer)(nil)
