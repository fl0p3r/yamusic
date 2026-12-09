package mainpage

import (
	"math/rand"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dece2183/yamusic-tui/api"
	"github.com/dece2183/yamusic-tui/config"
	"github.com/dece2183/yamusic-tui/log"
	"github.com/dece2183/yamusic-tui/ui/components/input"
	"github.com/dece2183/yamusic-tui/ui/components/playlist"
	"github.com/dece2183/yamusic-tui/ui/components/search"
	"github.com/dece2183/yamusic-tui/ui/components/tracklist"
	"github.com/dece2183/yamusic-tui/ui/helpers"
	"github.com/dece2183/yamusic-tui/ui/style"
)

type playlistAddedMsg struct {
	createdPl     *playlist.Item
	insertIndex   int
	foundPlaylist *playlist.Item
	foundIndex    int
	updatedPl     api.Playlist
	track         api.Track
	err           error
	errLabel      string
}

type playlistRenamedMsg struct {
	pl      *playlist.Item
	index   int
	updated api.Playlist
	newName string
	err     error
}

type playlistRemovedMsg struct {
	pl    *playlist.Item
	index int
	err   error
}

type playlistTrackRemovedMsg struct {
	pl         *playlist.Item
	plIndex    int
	trackIndex int
	updated    api.Playlist
	err        error
}

type albumLoadedMsg struct {
	pl    *playlist.Item
	index int
	album api.Album
	err   error
}

func (m *Model) addPlaylistControl(msg search.Control) tea.Cmd {
	var cmd tea.Cmd

	switch msg {
	case search.SELECT:
		m.isAddPlaylistActive = false

		selectedPlaylist := m.playlists.SelectedItem()
		if selectedPlaylist == nil || len(selectedPlaylist.Tracks) == 0 {
			return nil
		}
		trackIdx := m.tracklist.Index()
		if trackIdx < 0 || trackIdx >= len(selectedPlaylist.Tracks) {
			return nil
		}
		if m.client == nil {
			m.tracker.ShowError("offline")
			return nil
		}

		playlists := m.playlists.Items()
		inputVal, ok := m.searchDialog.SuggestionValue()
		if !ok {
			return nil
		}

		foundPlaylistIndex := -1
		var foundPlaylist *playlist.Item
		for i := range playlists {
			if playlists[i].Active && playlists[i].Kind >= playlist.USER {
				if strings.EqualFold(playlists[i].Name, inputVal) {
					foundPlaylist = playlists[i]
					foundPlaylistIndex = i
					break
				} else if foundPlaylistIndex < 0 {
					foundPlaylistIndex = i
				}
			}
		}

		if foundPlaylist != nil && selectedPlaylist.Kind == foundPlaylist.Kind {
			return nil
		}

		client := m.client
		selectedTrack := selectedPlaylist.Tracks[trackIdx]
		selectedKind := selectedPlaylist.Kind

		return func() tea.Msg {
			var createdPl *playlist.Item
			targetPl := foundPlaylist
			if targetPl == nil {
				pl, err := client.CreatePlaylist(inputVal, true)
				if err != nil {
					log.Print(log.LVL_ERROR, "failed to create playlist [%s]: %s", inputVal, err)
					return playlistAddedMsg{err: err, errLabel: "playlist create"}
				}
				createdPl = &playlist.Item{
					Name:     pl.Title,
					Kind:     pl.Kind,
					Revision: pl.Revision,
					Active:   true,
					Subitem:  true,
				}
				targetPl = createdPl
			}
			if selectedKind == targetPl.Kind {
				return playlistAddedMsg{createdPl: createdPl, insertIndex: foundPlaylistIndex}
			}
			updatedPl, err := client.AddToPlaylist(targetPl.Kind, targetPl.Revision, len(targetPl.Tracks), selectedTrack.Id)
			if err != nil {
				log.Print(log.LVL_ERROR, "failed to add track [%s] to playlist [%s]: %s", selectedTrack.Id, targetPl.Name, err)
				return playlistAddedMsg{createdPl: createdPl, insertIndex: foundPlaylistIndex, err: err, errLabel: "playlist add"}
			}
			return playlistAddedMsg{
				createdPl:     createdPl,
				insertIndex:   foundPlaylistIndex,
				foundPlaylist: foundPlaylist,
				foundIndex:    foundPlaylistIndex,
				updatedPl:     updatedPl,
				track:         selectedTrack,
			}
		}
	case search.CANCEL:
		m.isAddPlaylistActive = false
	case search.UPDATE_SUGGESTIONS:
		inputVal := strings.ToLower(m.searchDialog.InputValue())
		playlists := m.playlists.Items()
		suggestions := make([]string, 0, len(playlists))
		for _, pl := range playlists {
			if !pl.Active || pl.Kind < playlist.USER || (len(inputVal) > 0 && !strings.Contains(strings.ToLower(pl.Name), inputVal)) {
				continue
			}
			suggestions = append(suggestions, pl.Name)
		}
		m.searchDialog.SetSuggestions(suggestions)
	}

	return cmd
}

