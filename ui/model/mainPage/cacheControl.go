package mainpage

import (
	"os"

	"github.com/bogem/id3v2/v2"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/dece2183/yamusic-tui/api"
	"github.com/dece2183/yamusic-tui/cache"
	"github.com/dece2183/yamusic-tui/log"
	"github.com/dece2183/yamusic-tui/ui/components/playlist"
)

type cacheTrackDoneMsg struct {
	track   *api.Track
	errText string
}

func (m *Model) cacheCurrentTrack() tea.Cmd {
	currentTrack := m.tracker.CurrentTrack()
	if m.tracker.IsStoped() || currentTrack == nil || currentTrack.Id == "" || m.cachedTracksMap[currentTrack.Id] {
		return nil
	}

	trackBuf := m.tracker.TrackBuffer()
	metaPath := m.metadataFilePath()
	if trackBuf == nil || metaPath == "" {
		return nil
	}

	trackCopy := *currentTrack

	return func() tea.Msg {
		trackBuf.BufferAll()

		metadataFile, err := os.OpenFile(metaPath, os.O_RDONLY, 0755)
		if err != nil {
			log.Print(log.LVL_ERROR, "failed to open cache file: %s", err)
			return cacheTrackDoneMsg{track: &trackCopy, errText: "cache open"}
		}
		defer metadataFile.Close()

		cacheFile, err := cache.Write(trackCopy.Id)
		if err != nil {
			log.Print(log.LVL_ERROR, "failed to write cache file: %s", err)
			return cacheTrackDoneMsg{track: &trackCopy, errText: "cache write"}
		}
		defer cacheFile.Close()

		tag := id3v2.NewEmptyTag()
		tag.Reset(metadataFile, id3v2.Options{Parse: true})
		tag.WriteTo(cacheFile)
		trackBuf.WriteTo(cacheFile)

		return cacheTrackDoneMsg{track: &trackCopy}
	}
}

func (m *Model) handleCacheTrackDoneMsg(msg cacheTrackDoneMsg) tea.Cmd {
	if msg.errText != "" {
		m.tracker.ShowError(msg.errText)
		return nil
	}
	if msg.track == nil || m.cachedTracksMap[msg.track.Id] {
		return nil
	}

	m.cachedTracksMap[msg.track.Id] = true
	cachePlaylist, index := m.playlists.GetFirst(playlist.LOCAL)
	if cachePlaylist == nil || index < 0 {
		return nil
	}
	cachePlaylist.AddTrack(msg.track)
	cmd := m.playlists.SetItem(index, cachePlaylist)

	if sel := m.playlists.SelectedItem(); sel != nil && sel.Kind == playlist.LOCAL {
		m.displayPlaylist(cachePlaylist)
	}

	m.indicateCurrentTrackPlaying(m.tracker.IsPlaying())
	return cmd
}

func (m *Model) removeCache(track *api.Track) tea.Cmd {
	if m.tracker.CurrentTrack().Id == track.Id && len(m.tracker.CurrentTrack().RealId) == 0 {
		m.tracker.ShowError("can't remove currently playing track")
		return nil
	}

	err := cache.Remove(track.Id)
	if err != nil {
		log.Print(log.LVL_ERROR, "failed to remove cached file: %s", err)
		m.tracker.ShowError("cache remove")
		return nil
	}

	cachePlaylist, index := m.playlists.GetFirst(playlist.LOCAL)
	if cachePlaylist == nil || index < 0 {
		return nil
	}
	cachePlaylist.RemoveTrack(track.Id)

	delete(m.cachedTracksMap, track.Id)
	cmd := m.playlists.SetItem(index, cachePlaylist)

	if sel := m.playlists.SelectedItem(); sel != nil && sel.Kind == playlist.LOCAL {
		m.displayPlaylist(cachePlaylist)
	}

	m.indicateCurrentTrackPlaying(m.tracker.IsPlaying())
	return cmd
}
