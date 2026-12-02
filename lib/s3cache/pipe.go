package s3cache

// This file adapts the buffering logic from github.com/termermc/writerat-pipe
// (MIT licensed). The original cannot wake a reader that is blocked waiting
// for more data when it is closed, which deadlocks any reader that asks for
// fixed-size parts.

import (
	"cmp"
	"errors"
	"io"
	"slices"
	"sync"
)

// pipeChunkSize is the allocation granularity of the write buffer.
const pipeChunkSize = 1 << 20

var (
	// ErrOffsetConsumed is returned when a write targets bytes that were already
	// streamed to the reader.
	ErrOffsetConsumed = errors.New("write offset already streamed")
	// ErrNegativeOffset is returned when a write targets a negative offset.
	ErrNegativeOffset = errors.New("negative write offset")
)

type span struct {
	start int64
	end   int64
}

// writeAtPipe buffers random-access writes and serves them as one sequential
// stream. Writes may happen at any offset and in any order.
type writeAtPipe struct {
	mu      sync.Mutex
	cond    *sync.Cond
	chunks  map[int64][]byte
	pending []span
	tip     int64
	size    int64
	read    int64
	closed  bool
	err     error
}

func newWriteAtPipe() *writeAtPipe {
	p := &writeAtPipe{chunks: map[int64][]byte{}}
	p.cond = sync.NewCond(&p.mu)

	return p
}

// WriteAt implements io.WriterAt.
func (p *writeAtPipe) WriteAt(b []byte, off int64) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return 0, io.ErrClosedPipe
	}

	if off < 0 {
		return 0, ErrNegativeOffset
	}

	if off < p.read {
		return 0, ErrOffsetConsumed
	}

	total := 0

	for len(b) > 0 {
		base := off - off%pipeChunkSize

		chunk, ok := p.chunks[base]
		if !ok {
			chunk = make([]byte, pipeChunkSize)
			p.chunks[base] = chunk
		}

		n := copy(chunk[off-base:], b)
		p.add(off, off+int64(n))

		if end := off + int64(n); end > p.size {
			p.size = end
		}

		total += n
		b = b[n:]
		off += int64(n)
	}

	p.cond.Broadcast()

	return total, nil
}

// Read implements io.Reader.
func (p *writeAtPipe) Read(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	for {
		if p.err != nil {
			return 0, p.err
		}

		if p.read < p.tip {
			base := p.read - p.read%pipeChunkSize
			n := min(int64(len(b)), p.tip-p.read, base+pipeChunkSize-p.read)
			copy(b, p.chunks[base][p.read-base:p.read-base+n])
			p.read += n

			if p.read == base+pipeChunkSize {
				delete(p.chunks, base)
			}

			return int(n), nil
		}

		if p.closed {
			return 0, io.EOF
		}

		p.cond.Wait()
	}
}

// Close lets the reader drain the buffered bytes and then return EOF.
func (p *writeAtPipe) Close() error { return p.CloseWithError(nil) }

// CloseWithError lets the reader drain the buffered bytes and then return err.
func (p *writeAtPipe) CloseWithError(err error) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return nil
	}

	p.closed = true
	p.err = err
	p.cond.Broadcast()

	return nil
}

// Size returns the highest offset written.
func (p *writeAtPipe) Size() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.size
}

// Contiguous returns the length of the written prefix.
func (p *writeAtPipe) Contiguous() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.tip
}

// add records [start, end) and extends the contiguous prefix.
func (p *writeAtPipe) add(start, end int64) {
	if start <= p.tip {
		p.tip = max(p.tip, end)
	} else {
		p.pending = append(p.pending, span{start, end})
	}

	slices.SortFunc(p.pending, func(a, b span) int { return cmp.Compare(a.start, b.start) })

	merged := p.pending[:0]
	for _, s := range p.pending {
		if len(merged) > 0 && s.start <= merged[len(merged)-1].end {
			merged[len(merged)-1].end = max(merged[len(merged)-1].end, s.end)
		} else {
			merged = append(merged, s)
		}
	}

	p.pending = merged

	for len(p.pending) > 0 && p.pending[0].start <= p.tip {
		p.tip = max(p.tip, p.pending[0].end)
		p.pending = p.pending[1:]
	}
}