func (m *Model) handlePlaylistAddedMsg(msg playlistAddedMsg) tea.Cmd {
	targetPl := msg.foundPlaylist
	targetIdx := msg.foundIndex
	if msg.createdPl != nil {
		insertIdx := msg.insertIndex
		if insertIdx < 0 {
			insertIdx = len(m.playlists.Items())
		}
		m.playlists.InsertItem(insertIdx, msg.createdPl)
		if insertIdx < m.playlists.Index() {
			m.playlists.Select(m.playlists.Index() + 1)
		}
		if m.currentPlaylistIndex >= m.playlists.Index() {
			m.currentPlaylistIndex += 1
		}
		targetPl = msg.createdPl
		targetIdx = insertIdx
	}

	if msg.err != nil {
		if msg.errLabel != "" {
			m.tracker.ShowError(msg.errLabel)
		}
		return nil
	}

	if targetPl == nil || msg.track.Id == "" {
		return nil
	}

	targetPl.Revision = msg.updatedPl.Revision
	targetPl.Tracks = append(targetPl.Tracks, msg.track)
	cmd := m.playlists.SetItem(targetIdx, targetPl)

	items := m.playlists.Items()
	if m.currentPlaylistIndex >= 0 && m.currentPlaylistIndex < len(items) && targetPl.IsSame(items[m.currentPlaylistIndex]) {
		m.playQueue = targetPl.Tracks
		m.playQueueTrackIndex = targetPl.CurrentTrack
		m.indicateCurrentTrackPlaying(m.tracker.IsPlaying())
	}
	return cmd
}

func (m *Model) renamePlaylistControl(msg input.Control) tea.Cmd {
	if msg != input.APPLY {
		return nil
	}

	newName := m.inputDialog.Value()
	if len(strings.ReplaceAll(newName, " ", "")) == 0 {
		return nil
	}

	selectedPlaylist := m.playlists.SelectedItem()
	if selectedPlaylist == nil || m.client == nil {
		return nil
	}
	client := m.client
	idx := m.playlists.Index()
	kind := selectedPlaylist.Kind

	return func() tea.Msg {
		pl, err := client.RenamePlaylist(kind, newName)
		return playlistRenamedMsg{
			pl:      selectedPlaylist,
			index:   idx,
			updated: pl,
			newName: newName,
			err:     err,
		}
	}
}

func (m *Model) handlePlaylistRenamedMsg(msg playlistRenamedMsg) tea.Cmd {
	if msg.err != nil {
		log.Print(log.LVL_ERROR, "failed to rename playlist [%s] to '%s': %s", msg.pl.Name, msg.newName, msg.err)
		m.tracker.ShowError("playlist rename")
		return nil
	}
	msg.pl.Name = msg.updated.Title
	msg.pl.Revision = msg.updated.Revision
	return m.playlists.SetItem(msg.index, msg.pl)
}

func (m *Model) removeFromPlaylist(pl *playlist.Item, index int) tea.Cmd {
	if pl == nil || index < 0 || index >= len(pl.Tracks) {
		return nil
	}

	switch pl.Kind {
	case playlist.NONE, playlist.MYWAVE, playlist.ALBUMS, playlist.ARTIST:
		return nil
	case playlist.LIKES:
		selectedTrack := pl.Tracks[index]
		return m.likeTrack(&selectedTrack, pl)
	case playlist.LOCAL:
		selectedTrack := pl.Tracks[index]
		return m.removeCache(&selectedTrack)
	default:
		if m.client == nil {
			m.tracker.ShowError("offline")
			return nil
		}
		client := m.client
		plIndex := m.playlists.Index()

		if len(pl.Tracks) < 2 {
			kind := pl.Kind
			return func() tea.Msg {
				err := client.RemovePlaylist(kind)
				return playlistRemovedMsg{pl: pl, index: plIndex, err: err}
			}
		}

		kind := pl.Kind
		rev := pl.Revision
		return func() tea.Msg {
			newpl, err := client.RemoveFromPlaylist(kind, rev, index)
			return playlistTrackRemovedMsg{
				pl:         pl,
				plIndex:    plIndex,
				trackIndex: index,
				updated:    newpl,
				err:        err,
			}
		}
	}
}

