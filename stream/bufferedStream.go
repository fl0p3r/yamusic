package stream

import (
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	_BUFFERING_AMOUNT   = 32 * 1024
	_MAX_STREAM_RETRIES = 4
)

var errOutOfSize = errors.New("position is out of data size")

// ReconnectFunc opens a new stream starting at the given byte offset.
type ReconnectFunc func(offset int64) (io.ReadCloser, error)

type BufferedStream struct {
	source         io.ReadCloser
	reconnect      ReconnectFunc
	closedCh       chan struct{}
	closedChClosed bool
	closed         bool
	lastError      error
	readBuffer     []byte
	readIndex      int64
	totalSize      int64
	buffered       bool
	done           bool
	mux            sync.Mutex
	sourceMux      sync.Mutex
}

func NewBufferedStream(source io.ReadCloser, totalSize int64) *BufferedStream {
	return NewResumableBufferedStream(source, totalSize, nil)
}

func NewResumableBufferedStream(source io.ReadCloser, totalSize int64, reconnect ReconnectFunc) *BufferedStream {
	closedCh := make(chan struct{})
	rs := &BufferedStream{
		source:    source,
		reconnect: reconnect,
		totalSize: totalSize,
		closedCh:  closedCh,
	}

	go rs.bufferFrames(_BUFFERING_AMOUNT, closedCh)
	return rs
}

func (h *BufferedStream) Length() int64 {
	if h == nil {
		return 0
	}
	return h.totalSize
}

func (h *BufferedStream) Close() error {
	if h == nil {
		return nil
	}

	h.mux.Lock()
	h.closed = true
	h.readBuffer = nil
	h.stopBufferingLocked()
	var err error
	if !h.done && h.source != nil {
		err = h.source.Close()
		h.done = true
	}
	h.mux.Unlock()

	return err
}

func (h *BufferedStream) Read(dest []byte) (n int, err error) {
	if h == nil || len(dest) == 0 {
		return 0, nil
	}

	h.mux.Lock()
	if h.closed {
		h.mux.Unlock()
		return 0, io.EOF
	}

	if h.readIndex < int64(len(h.readBuffer)) {
		n, err = h.readFromBufferLocked(dest)
		h.mux.Unlock()
		return n, err
	}

	if h.buffered || h.done {
		if h.lastError != nil && h.lastError != io.EOF {
			err = h.lastError
		} else {
			err = io.EOF
		}
		h.mux.Unlock()
		return 0, err
	}
	h.mux.Unlock()

	// Need more bytes from source; serialize source reads without holding h.mux.
	h.sourceMux.Lock()
	defer h.sourceMux.Unlock()

	h.mux.Lock()
	if h.closed {
		h.mux.Unlock()
		return 0, io.EOF
	}
	if h.readIndex < int64(len(h.readBuffer)) {
		n, err = h.readFromBufferLocked(dest)
		h.mux.Unlock()
		return n, err
	}
	if h.buffered || h.done || h.source == nil {
		if h.lastError != nil && h.lastError != io.EOF {
			err = h.lastError
		} else {
			err = io.EOF
		}
		h.mux.Unlock()
		return 0, err
	}
	need := int((h.readIndex - int64(len(h.readBuffer))) + int64(len(dest)))
	src := h.source
	offset := int64(len(h.readBuffer))
	reconnect := h.reconnect
	h.mux.Unlock()

	tmp := make([]byte, need)
	rn, rerr := src.Read(tmp)
	if rerr != nil && rerr != io.EOF && rerr != http.ErrBodyReadAfterClose && reconnect != nil && rn == 0 {
		if newSrc, recErr := reconnect(offset); recErr == nil && newSrc != nil {
			_ = src.Close()
			h.mux.Lock()
			if !h.closed {
				h.source = newSrc
				h.lastError = nil
			} else {
				_ = newSrc.Close()
			}
			h.mux.Unlock()
			rn, rerr = newSrc.Read(tmp)
		}
	}

	h.mux.Lock()
	defer h.mux.Unlock()

	if h.closed {
		return 0, io.EOF
	}
	if rn > 0 {
		h.readBuffer = append(h.readBuffer, tmp[:rn]...)
	}

	if h.readIndex < int64(len(h.readBuffer)) {
		n, err = h.readFromBufferLocked(dest)
	}

	if rerr != nil {
		if rerr == http.ErrBodyReadAfterClose || rerr == io.EOF {
			h.stopBufferingLocked()
			if n == 0 {
				err = io.EOF
			}
		} else {
			h.lastError = rerr
			h.stopBufferingLocked()
			if n == 0 {
				err = rerr
			}
		}
	}

	return n, err
}

func (h *BufferedStream) readFromBufferLocked(dest []byte) (int, error) {
	readBufLen := int64(len(h.readBuffer))
	endIndex := h.readIndex + int64(len(dest))
	if endIndex > readBufLen {
		endIndex = readBufLen
	}
	n := copy(dest, h.readBuffer[h.readIndex:endIndex])
	h.readIndex += int64(n)

	if h.totalSize > 0 && h.readIndex >= h.totalSize {
		h.done = true
		if h.source != nil {
			_ = h.source.Close()
		}
		h.stopBufferingLocked()
		return n, io.EOF
	}
	return n, nil
}

