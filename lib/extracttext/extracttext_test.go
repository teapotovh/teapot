package extracttext

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractUnsupported(t *testing.T) {
	t.Parallel()

	zipData := newZip(t, map[string]string{"file.txt": "hello"})

	tests := map[string][]byte{
		"empty":  nil,
		"png":    []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"),
		"zip":    zipData,
		"binary": {0x00, 0x01, 0x02, 0xff},
	}

	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			passages, err := NewExtractText().Extract(bytes.NewReader(data))
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrUnsupported)
			assert.Nil(t, passages)
		})
	}
}

func TestExtractUnsupportedIsStreaming(t *testing.T) {
	t.Parallel()

	reader := &countingReader{data: bytes.Repeat([]byte{0x00}, 1<<20)}
	passages, err := NewExtractText().Extract(reader)
	require.ErrorIs(t, err, ErrUnsupported)
	assert.Nil(t, passages)
	assert.LessOrEqual(t, reader.read, detectionSize)
}

func TestExtractReadError(t *testing.T) {
	t.Parallel()

	passages, err := NewExtractText().Extract(errorReader{})
	require.Error(t, err)
	assert.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, passages)
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) {
	return 0, assert.AnError
}

type countingReader struct {
	data []byte
	read int
}

func (r *countingReader) Read(buffer []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}

	count := copy(buffer, r.data)
	r.data = r.data[count:]
	r.read += count

	return count, nil
}

func assertPassages(t *testing.T, expected, actual []Passage) {
	t.Helper()

	require.Len(t, actual, len(expected))

	for i := range expected {
		assert.Equal(t, expected[i].Text, actual[i].Text)
		assert.Equal(t, expected[i].Page, actual[i].Page)
		assert.Equal(t, expected[i].Rect, actual[i].Rect)
	}
}
