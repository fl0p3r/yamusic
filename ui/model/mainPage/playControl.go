package mainpage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	_ "image/jpeg"
	_ "image/png"

	"github.com/bogem/id3v2/v2"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/dece2183/yamusic-tui/api"
	"github.com/dece2183/yamusic-tui/cache"
	"github.com/dece2183/yamusic-tui/config"
	"github.com/dece2183/yamusic-tui/log"
	"github.com/dece2183/yamusic-tui/stream"
	"github.com/dece2183/yamusic-tui/ui/components/playlist"
	"github.com/dece2183/yamusic-tui/ui/components/tracker"
	"github.com/dece2183/yamusic-tui/ui/components/tracklist"
	"github.com/dece2183/yamusic-tui/ui/helpers"
	"github.com/dece2183/yamusic-tui/ui/style"
)

const (
	_TRACK_DOWNLOAD_TRIES     = 3
	_TRACK_FINISHED_THRESHOLD = 0.8
)

type trackLoadedMsg struct {
	seq            uint64
	track          *api.Track
	stream         *stream.BufferedStream
	lyrics         []api.LyricPair
	coverData      *coverRenderData
	usedUncensored bool
	fromCache      bool
	lyricsErr      bool
	err            error
}

type rotorTracksMsg struct {
	pl     *playlist.Item
	tracks api.StationTracks
	err    error
}

func (m *Model) feedbackOnTrack(batch string) *api.RotorFeedback {
	currTrack := m.tracker.CurrentTrack()
	if currTrack == nil {
		return nil
	}
	var evType api.TrackEventType
	if m.tracker.Progress() > _TRACK_FINISHED_THRESHOLD {
		evType = api.EV_TRACK_FINISHED
	} else {
		evType = api.EV_TRACK_SKIPED
	}
	ev := api.NewTrackFeedbackEvent(evType, currTrack, m.tracker.Playtime().Seconds())
	fb := api.NewFeedback(batch, ev)
	log.Print(log.LVL_INFO, "feedback event sended: "+ev.Type+" track: "+currTrack.Title)
	return fb
}

func (m *Model) rotateTracks(pl *playlist.Item) tea.Cmd {
	if pl == nil || !pl.Rotor || m.client == nil {
		return nil
	}
	client := m.client
	sessionId := pl.SessionId
	tracksCopy := make([]api.Track, len(pl.Tracks))
	copy(tracksCopy, pl.Tracks)

	return func() tea.Msg {
		suggestedTracks, err := client.RotorSessionTracks(sessionId, []*api.RotorFeedback{}, tracksCopy)
		return rotorTracksMsg{
			pl:     pl,
			tracks: suggestedTracks,
			err:    err,
		}
	}
}

func (m *Model) handleRotorTracksMsg(msg rotorTracksMsg) {
	if msg.err != nil {
		log.Print(log.LVL_ERROR, "failed to obtain more rotor tracks: %s", msg.err)
		m.tracker.ShowError("next track obtain failure")
		return
	}
	if msg.pl == nil || len(msg.tracks.Sequence) == 0 {
		return
	}

	pl := msg.pl
	pl.SessionBatch = msg.tracks.BatchId
	newTrack := msg.tracks.Sequence[0].Track
	pl.Tracks = append(pl.Tracks, newTrack)

	items := m.playlists.Items()
	if m.currentPlaylistIndex >= 0 && m.currentPlaylistIndex < len(items) && items[m.currentPlaylistIndex].IsSame(pl) {
		m.playQueue = pl.Tracks
	}

	if sel := m.playlists.SelectedItem(); sel != nil && sel.IsSame(pl) {
		tackItems := m.tracklist.Items()
		if len(tackItems) > 0 {
			lastTrack := tackItems[len(tackItems)-1]
			lastTrack.IsSuggestion = false
			m.tracklist.SetItem(len(tackItems)-1, lastTrack)
		}
		m.tracklist.InsertItem(-1, tracklist.Item{
			Track:        &pl.Tracks[len(pl.Tracks)-1],
			Artists:      helpers.ArtistList(newTrack.Artists),
			IsSuggestion: true,
		})
	}
}

