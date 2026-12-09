package api

import (
	"context"
	"io"
	"sync/atomic"
	"time"
)

// TimeLimitedReader cancels ctx if a single Read call blocks longer than timeout.
type TimeLimitedReader struct {
	timeout time.Duration
	cancel  context.CancelFunc
	body    io.ReadCloser
	closed  atomic.Bool
}

func NewTimeLimitedReader(r io.ReadCloser, ctx context.Context, ctxCancel context.CancelFunc, timeout time.Duration) *TimeLimitedReader {
	return &TimeLimitedReader{
		timeout: timeout,
		cancel:  ctxCancel,
		body:    r,
	}
}

func (r *TimeLimitedReader) Read(dest []byte) (int, error) {
	if r.closed.Load() {
		return 0, io.EOF
	}
	timer := time.AfterFunc(r.timeout, func() {
		r.cancel()
	})
	n, err := r.body.Read(dest)
	timer.Stop()
	return n, err
}

func (r *TimeLimitedReader) Close() error {
	r.closed.Store(true)
	r.cancel()
	return r.body.Close()
}