func (h *BufferedStream) Seek(offset int64, whence int) (pos int64, err error) {
	if h == nil {
		return 0, errOutOfSize
	}

	h.mux.Lock()
	defer h.mux.Unlock()

	switch whence {
	case io.SeekStart:
		pos = offset
	case io.SeekCurrent:
		pos = h.readIndex + offset
	case io.SeekEnd:
		pos = h.totalSize + offset
	}

	if pos < 0 || pos > h.totalSize {
		pos = h.readIndex
		err = errOutOfSize
	} else {
		if pos == h.totalSize {
			h.done = true
		} else {
			h.done = false
		}
		h.readIndex = pos
	}

	return
}

func (h *BufferedStream) IsDone() bool {
	if h == nil {
		return false
	}
	h.mux.Lock()
	defer h.mux.Unlock()
	return h.done
}

func (h *BufferedStream) IsBuffered() bool {
	if h == nil {
		return false
	}
	h.mux.Lock()
	defer h.mux.Unlock()
	return h.buffered
}

func (h *BufferedStream) Progress() float64 {
	if h == nil || h.totalSize <= 0 {
		return 0
	}
	h.mux.Lock()
	defer h.mux.Unlock()
	return float64(h.readIndex) / float64(h.totalSize)
}

func (h *BufferedStream) BufferingProgress() float64 {
	if h == nil || h.totalSize <= 0 {
		return 0
	}
	h.mux.Lock()
	defer h.mux.Unlock()
	return float64(len(h.readBuffer)) / float64(h.totalSize)
}

func (h *BufferedStream) BufferAll() {
	if h == nil {
		return
	}

	h.sourceMux.Lock()
	defer h.sourceMux.Unlock()

	h.mux.Lock()
	if h.buffered || h.closed || h.source == nil {
		h.mux.Unlock()
		return
	}
	h.stopBufferingLocked()
	src := h.source
	h.mux.Unlock()

	newFrame, err := io.ReadAll(src)

	h.mux.Lock()
	defer h.mux.Unlock()
	if h.closed {
		return
	}
	if err != nil {
		h.lastError = err
		return
	}
	h.readBuffer = append(h.readBuffer, newFrame...)
	_ = src.Close()
}

func (h *BufferedStream) WriteTo(dest io.Writer) (int64, error) {
	if h == nil {
		return 0, nil
	}
	h.mux.Lock()
	buf := make([]byte, len(h.readBuffer))
	copy(buf, h.readBuffer)
	h.mux.Unlock()
	n, err := dest.Write(buf)
	return int64(n), err
}

func (h *BufferedStream) Error() error {
	if h == nil {
		return nil
	}
	h.mux.Lock()
	defer h.mux.Unlock()
	return h.lastError
}

func (h *BufferedStream) stopBufferingLocked() {
	h.buffered = true
	if !h.closedChClosed && h.closedCh != nil {
		close(h.closedCh)
		h.closedChClosed = true
	}
}

func (h *BufferedStream) bufferFrames(size int64, closedCh <-chan struct{}) {
	buf := make([]byte, size)
	retries := 0

	for {
		h.sourceMux.Lock()

		h.mux.Lock()
		if h.closed || h.buffered || h.source == nil || (h.totalSize > 0 && h.totalSize <= int64(len(h.readBuffer))) {
			h.stopBufferingLocked()
			h.mux.Unlock()
			h.sourceMux.Unlock()
			return
		}
		src := h.source
		reconnect := h.reconnect
		h.mux.Unlock()

		n, err := src.Read(buf)

		h.mux.Lock()
		if h.closed {
			h.mux.Unlock()
			h.sourceMux.Unlock()
			return
		}
		if n > 0 {
			h.readBuffer = append(h.readBuffer, buf[:n]...)
			retries = 0
		}
		if err == io.EOF || (h.totalSize > 0 && int64(len(h.readBuffer)) >= h.totalSize) {
			h.stopBufferingLocked()
			h.mux.Unlock()
			h.sourceMux.Unlock()
			return
		}
		if err != nil {
			offset := int64(len(h.readBuffer))
			if reconnect != nil && retries < _MAX_STREAM_RETRIES {
				retries++
				backoff := time.Duration(retries) * 500 * time.Millisecond
				h.mux.Unlock()

				_ = src.Close()
				select {
				case <-time.After(backoff):
				case <-closedCh:
					h.sourceMux.Unlock()
					return
				}

				newSrc, recErr := reconnect(offset)
				h.mux.Lock()
				if h.closed {
					if newSrc != nil {
						_ = newSrc.Close()
					}
					h.mux.Unlock()
					h.sourceMux.Unlock()
					return
				}
				if recErr == nil && newSrc != nil {
					h.source = newSrc
					h.lastError = nil
					h.mux.Unlock()
					h.sourceMux.Unlock()
					continue
				}
				if recErr != nil {
					err = recErr
				}
			}

			h.lastError = err
			h.stopBufferingLocked()
			h.mux.Unlock()
			h.sourceMux.Unlock()
			return
		}
		h.mux.Unlock()
		h.sourceMux.Unlock()
	}
}