func (m *Model) prevTrack() tea.Cmd {
	if len(m.playQueue) == 0 || m.playQueueTrackIndex == 0 {
		m.playSeq++
		m.Send(tracker.STOP)
		return nil
	}

	m.playQueueTrackIndex--
	for m.playQueueTrackIndex > 0 && !m.playQueue[m.playQueueTrackIndex].Available {
		m.playQueueTrackIndex--
	}

	if m.currentPlaylistIndex >= 0 && m.currentPlaylistIndex < len(m.playlists.Items()) {
		m.indicateCurrentTrackPlaying(false)
		currentPlaylist := m.playlists.Items()[m.currentPlaylistIndex]
		if currentPlaylist.Rotor && m.tracker.IsPlaying() && m.client != nil {
			go m.client.RotorSessionFeedback(currentPlaylist.SessionId, m.feedbackOnTrack(currentPlaylist.SessionBatch))
		}

		selectedPlaylist := m.playlists.SelectedItem()
		shouldFollow := currentPlaylist.IsSame(selectedPlaylist) && m.tracklist.Index() == currentPlaylist.CurrentTrack
		currentPlaylist.CurrentTrack = m.playQueueTrackIndex
		if shouldFollow {
			m.tracklist.Select(currentPlaylist.CurrentTrack)
			currentPlaylist.SelectedTrack = currentPlaylist.CurrentTrack
		}

		m.playlists.SetItem(m.currentPlaylistIndex, currentPlaylist)
	}

	track := &m.playQueue[m.playQueueTrackIndex]
	if !track.Available {
		m.playSeq++
		m.Send(tracker.STOP)
		return nil
	}

	return m.playTrack(track)
}

func (m *Model) nextTrack() tea.Cmd {
	if len(m.playQueue) == 0 {
		m.playSeq++
		m.Send(tracker.STOP)
		return nil
	}

	m.playQueueTrackIndex++
	for m.playQueueTrackIndex < len(m.playQueue)-1 && !m.playQueue[m.playQueueTrackIndex].Available {
		m.playQueueTrackIndex++
	}

	var rotateCmd tea.Cmd
	if m.currentPlaylistIndex >= 0 && m.currentPlaylistIndex < len(m.playlists.Items()) {
		m.indicateCurrentTrackPlaying(false)
		currentPlaylist := m.playlists.Items()[m.currentPlaylistIndex]
		if currentPlaylist.Rotor && m.tracker.IsPlaying() && m.client != nil {
			go m.client.RotorSessionFeedback(currentPlaylist.SessionId, m.feedbackOnTrack(currentPlaylist.SessionBatch))
		}

		selectedPlaylist := m.playlists.SelectedItem()
		shouldFollow := currentPlaylist.IsSame(selectedPlaylist) && m.tracklist.Index() == currentPlaylist.CurrentTrack
		currentPlaylist.CurrentTrack = m.playQueueTrackIndex
		if shouldFollow {
			m.tracklist.Select(currentPlaylist.CurrentTrack)
			currentPlaylist.SelectedTrack = currentPlaylist.CurrentTrack
		}

		if currentPlaylist.CurrentTrack == len(m.playQueue)-1 {
			rotateCmd = m.rotateTracks(currentPlaylist)
		}

		m.playlists.SetItem(m.currentPlaylistIndex, currentPlaylist)
	}

	if m.playQueueTrackIndex >= len(m.playQueue) {
		if m.tracker.RepeatMode() == "all" && len(m.playQueue) > 0 {
			m.playQueueTrackIndex = 0
			if m.currentPlaylistIndex >= 0 && m.currentPlaylistIndex < len(m.playlists.Items()) {
				currentPlaylist := m.playlists.Items()[m.currentPlaylistIndex]
				currentPlaylist.CurrentTrack = 0
				currentPlaylist.SelectedTrack = 0
				m.playlists.SetItem(m.currentPlaylistIndex, currentPlaylist)
				if currentPlaylist.IsSame(m.playlists.SelectedItem()) {
					m.tracklist.Select(0)
				}
			}
			track := &m.playQueue[0]
			if track.Available {
				return tea.Batch(rotateCmd, m.playTrack(track))
			}
		}
		m.playQueueTrackIndex = 0
		m.playSeq++
		m.Send(tracker.STOP)
		return rotateCmd
	}

	track := &m.playQueue[m.playQueueTrackIndex]
	if !track.Available {
		m.playSeq++
		m.Send(tracker.STOP)
		return rotateCmd
	}

	return tea.Batch(rotateCmd, m.playTrack(track))
}

