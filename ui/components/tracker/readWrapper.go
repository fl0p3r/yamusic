package tracker

import (
	"io"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	mp3 "github.com/dece2183/go-stream-mp3"
	"github.com/dece2183/yamusic-tui/log"
	"github.com/dece2183/yamusic-tui/stream"
)

const (
	_PROGRESS_UPDATE_PERIOD = 850 * time.Millisecond
)

type readWrapper struct {
	program        *tea.Program
	decoder        *mp3.Decoder
	trackBuffer    *stream.BufferedStream
	trackBuffered  bool
	trackDone      bool
	lastUpdateTime time.Time
}

func (w *readWrapper) NewReader(reader *stream.BufferedStream) error {
	w.trackBuffered = false
	w.trackDone = false
	w.trackBuffer = reader
	w.decoder = nil
	if reader == nil {
		return io.EOF
	}
	dec, err := mp3.NewDecoder(w.trackBuffer)
	if err != nil {
		log.Print(log.LVL_ERROR, "failed to create mp3 decoder: %s", err)
		return err
	}

	w.decoder = dec
	w.lastUpdateTime = time.Now()
	return nil
}

func (w *readWrapper) Close() {
	if w.decoder != nil {
		w.decoder.Seek(0, io.SeekStart)
		w.decoder = nil
	}

	if w.trackBuffer != nil {
		w.trackBuffer.Close()
		w.trackBuffer = nil
	}
}

func (w *readWrapper) Read(dest []byte) (n int, err error) {
	if w.trackBuffer == nil || w.decoder == nil {
		err = io.EOF
		return
	}

	n, err = w.decoder.Read(dest)
	if err != nil && err != io.EOF {
		if w.trackBuffer.Error() != nil {
			err = w.trackBuffer.Error()
			log.Print(log.LVL_ERROR, "buffering error: %s", err)
			go w.program.Send(STOP)
			return
		}
		// bypass mp3 decoding error after rewinding
		log.Print(log.LVL_WARNIGN, "mp3 decoding error: %s", err)
		err = nil
	}

	if w.trackBuffer.IsBuffered() && !w.trackBuffered {
		w.trackBuffered = true
		go w.program.Send(BUFFERING_COMPLETE)
	}

	if (w.trackBuffer.IsDone() || (err == io.EOF && w.trackBuffer.Error() == nil)) && !w.trackDone {
		w.trackDone = true
		w.decoder.Seek(0, io.SeekStart)
		w.trackBuffer.Close()
		go w.program.Send(TRACK_FINISHED)
	} else if !w.trackDone && time.Since(w.lastUpdateTime) > _PROGRESS_UPDATE_PERIOD {
		w.lastUpdateTime = time.Now()
		fraction := ProgressControl(w.trackBuffer.Progress())
		go w.program.Send(fraction)
	}

	return
}

func (w *readWrapper) Seek(offset int64, whence int) (int64, error) {
	if w.decoder == nil {
		return 0, io.EOF
	}
	w.lastUpdateTime = time.Now()
	return w.decoder.Seek(offset, whence)
}

func (w *readWrapper) Length() int64 {
	if w.trackBuffer == nil {
		return 0
	}
	return w.trackBuffer.Length()
}

func (w *readWrapper) Progress() float64 {
	if w.trackBuffer == nil {
		return 0
	}
	return w.trackBuffer.Progress()
}
