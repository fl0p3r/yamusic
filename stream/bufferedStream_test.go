package stream

import (
	"bytes"
	"errors"
	"io"
	"sync"
	"testing"
	"time"
)

type blockingReader struct {
	unblock chan struct{}
	once    sync.Once
}

func (b *blockingReader) Read(p []byte) (int, error) {
	<-b.unblock
	return 0, io.EOF
}

func (b *blockingReader) Close() error {
	b.once.Do(func() {
		close(b.unblock)
	})
	return nil
}

type errorAfterNReader struct {
	data []byte
	pos  int
	err  error
}

func (e *errorAfterNReader) Read(p []byte) (int, error) {
	if e.pos < len(e.data) {
		n := copy(p, e.data[e.pos:])
		e.pos += n
		return n, nil
	}
	return 0, e.err
}

func (e *errorAfterNReader) Close() error { return nil }

func TestBufferedStreamCloseDoesNotDeadlockOnStalledSource(t *testing.T) {
	br := &blockingReader{unblock: make(chan struct{})}
	bs := NewBufferedStream(br, 1024)

	// Give bufferFrames a moment to enter br.Read().
	time.Sleep(20 * time.Millisecond)

	done := make(chan struct{})
	go func() {
		_ = bs.Close()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("BufferedStream.Close() deadlocked while source.Read was blocked")
	}
}

func TestBufferedStreamStopsOnSourceError(t *testing.T) {
	sentinel := errors.New("network reset")
	er := &errorAfterNReader{data: []byte("hello"), err: sentinel}
	bs := NewBufferedStream(er, 100)
	defer bs.Close()

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if bs.IsBuffered() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !bs.IsBuffered() {
		t.Fatal("expected BufferedStream to stop buffering after source error")
	}
	if !errors.Is(bs.Error(), sentinel) {
		t.Fatalf("expected error %v, got %v", sentinel, bs.Error())
	}
}

func TestBufferedStreamReadSeekAndWriteTo(t *testing.T) {
	payload := []byte("0123456789abcdef")
	src := io.NopCloser(bytes.NewReader(payload))
	bs := NewBufferedStream(src, int64(len(payload)))
	defer bs.Close()

	buf := make([]byte, 6)
	n, err := bs.Read(buf)
	if err != nil && err != io.EOF {
		t.Fatalf("unexpected read error: %v", err)
	}
	if string(buf[:n]) != "012345" {
		t.Fatalf("expected '012345', got %q", string(buf[:n]))
	}

	pos, err := bs.Seek(2, io.SeekStart)
	if err != nil || pos != 2 {
		t.Fatalf("unexpected seek result: pos=%d err=%v", pos, err)
	}
	n, err = bs.Read(buf[:4])
	if err != nil && err != io.EOF {
		t.Fatalf("unexpected read after seek: %v", err)
	}
	if string(buf[:n]) != "2345" {
		t.Fatalf("expected '2345', got %q", string(buf[:n]))
	}
}

func TestResumableBufferedStreamReconnectsOnReset(t *testing.T) {
	first := &errorAfterNReader{
		data: []byte("hello "),
		err:  errors.New("read: connection reset by peer"),
	}
	var gotOffset int64
	bs := NewResumableBufferedStream(first, 11, func(offset int64) (io.ReadCloser, error) {
		gotOffset = offset
		return io.NopCloser(bytes.NewReader([]byte("world"))), nil
	})
	defer bs.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if bs.IsBuffered() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !bs.IsBuffered() {
		t.Fatal("expected stream to finish buffering after reconnect")
	}
	if gotOffset != 6 {
		t.Fatalf("expected reconnect at offset 6, got %d", gotOffset)
	}
	if bs.Error() != nil {
		t.Fatalf("expected nil error after successful reconnect, got %v", bs.Error())
	}
	var out bytes.Buffer
	if _, err := bs.WriteTo(&out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "hello world" {
		t.Fatalf("expected 'hello world', got %q", out.String())
	}
}