func (m *Model) playTrack(track *api.Track) tea.Cmd {
	m.tracker.Stop()
	m.playSeq++
	seq := m.playSeq

	client := m.client
	coverPath := m.coverFilePath(track)
	metadataPath := m.metadataFilePath()
	showCover := config.Current.ShowCover
	uncensored := config.Current.Uncensored
	sidePanelWidth := style.SidePanelWidth
	trackCopy := *track

	return func() tea.Msg {
		var (
			wg sync.WaitGroup

			coverType  string
			coverBytes []byte
			coverData  *coverRenderData

			lyrics    []api.LyricPair
			lyricsErr bool

			trackReader    io.ReadCloser
			trackSize      int64
			trackFromCache bool
			usedUncensored bool
			uncensoredURL  string
			downloadErr    error
		)

		wg.Add(1)
		go func() {
			defer wg.Done()
			if coverPath == "" {
				return
			}
			coverFile, ferr := os.OpenFile(coverPath, os.O_CREATE|os.O_RDWR, 0755)
			if ferr != nil {
				log.Print(log.LVL_WARNIGN, "unable to open cover file [%s]: %s", coverPath, ferr)
				return
			}
			defer coverFile.Close()
			stat, serr := coverFile.Stat()
			if serr != nil || stat.Size() == 0 {
				cType, derr := api.DownloadTrackCover(coverFile, &trackCopy, 200)
				if derr != nil {
					log.Print(log.LVL_WARNIGN, "unable to download track [%s] cover: %s", trackCopy.Id, derr)
					return
				}
				coverType = cType
				coverFile.Sync()
				if s, err := coverFile.Stat(); err == nil && s.Size() > 0 {
					buf := make([]byte, s.Size())
					coverFile.Seek(0, io.SeekStart)
					coverFile.Read(buf)
					coverBytes = buf
				}
			}
			if showCover {
				coverData = buildCoverRenderData(trackCopy.Id, coverPath, sidePanelWidth)
			}
		}()

		if trackCopy.LyricsInfo.HasAvailableSyncLyrics && client != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				lyr, lerr := client.TrackLyricsRequest(trackCopy.Id)
				if lerr != nil {
					log.Print(log.LVL_WARNIGN, "failed to obtain track [%s] lyrics: %s", trackCopy.Id, lerr)
					lyricsErr = true
					return
				}
				lyrics = lyr
			}()
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			if uncensored {
				if uURL, ok := api.GetUncensoredTrackURL(trackCopy.Id); ok {
					trU, tsU, uerr := api.DownloadUncensoredTrack(uURL)
					if uerr == nil {
						trackReader = trU
						trackSize = tsU
						usedUncensored = true
						uncensoredURL = uURL
						return
					}
					log.Print(log.LVL_WARNIGN, "uncensored download failed for [%s], falling back to official stream: %s", trackCopy.Id, uerr)
				}
			}

			tr, ts, cerr := cache.Read(trackCopy.Id)
			if cerr == nil {
				trackReader = tr
				trackSize = ts
				trackFromCache = true
				return
			}
			if client == nil {
				downloadErr = errors.New("offline: client is nil")
				return
			}
			var lastErr error
			for i := 0; i < _TRACK_DOWNLOAD_TRIES; i++ {
				trackInfos, ierr := client.TrackDownloadInfo(trackCopy.Id)
				if ierr != nil {
					log.Print(log.LVL_ERROR, "failed to obtain track [%s] info: %s", trackCopy.Id, ierr)
					lastErr = ierr
					continue
				}
				var bestBitrate int
				var bestTrackInfo api.TrackDownloadInfo
				for _, ti := range trackInfos {
					if ti.BbitrateInKbps > bestBitrate {
						bestBitrate = ti.BbitrateInKbps
						bestTrackInfo = ti
					}
				}
				if bestTrackInfo.DownloadInfoUrl == "" {
					lastErr = errors.New("no download info")
					continue
				}
				tr2, ts2, derr := client.DownloadTrack(bestTrackInfo)
				if derr != nil {
					log.Print(log.LVL_ERROR, "failed to download track [%s]: %s", trackCopy.Id, derr)
					lastErr = derr
					continue
				}
				trackReader = tr2
				trackSize = ts2
				lastErr = nil
				break
			}
			downloadErr = lastErr
		}()

		wg.Wait()

		if downloadErr != nil || trackReader == nil {
			if downloadErr == nil {
				downloadErr = errors.New("empty track reader")
			}
			return trackLoadedMsg{
				seq:       seq,
				track:     &trackCopy,
				coverData: coverData,
				lyricsErr: lyricsErr,
				err:       downloadErr,
			}
		}

		var reconnect stream.ReconnectFunc
		if usedUncensored && uncensoredURL != "" {
			uURL := uncensoredURL
			reconnect = func(offset int64) (io.ReadCloser, error) {
				r, _, rerr := api.DownloadUncensoredTrackFromOffset(uURL, offset)
				return r, rerr
			}
		} else if !trackFromCache && client != nil {
			reconnect = func(offset int64) (io.ReadCloser, error) {
				r, _, rerr := client.OpenTrackStream(trackCopy.Id, offset)
				return r, rerr
			}
		}

		trackBuffer := stream.NewResumableBufferedStream(trackReader, trackSize, reconnect)
		if metadataPath != "" {
			metadataFile, err := os.OpenFile(metadataPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
			if err == nil {
				tag := id3v2.NewEmptyTag()
				if trackFromCache {
					tag.Reset(trackBuffer, id3v2.Options{Parse: true})
				} else {
					tag.SetDefaultEncoding(id3v2.EncodingUTF8)
					tag.SetTitle(trackCopy.Title)
					if len(trackCopy.Albums) != 0 {
						tag.SetAlbum(trackCopy.Albums[0].Title)
						tag.SetGenre(trackCopy.Albums[0].Genre)
						tag.SetYear(fmt.Sprint(trackCopy.Albums[0].Year))
					}
					artists := make([]string, 0, len(trackCopy.Artists))
					for i := range trackCopy.Artists {
						artists = append(artists, trackCopy.Artists[i].Name)
						tag.AddFrame(cache.TAG_ARTIST_ID, id3v2.UserDefinedTextFrame{
							Encoding:    id3v2.EncodingUTF8,
							Description: fmt.Sprint(i),
							Value:       fmt.Sprint(trackCopy.Artists[i].Id),
						})
					}
					tag.SetArtist(strings.Join(artists, ","))
					tag.AddAttachedPicture(id3v2.PictureFrame{
						MimeType:    coverType,
						PictureType: id3v2.PTFrontCover,
						Encoding:    id3v2.EncodingUTF16BE,
						Picture:     coverBytes,
					})
					tag.AddTextFrame(cache.TAG_TRACK_ID, id3v2.EncodingUTF8, fmt.Sprint(trackCopy.Id))
					tag.AddTextFrame(cache.TAG_DURATION, id3v2.EncodingUTF8, fmt.Sprint(trackCopy.DurationMs))
				}
				tag.WriteTo(metadataFile)
				io.CopyN(metadataFile, trackBuffer, 32*1024)
				trackBuffer.Seek(0, io.SeekStart)
				metadataFile.Close()
			} else {
				log.Print(log.LVL_WARNIGN, "failed to create metadata file: %s", err)
			}
		}

		return trackLoadedMsg{
			seq:            seq,
			track:          &trackCopy,
			stream:         trackBuffer,
			lyrics:         lyrics,
			coverData:      coverData,
			usedUncensored: usedUncensored,
			fromCache:      trackFromCache,
			lyricsErr:      lyricsErr,
		}
	}
}

