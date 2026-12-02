package s3cache

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteAtPipeRead(t *testing.T) {
	t.Parallel()

	pipe := newWriteAtPipe()

	_, err := pipe.WriteAt([]byte("world"), 6)
	require.NoError(t, err)

	_, err = pipe.WriteAt([]byte("hello "), 0)
	require.NoError(t, err)

	require.NoError(t, pipe.Close())

	data, err := io.ReadAll(pipe)
	require.NoError(t, err)
	assert.Equal(t, "hello world", string(data))
}

func TestWriteAtPipeCloseWakesReader(t *testing.T) {
	t.Parallel()

	pipe := newWriteAtPipe()

	_, err := pipe.WriteAt([]byte("hello"), 0)
	require.NoError(t, err)

	done := make(chan []byte, 1)

	go func() {
		data, _ := io.ReadAll(pipe)
		done <- data
	}()

	require.NoError(t, pipe.Close())

	assert.Equal(t, "hello", string(<-done))
}

func TestWriteAtPipeCloseWithError(t *testing.T) {
	t.Parallel()

	pipe := newWriteAtPipe()

	_, err := pipe.WriteAt([]byte("hello"), 0)
	require.NoError(t, err)

	require.NoError(t, pipe.CloseWithError(ErrUploadAborted))

	_, err = io.ReadAll(pipe)
	assert.ErrorIs(t, err, ErrUploadAborted)
}

func TestWriteAtPipeNegativeOffset(t *testing.T) {
	t.Parallel()

	pipe := newWriteAtPipe()

	_, err := pipe.WriteAt([]byte("x"), -1)
	assert.ErrorIs(t, err, ErrNegativeOffset)

	require.NoError(t, pipe.Close())
}

func TestWriteAtPipeOffsetConsumed(t *testing.T) {
	t.Parallel()

	pipe := newWriteAtPipe()

	_, err := pipe.WriteAt([]byte("hello"), 0)
	require.NoError(t, err)

	buf := make([]byte, 2)
	_, err = io.ReadFull(pipe, buf)
	require.NoError(t, err)

	_, err = pipe.WriteAt([]byte("x"), 0)
	assert.ErrorIs(t, err, ErrOffsetConsumed)

	require.NoError(t, pipe.Close())
}

func TestWriteAtPipeGap(t *testing.T) {
	t.Parallel()

	pipe := newWriteAtPipe()

	_, err := pipe.WriteAt([]byte("tail"), 8)
	require.NoError(t, err)
	assert.EqualValues(t, 12, pipe.Size())
	assert.EqualValues(t, 0, pipe.Contiguous())

	_, err = pipe.WriteAt([]byte("head"), 0)
	require.NoError(t, err)
	assert.EqualValues(t, 4, pipe.Contiguous())

	require.NoError(t, pipe.Close())

	data, err := io.ReadAll(pipe)
	require.NoError(t, err)
	assert.Equal(t, "head", string(data))
}