func (m *Model) handlePlaylistRemovedMsg(msg playlistRemovedMsg) tea.Cmd {
	if msg.err != nil {
		log.Print(log.LVL_ERROR, "failed to remove playlist [%s]: %s", msg.pl.Name, msg.err)
		m.tracker.ShowError("playlist remove")
		return nil
	}
	if m.currentPlaylistIndex >= msg.index {
		m.currentPlaylistIndex -= 1
	}
	m.playlists.RemoveItem(msg.index)
	if len(m.playlists.Items()) <= m.playlists.Index() {
		m.playlists.Select(0)
	}
	if sel := m.playlists.SelectedItem(); sel != nil {
		m.displayPlaylist(sel)
	}
	return nil
}

func (m *Model) handlePlaylistTrackRemovedMsg(msg playlistTrackRemovedMsg) tea.Cmd {
	pl := msg.pl
	index := msg.trackIndex
	if msg.err != nil {
		log.Print(log.LVL_ERROR, "failed to remove track [%s] from playlist [%s]: %s", pl.Tracks[index].Id, pl.Name, msg.err)
		m.tracker.ShowError("playlist remove track")
		return nil
	}
	if index < 0 || index >= len(pl.Tracks) {
		return nil
	}

	pl.Revision = msg.updated.Revision
	pl.Tracks = slices.Delete(pl.Tracks, index, index+1)
	if index >= len(pl.Tracks) {
		pl.SelectedTrack = len(pl.Tracks) - 1
	} else {
		pl.SelectedTrack = index
	}
	deleteCurrentTrack := index == pl.CurrentTrack
	if deleteCurrentTrack {
		pl.CurrentTrack = -1
	} else if pl.CurrentTrack > index {
		pl.CurrentTrack--
	}
	cmd := m.playlists.SetItem(msg.plIndex, pl)
	m.displayPlaylist(pl)

	items := m.playlists.Items()
	if m.currentPlaylistIndex >= 0 && m.currentPlaylistIndex < len(items) && pl.IsSame(items[m.currentPlaylistIndex]) {
		m.playQueue = pl.Tracks
		if deleteCurrentTrack {
			m.playQueueTrackIndex -= 1
		} else {
			m.playQueueTrackIndex = pl.CurrentTrack
		}
	}

	return cmd
}

func (m *Model) shufflePlaylist(pl *playlist.Item) tea.Cmd {
	var cmds []tea.Cmd
	if pl == nil || pl.Kind == playlist.NONE || pl.Kind == playlist.MYWAVE || len(pl.Tracks) == 0 {
		return nil
	}

	currentTrackIndex := pl.CurrentTrack
	selectedTrackIndex := pl.SelectedTrack
	var currentTrack, selectedTrack api.Track
	if currentTrackIndex >= 0 && currentTrackIndex < len(pl.Tracks) {
		currentTrack = pl.Tracks[currentTrackIndex]
	}
	if selectedTrackIndex >= 0 && selectedTrackIndex < len(pl.Tracks) {
		selectedTrack = pl.Tracks[selectedTrackIndex]
	}

	tracks := make([]api.Track, len(pl.Tracks))
	trackList := make([]tracklist.Item, len(pl.Tracks))
	perm := rand.Perm(len(tracks))

	for i, v := range perm {
		tracks[v] = pl.Tracks[i]
		trackList[v] = tracklist.NewItem(&tracks[v])
		if currentTrackIndex >= 0 && currentTrack.Id == tracks[v].Id {
			currentTrackIndex = v
		}
		if selectedTrackIndex >= 0 && selectedTrack.Id == tracks[v].Id {
			selectedTrackIndex = v
		}
	}

	pl.Tracks = tracks
	pl.SelectedTrack = selectedTrackIndex
	pl.CurrentTrack = currentTrackIndex
	cmds = append(cmds, m.playlists.SetItem(m.playlists.Index(), pl))
	cmds = append(cmds, m.tracklist.SetItems(trackList))
	m.tracklist.Select(selectedTrackIndex)

	if m.currentPlaylistIndex >= 0 && pl.IsSame(m.playlists.Items()[m.currentPlaylistIndex]) {
		m.playQueue = pl.Tracks
		m.playQueueTrackIndex = pl.CurrentTrack
		m.indicateCurrentTrackPlaying(m.tracker.IsPlaying())
	}

	return tea.Batch(cmds...)
}

