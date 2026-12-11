package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	_UNCENSORED_LIST_V1_URL = "https://raw.githubusercontent.com/Hazzz895/FckCensorData/main/list.json"
	_UNCENSORED_LIST_V2_URL = "https://raw.githubusercontent.com/fcensor-data/FkCensorData/main/list_v2.json"
	_UNCENSORED_CACHE_TTL   = 12 * time.Hour
)

var (
	uncensoredMu      sync.RWMutex
	uncensoredTracks  = make(map[string]string)
	uncensoredLoading bool
	uncensoredHTTP    = &http.Client{Timeout: 15 * time.Second}
	uncensoredStream  = &http.Client{
		Transport: &http.Transport{
			DialContext: (&net.Dialer{
				Timeout:   _DIAL_TIMEOUT,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   _TLS_TIMEOUT,
			ResponseHeaderTimeout: _RESPONSE_TIMEOUT,
			IdleConnTimeout:       30 * time.Second,
		},
	}
)

type uncensoredCacheFile struct {
	UpdatedAt int64             `json:"updatedAt"`
	Tracks    map[string]string `json:"tracks"`
}

func uncensoredCachePath() string {
	return filepath.Join(os.TempDir(), "yamusic-tui", "uncensored_catalog.json")
}

// InitUncensoredCatalog loads the uncensored track catalog from local cache or GitHub in background.
func InitUncensoredCatalog() {
	uncensoredMu.Lock()
	if uncensoredLoading {
		uncensoredMu.Unlock()
		return
	}
	uncensoredLoading = true
	uncensoredMu.Unlock()

	defer func() {
		uncensoredMu.Lock()
		uncensoredLoading = false
		uncensoredMu.Unlock()
	}()

	cachePath := uncensoredCachePath()
	if data, err := os.ReadFile(cachePath); err == nil {
		var cf uncensoredCacheFile
		if json.Unmarshal(data, &cf) == nil && len(cf.Tracks) > 0 {
			uncensoredMu.Lock()
			uncensoredTracks = cf.Tracks
			uncensoredMu.Unlock()
			if time.Since(time.Unix(cf.UpdatedAt, 0)) < _UNCENSORED_CACHE_TTL {
				return
			}
		}
	}

	merged := make(map[string]string, 3000)

	// 1. Load legacy list.json
	if v1, err := fetchUncensoredV1(); err == nil {
		for k, u := range v1 {
			merged[k] = u
		}
	}

	// 2. Load v2 list_v2.json (higher priority)
	if v2, err := fetchUncensoredV2(); err == nil {
		for k, u := range v2 {
			merged[k] = u
		}
	}

	if len(merged) == 0 {
		return
	}

	uncensoredMu.Lock()
	uncensoredTracks = merged
	uncensoredMu.Unlock()

	_ = os.MkdirAll(filepath.Dir(cachePath), 0755)
	if encoded, err := json.Marshal(uncensoredCacheFile{
		UpdatedAt: time.Now().Unix(),
		Tracks:    merged,
	}); err == nil {
		_ = os.WriteFile(cachePath, encoded, 0644)
	}
}

func fetchUncensoredV1() (map[string]string, error) {
	resp, err := uncensoredHTTP.Get(_UNCENSORED_LIST_V1_URL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("v1 status %d", resp.StatusCode)
	}

	var parsed struct {
		Tracks map[string]string `json:"tracks"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	res := make(map[string]string, len(parsed.Tracks))
	for id, u := range parsed.Tracks {
		if id != "" && strings.HasPrefix(u, "https://raw.githubusercontent.com/") {
			res[id] = u
		}
	}
	return res, nil
}

func fetchUncensoredV2() (map[string]string, error) {
	resp, err := uncensoredHTTP.Get(_UNCENSORED_LIST_V2_URL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("v2 status %d", resp.StatusCode)
	}

	var parsed struct {
		Sources []struct {
			TracksStorages []struct {
				URLTemplate string `json:"urlTemplate"`
				TrackIds    []struct {
					ID json.RawMessage `json:"id"`
				} `json:"trackIds"`
			} `json:"tracksStorages"`
		} `json:"sources"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}

	res := make(map[string]string, 2600)
	for _, src := range parsed.Sources {
		for _, st := range src.TracksStorages {
			tmpl := strings.TrimSpace(st.URLTemplate)
			if tmpl == "" {
				continue
			}
			if !strings.HasPrefix(tmpl, "https://") {
				tmpl = "https://" + strings.TrimPrefix(tmpl, "//")
			}
			if !strings.HasPrefix(tmpl, "https://raw.githubusercontent.com/") {
				continue
			}
			for _, t := range st.TrackIds {
				id := strings.TrimSpace(string(t.ID))
				if unquoted, err := strconv.Unquote(id); err == nil {
					id = unquoted
				}
				if id == "" || strings.HasPrefix(id, "6000000") {
					continue
				}
				res[id] = strings.ReplaceAll(tmpl, "%%", id)
			}
		}
	}
	return res, nil
}

// GetUncensoredTrackURL returns the raw GitHub MP3 URL if the track is present in the uncensored catalog.
func GetUncensoredTrackURL(trackId string) (string, bool) {
	if trackId == "" {
		return "", false
	}
	uncensoredMu.RLock()
	u, ok := uncensoredTracks[trackId]
	uncensoredMu.RUnlock()
	return u, ok
}

// UncensoredCatalogSize returns the number of tracks in the loaded uncensored catalog.
func UncensoredCatalogSize() int {
	uncensoredMu.RLock()
	n := len(uncensoredTracks)
	uncensoredMu.RUnlock()
	return n
}

// DownloadUncensoredTrack downloads an MP3 stream from the uncensored catalog URL.
func DownloadUncensoredTrack(rawURL string) (io.ReadCloser, int64, error) {
	return DownloadUncensoredTrackFromOffset(rawURL, 0)
}

// DownloadUncensoredTrackFromOffset downloads an MP3 stream from the uncensored catalog URL starting at byte offset.
func DownloadUncensoredTrackFromOffset(rawURL string, offset int64) (io.ReadCloser, int64, error) {
	if !strings.HasPrefix(rawURL, "https://raw.githubusercontent.com/") {
		return nil, 0, errors.New("disallowed uncensored track url")
	}
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		cancel()
		return nil, 0, err
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := uncensoredStream.Do(req)
	if err != nil {
		uncensoredStream.CloseIdleConnections()
		resp, err = uncensoredStream.Do(req)
		if err != nil {
			cancel()
			return nil, 0, err
		}
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		cancel()
		return nil, 0, fmt.Errorf("uncensored track HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength <= 0 {
		resp.Body.Close()
		cancel()
		return nil, 0, errors.New("unknown content length")
	}
	reader := NewTimeLimitedReader(resp.Body, ctx, cancel, _TRACK_READ_TIMEOUT)
	if offset > 0 && resp.StatusCode == http.StatusOK {
		if _, derr := io.CopyN(io.Discard, reader, offset); derr != nil {
			reader.Close()
			return nil, 0, derr
		}
	}
	totalLen := resp.ContentLength
	if resp.StatusCode == http.StatusPartialContent {
		totalLen += offset
	}
	return reader, totalLen, nil
}
