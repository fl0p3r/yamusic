package mainpage

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/dece2183/yamusic-tui/api"
	"github.com/dece2183/yamusic-tui/log"
	"github.com/dece2183/yamusic-tui/ui/components/playlist"
)

type likeResultMsg struct {
	track  *api.Track
	pl     *playlist.Item
	liked  bool
	evType api.TrackEventType
	err    error
}

func (m *Model) likePlayingTrack() tea.Cmd {
	var currentPlaylist *playlist.Item
	if m.currentPlaylistIndex >= 0 && m.currentPlaylistIndex < len(m.playlists.Items()) {
		currentPlaylist = m.playlists.Items()[m.currentPlaylistIndex]
	}

	track := m.tracker.CurrentTrack()
	if track == nil || track.Id == "" {
		return nil
	}
	return m.likeTrack(track, currentPlaylist)
}

func (m *Model) likeSelectedTrack() tea.Cmd {
	selectedPlaylist := m.playlists.SelectedItem()
	if selectedPlaylist == nil || len(selectedPlaylist.Tracks) == 0 {
		return nil
	}

	track := m.tracklist.SelectedItem().Track
	if track == nil || track.Id == "" {
		return nil
	}
	return m.likeTrack(track, selectedPlaylist)
}

func (m *Model) likeTrack(track *api.Track, pl *playlist.Item) tea.Cmd {
	if m.client == nil || track == nil || track.Id == "" {
		return nil
	}

	client := m.client
	isCurrentlyLiked := m.likedTracksMap[track.Id]
	trackCopy := *track

	return func() tea.Msg {
		var err error
		var evType api.TrackEventType
		if isCurrentlyLiked {
			err = client.UnlikeTrack(trackCopy.Id)
			evType = api.EV_TRACK_UNLIKED
		} else {
			err = client.LikeTrack(trackCopy.Id)
			evType = api.EV_TRACK_LIKED
		}
		return likeResultMsg{
			track:  &trackCopy,
			pl:     pl,
			liked:  !isCurrentlyLiked,
			evType: evType,
			err:    err,
		}
	}
}

func (m *Model) handleLikeResultMsg(msg likeResultMsg) tea.Cmd {
	if msg.err != nil {
		log.Print(log.LVL_ERROR, "failed to toggle like for [%s]: %s", msg.track.Id, msg.err)
		m.tracker.ShowError("like track")
		return nil
	}

	if msg.liked {
		m.likedTracksMap[msg.track.Id] = true
	} else {
		delete(m.likedTracksMap, msg.track.Id)
	}

	var cmd tea.Cmd
	likedPlaylist, index := m.playlists.GetFirst(playlist.LIKES)
	if likedPlaylist != nil && index >= 0 {
		if msg.liked {
			likedPlaylist.AddTrack(msg.track)
		} else {
			likedPlaylist.RemoveTrack(msg.track.Id)
		}
		cmd = m.playlists.SetItem(index, likedPlaylist)
		if sel := m.playlists.SelectedItem(); sel != nil && sel.Kind == playlist.LIKES {
			m.displayPlaylist(likedPlaylist)
		}
	}

	if msg.pl != nil && msg.pl.Rotor && m.client != nil {
		ev := api.NewTrackFeedbackEvent(msg.evType, msg.track, 0)
		go m.client.RotorSessionFeedback(msg.pl.SessionId, api.NewFeedback(msg.pl.SessionBatch, ev))
		log.Print(log.LVL_INFO, "feedback event sended: "+ev.Type+" track: "+msg.track.Title)
	}

	m.indicateCurrentTrackPlaying(m.tracker.IsPlaying())
	return cmd
}

func (m *Model) dislikePlayingTrack() tea.Cmd {
	track := m.tracker.CurrentTrack()
	if track == nil || track.Id == "" {
		return nil
	}

	var currentPlaylist *playlist.Item
	if m.currentPlaylistIndex >= 0 && m.currentPlaylistIndex < len(m.playlists.Items()) {
		currentPlaylist = m.playlists.Items()[m.currentPlaylistIndex]
	}

	// 1. If track was liked, remove like
	if m.likedTracksMap[track.Id] {
		delete(m.likedTracksMap, track.Id)
		if likedPlaylist, index := m.playlists.GetFirst(playlist.LIKES); likedPlaylist != nil {
			likedPlaylist.RemoveTrack(track.Id)
			m.playlists.SetItem(index, likedPlaylist)
		}
	}

	// 2. Add to user dislikes via API
	if m.client != nil {
		client := m.client
		go func(id string) {
			if err := client.DislikeTrack(id); err != nil {
				log.Print(log.LVL_WARNIGN, "failed to dislike track [%s]: %s", id, err)
			}
		}(track.Id)
	}

	// 3. Send Rotor dislike feedback if currently playing a radio station
	if currentPlaylist != nil && currentPlaylist.Rotor && m.client != nil {
		ev := api.NewTrackFeedbackEvent(api.EV_TRACK_SKIPED, track, m.tracker.Playtime().Seconds())
		ev.Type = "trackDisliked"
		go m.client.RotorSessionFeedback(currentPlaylist.SessionId, api.NewFeedback(currentPlaylist.SessionBatch, ev))
		log.Print(log.LVL_INFO, "rotor dislike event sended for track: "+track.Title)
	}

	// 4. Immediately skip to next track
	return m.nextTrack()
}