func (m *Model) albumListActive() bool {
	pl := m.playlists.SelectedItem()
	if pl == nil {
		return false
	}
	if pl.Kind == playlist.ARTIST {
		return pl.ArtistTab == 1 && len(pl.Albums) > 0 && pl.SelectedAlbum < 0
	}
	return len(pl.Albums) > 0 && pl.SelectedAlbum < 0
}

// playSelected starts playback of the track selected in the tracklist (or
// opens the selected album). Used both by the tracklist "play" action and by
// the player play/pause control when nothing is playing yet.
func (m *Model) playSelected() tea.Cmd {
	playlistItem := m.playlists.SelectedItem()
	if playlistItem == nil || !playlistItem.Active {
		return nil
	}
	if m.albumListActive() {
		return m.openAlbum(m.tracklist.Index())
	}
	return m.playSelectedPlaylist(m.tracklist.Index())
}

func (m *Model) openAlbum(index int) tea.Cmd {
	pl := m.playlists.SelectedItem()
	if pl == nil || index < 0 || index >= len(pl.Albums) {
		return nil
	}

	if len(pl.Albums[index].Volumes) == 0 && m.client != nil && pl.Albums[index].Id > 0 {
		client := m.client
		albumId := pl.Albums[index].Id
		return func() tea.Msg {
			fullAlbum, err := client.Album(albumId, true)
			return albumLoadedMsg{
				pl:    pl,
				index: index,
				album: fullAlbum,
				err:   err,
			}
		}
	}

	return m.applyAlbumOpen(pl, index)
}

func (m *Model) handleAlbumLoadedMsg(msg albumLoadedMsg) tea.Cmd {
	if msg.err != nil {
		log.Print(log.LVL_ERROR, "failed to load album [%d] tracks: %s", msg.pl.Albums[msg.index].Id, msg.err)
		m.tracker.ShowError("album tracks")
		return nil
	}
	if msg.pl == nil || msg.index < 0 || msg.index >= len(msg.pl.Albums) {
		return nil
	}
	msg.pl.Albums[msg.index].Volumes = msg.album.Volumes
	if len(msg.album.Artists) > 0 {
		msg.pl.Albums[msg.index].Artists = msg.album.Artists
	}
	return m.applyAlbumOpen(msg.pl, msg.index)
}

func (m *Model) applyAlbumOpen(pl *playlist.Item, index int) tea.Cmd {
	var albumTracks []api.Track
	for _, volume := range pl.Albums[index].Volumes {
		albumTracks = append(albumTracks, volume...)
	}

	var isCurrentAlbum bool
	items := m.playlists.Items()
	if m.currentPlaylistIndex >= 0 && m.currentPlaylistIndex < len(items) {
		currentPlaylist := items[m.currentPlaylistIndex]
		if currentPlaylist.IsSame(pl) && index == m.currentAlbumIndex {
			isCurrentAlbum = true
		}
	}

	pl.Tracks = albumTracks
	pl.SelectedAlbum = index
	if isCurrentAlbum {
		pl.SelectedTrack = pl.CurrentTrack
	} else {
		pl.SelectedTrack = 0
	}

	m.displayPlaylist(pl)
	m.indicateCurrentTrackPlaying(m.tracker.IsPlaying())
	return m.playlists.SetItem(m.playlists.Index(), pl)
}

