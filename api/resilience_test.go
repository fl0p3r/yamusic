package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type slowReader struct {
	ctx context.Context
}

func (s *slowReader) Read(p []byte) (int, error) {
	<-s.ctx.Done()
	return 0, s.ctx.Err()
}

func (s *slowReader) Close() error { return nil }

func TestTimeLimitedReaderCancelsStalledReadAndSurvivesIdle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tlr := NewTimeLimitedReader(&slowReader{ctx: ctx}, ctx, cancel, 60*time.Millisecond)
	defer tlr.Close()

	// Idle (paused) longer than timeout must NOT cancel ctx.
	time.Sleep(100 * time.Millisecond)
	if ctx.Err() != nil {
		t.Fatalf("expected ctx to remain active while idle, got %v", ctx.Err())
	}

	// Blocked Read longer than timeout MUST cancel ctx.
	buf := make([]byte, 8)
	_, err := tlr.Read(buf)
	if err == nil {
		t.Fatal("expected error when Read stalled")
	}
	if ctx.Err() == nil {
		t.Fatal("expected ctx to be canceled after stalled Read")
	}
}

func TestNilClientMethodsDoNotPanic(t *testing.T) {
	var c *YaMusicClient

	if _, err := c.Tracks([]string{"1"}); err == nil {
		t.Fatal("expected error for nil client Tracks")
	}
	if _, err := c.TrackDownloadInfo("1"); err == nil {
		t.Fatal("expected error for nil client TrackDownloadInfo")
	}
	if _, err := c.TrackLyricsRequest("1"); err == nil {
		t.Fatal("expected error for nil client TrackLyricsRequest")
	}
	if _, err := c.RotorNewSessionSeeds([]string{"user:onyourwave"}); err == nil {
		t.Fatal("expected error for nil client RotorNewSessionSeeds")
	}
	if _, err := c.RotorSessionTracks("s", nil, []Track{{Id: "1"}}); err == nil {
		t.Fatal("expected error for nil client RotorSessionTracks")
	}
	if _, err := c.Album(1, true); err == nil {
		t.Fatal("expected error for nil client Album")
	}
	if err := c.LikeTrack("1"); err == nil {
		t.Fatal("expected error for nil client LikeTrack")
	}
	if err := c.RotorSessionFeedback("s", nil); err != nil {
		t.Fatalf("expected nil error for nil client feedback, got %v", err)
	}
}

func TestProcessRequestReturnsDecodeErrorOnTruncatedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"result": {"broken": `)
	}))
	defer srv.Close()

	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = proccessRequest[map[string]any](req)
	if err == nil {
		t.Fatal("expected decode error for truncated JSON")
	}
}

func TestProcessRequestToleratesUnmarshalTypeError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"result": {"id": 12345, "title": "Track Title", "labels": [{"id": 999, "name": "Label"}]}}`)
	}))
	defer srv.Close()

	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}

	res, _, err := proccessRequest[Album](req)
	if err != nil {
		t.Fatalf("expected nil error on field type mismatch, got %v", err)
	}
	if res.Title != "Track Title" {
		t.Fatalf("expected Title 'Track Title', got %q", res.Title)
	}
}