func (m *Model) handleTrackLoadedMsg(msg trackLoadedMsg) tea.Cmd {
	if msg.seq != m.playSeq {
		if msg.stream != nil {
			_ = msg.stream.Close()
		}
		return nil
	}

	var cmds []tea.Cmd
	if msg.coverData != nil {
		m.coverData = msg.coverData
		m.playlists.CoverLines = msg.coverData.playlistLines(style.SidePanelWidth)
		cmds = append(cmds, m.scheduleSixelDraw())
	}

	if msg.err != nil {
		m.tracker.ShowError("track download")
		m.indicateCurrentTrackPlaying(false)
		return tea.Batch(cmds...)
	}

	if msg.lyricsErr {
		m.tracker.ShowError("track lyrics")
	}

	m.tracker.SetUncensored(msg.usedUncensored)

	if m.currentPlaylistIndex >= 0 && m.currentPlaylistIndex < len(m.playlists.Items()) {
		currentPlaylist := m.playlists.Items()[m.currentPlaylistIndex]
		if currentPlaylist.Rotor && m.client != nil {
			ev := api.NewTrackFeedbackEvent(api.EV_TRACK_STARTED, msg.track, 0)
			go m.client.RotorSessionFeedback(currentPlaylist.SessionId, api.NewFeedback(currentPlaylist.SessionBatch, ev))
			log.Print(log.LVL_INFO, "feedback event sended: "+ev.Type+" track: "+msg.track.Title)
		}
	}

	m.tracker.StartTrack(msg.track, msg.stream, msg.lyrics)
	m.indicateCurrentTrackPlaying(true)
	m.mediaHandler.OnPlayback()

	if m.client != nil {
		go m.client.PlayTrack(msg.track, msg.fromCache)
	}

	return tea.Batch(cmds...)
}