func (m *Model) displayPlaylist(pl *playlist.Item) {
	if pl.Kind == playlist.ARTIST && pl.Artist != nil {
		m.tracklist.ArtistCardActive = true
		m.tracklist.ArtistName = pl.Artist.Name
		m.tracklist.ArtistGenres = strings.Join(pl.Artist.Genres, ", ")
		m.tracklist.ArtistTab = pl.ArtistTab
		if pl.ArtistTab == 1 && pl.SelectedAlbum >= 0 && pl.SelectedAlbum < len(pl.Albums) {
			m.tracklist.ArtistAlbumTitle = pl.Albums[pl.SelectedAlbum].Title
		} else {
			m.tracklist.ArtistAlbumTitle = ""
		}
	} else {
		m.tracklist.ArtistCardActive = false
		m.tracklist.ArtistAlbumTitle = ""
	}

	var itemlist []tracklist.Item
	showAlbums := (pl.Kind == playlist.ARTIST && pl.ArtistTab == 1 && len(pl.Albums) > 0 && pl.SelectedAlbum < 0) ||
		(pl.Kind != playlist.ARTIST && len(pl.Albums) > 0 && pl.SelectedAlbum < 0)
	if showAlbums {
		itemlist = make([]tracklist.Item, len(pl.Albums))
		for i := range pl.Albums {
			itemlist[i] = tracklist.NewAlbumItem(&pl.Albums[i])
		}
	} else {
		itemlist = make([]tracklist.Item, len(pl.Tracks))
		for i := range pl.Tracks {
			itemlist[i] = tracklist.NewItem(&pl.Tracks[i])
		}
		if pl.Rotor && len(itemlist) > 0 {
			itemlist[len(itemlist)-1].IsSuggestion = true
		}
	}

	m.tracklist.SetItems(itemlist)
	m.tracklist.Select(pl.SelectedTrack)

	switch pl.Kind {
	case playlist.ARTIST:
		if pl.Artist != nil {
			title := style.TrackTitleStyle.Render(pl.Artist.Name)
			switch {
			case pl.ArtistTab == 1 && pl.SelectedAlbum >= 0 && pl.SelectedAlbum < len(pl.Albums):
				alb := style.TrackArtistStyle.Render(pl.Albums[pl.SelectedAlbum].Title)
				m.tracklist.Title = title + " · " + alb
			case pl.ArtistTab == 1:
				m.tracklist.Title = title + " · Albums"
			case pl.ArtistTab == 2:
				m.tracklist.Title = title + " · Search"
			default:
				m.tracklist.Title = title + " · Popular"
			}
		} else {
			m.tracklist.Title = pl.Name
		}
	case playlist.MYWAVE:
		if pl.Name != "" && pl.Name != "my wave" {
			m.tracklist.Title = pl.Name
		} else {
			var parts []string
			if config.Current.Wave != nil {
				if config.Current.Wave.Mood != "all" && config.Current.Wave.Mood != "" {
					parts = append(parts, config.Current.Wave.Mood)
				}
				if config.Current.Wave.Diversity != "default" && config.Current.Wave.Diversity != "" {
					parts = append(parts, config.Current.Wave.Diversity)
				}
				if config.Current.Wave.Language != "any" && config.Current.Wave.Language != "" {
					parts = append(parts, config.Current.Wave.Language)
				}
			}
			if len(parts) > 0 {
				m.tracklist.Title = "My wave (" + strings.Join(parts, ", ") + ")"
			} else {
				m.tracklist.Title = "My wave"
			}
		}
	case playlist.LIKES:
		m.tracklist.Title = "Liked tracks"
	case playlist.LOCAL:
		m.tracklist.Title = "Cached tracks"
	case playlist.ALBUMS:
		if pl.SelectedAlbum >= 0 && pl.SelectedAlbum < len(pl.Albums) {
			album := pl.Albums[pl.SelectedAlbum]
			title := style.TrackTitleStyle.Render(album.Title)
			artists := style.TrackArtistStyle.Render(" (" + helpers.ArtistList(album.Artists) + ")")
			m.tracklist.Title = "Tracks from " + title + artists
		} else {
			if pl.Name == "albums" {
				m.tracklist.Title = "Liked albums"
			} else {
				m.tracklist.Title = pl.Name
			}
		}
	default:
		title := style.TrackTitleStyle.Render(pl.Name)
		m.tracklist.Title = "Tracks from " + title
	}
}

func (m *Model) indicateCurrentTrackPlaying(playing bool) {
	items := m.playlists.Items()
	if m.currentPlaylistIndex < 0 || m.currentPlaylistIndex >= len(items) {
		return
	}

	currentPlaylist := items[m.currentPlaylistIndex]
	if !currentPlaylist.IsSame(m.playlists.SelectedItem()) || currentPlaylist.CurrentTrack < 0 {
		return
	}

	isAlbumTab := currentPlaylist.Kind != playlist.ARTIST || currentPlaylist.ArtistTab == 1
	if isAlbumTab && len(currentPlaylist.Albums) > 0 && m.currentAlbumIndex != currentPlaylist.SelectedAlbum {
		if currentPlaylist.SelectedAlbum < 0 {
			albums := m.tracklist.Items()
			if m.currentAlbumIndex > -1 && m.currentAlbumIndex < len(albums) {
				album := albums[m.currentAlbumIndex]
				album.IsPlaying = playing
				m.tracklist.SetItem(m.currentAlbumIndex, album)
			}
		}
		return
	}

	tracks := m.tracklist.Items()
	if currentPlaylist.CurrentTrack < len(tracks) {
		track := tracks[currentPlaylist.CurrentTrack]
		track.IsPlaying = playing
		m.tracklist.SetItem(currentPlaylist.CurrentTrack, track)
	}
}