func (m *Model) playSelectedPlaylist(trackIndex int) tea.Cmd {
	selectedPlaylist := m.playlists.SelectedItem()
	if selectedPlaylist == nil || len(selectedPlaylist.Tracks) == 0 || selectedPlaylist.SelectedTrack < 0 || selectedPlaylist.SelectedTrack >= len(selectedPlaylist.Tracks) {
		m.playSeq++
		m.Send(tracker.STOP)
		return nil
	}

	trackToPlay := &selectedPlaylist.Tracks[selectedPlaylist.SelectedTrack]

	if m.currentPlaylistIndex >= 0 && m.currentPlaylistIndex < len(m.playlists.Items()) {
		currentPlaylist := m.playlists.Items()[m.currentPlaylistIndex]
		if currentPlaylist.IsSame(selectedPlaylist) && selectedPlaylist.CurrentTrack == trackIndex && m.tracker.CurrentTrack().Id == trackToPlay.Id {
			if m.tracker.IsPlaying() {
				m.tracker.Pause()
				return nil
			} else {
				m.tracker.Play()
				return nil
			}
		}
		if currentPlaylist.Rotor && m.client != nil {
			if m.tracker.IsPlaying() {
				go m.client.RotorSessionFeedback(currentPlaylist.SessionId, m.feedbackOnTrack(currentPlaylist.SessionBatch))
			}
			if !currentPlaylist.IsSame(selectedPlaylist) {
				ev := api.NewRadioFeedbackEvent(api.EV_RADIO_FINISHED)
				go m.client.RotorSessionFeedback(currentPlaylist.SessionId, api.NewFeedback(currentPlaylist.SessionBatch, ev))
				log.Print(log.LVL_INFO, "feedback event sended: "+ev.Type)
			}
		}
	}

	m.indicateCurrentTrackPlaying(false)

	var rotateCmd tea.Cmd
	if selectedPlaylist.Rotor {
		if m.currentPlaylistIndex != m.playlists.Index() && m.client != nil {
			ev := api.NewRadioFeedbackEvent(api.EV_RADIO_STARTED)
			go m.client.RotorSessionFeedback(selectedPlaylist.SessionId, api.NewFeedback("", ev))
			log.Print(log.LVL_INFO, "feedback event sended: "+ev.Type)
			m.currentPlaylistIndex = m.playlists.Index()
		}
		if trackIndex == len(selectedPlaylist.Tracks)-1 {
			rotateCmd = m.rotateTracks(selectedPlaylist)
		}
	}

	if len(selectedPlaylist.Albums) > 0 && selectedPlaylist.SelectedAlbum >= 0 {
		m.currentAlbumIndex = selectedPlaylist.SelectedAlbum
	} else {
		m.currentAlbumIndex = -1
	}

	selectedPlaylist.CurrentTrack = trackIndex
	m.currentPlaylistIndex = m.playlists.Index()
	m.playlists.SetItem(m.currentPlaylistIndex, selectedPlaylist)
	m.playQueue = selectedPlaylist.Tracks
	m.playQueueTrackIndex = trackIndex
	return tea.Batch(rotateCmd, m.playTrack(trackToPlay))
}
