package mainpage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dece2183/yamusic-tui/api"
	"github.com/dece2183/yamusic-tui/config"
	"github.com/dece2183/yamusic-tui/media/handler"
	"github.com/dece2183/yamusic-tui/ui/components/input"
	"github.com/dece2183/yamusic-tui/ui/components/playlist"
	"github.com/dece2183/yamusic-tui/ui/components/search"
	"github.com/dece2183/yamusic-tui/ui/components/tracker"
	"github.com/dece2183/yamusic-tui/ui/components/tracklist"
	"github.com/dece2183/yamusic-tui/ui/components/waveDialog"
	"github.com/dece2183/yamusic-tui/ui/helpers"
	"github.com/dece2183/yamusic-tui/ui/model"
	"github.com/dece2183/yamusic-tui/ui/style"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/dece2183/go-clipboard"
)

type CoverLoadedMsg struct {
	Data *coverRenderData
}

type Model struct {
	program       *tea.Program
	client        *api.YaMusicClient
	clipboard     *clipboard.Clipboard
	mediaHandler  handler.MediaHandler
	width, height int

	spinner   spinner.Model
	playlists *playlist.Model
	tracklist *tracklist.Model
	tracker   *tracker.Model

	searchDialog           *search.Model
	inputDialog            *input.Model
	waveDialog             *waveDialog.Model
	coverData              *coverRenderData
	isLoading              bool
	isSearchActive         bool
	isAddPlaylistActive    bool
	isRenamePlaylistActive bool
	isWaveSettingsActive   bool
	isPlaylistHideOverride bool

	playQueue            []api.Track
	playQueueTrackIndex  int
	currentPlaylistIndex int
	currentAlbumIndex    int

	likedTracksMap  map[string]bool
	cachedTracksMap map[string]bool
}

// mainpage.Model constructor.
func New(mediaHandler handler.MediaHandler) *Model {
	m := &Model{}

	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	m.program = p
	m.clipboard = clipboard.New()
	m.mediaHandler = mediaHandler
	m.likedTracksMap = make(map[string]bool)
	m.cachedTracksMap = make(map[string]bool)
	m.spinner = spinner.New(spinner.WithSpinner(spinner.Points))
	m.playlists = playlist.New(m.program, "yamusic")
	m.tracklist = tracklist.New(m.program, &m.likedTracksMap, &m.cachedTracksMap)
	m.tracker = tracker.New(m.program, &m.likedTracksMap)
	m.searchDialog = search.New()
	m.inputDialog = input.New()
	m.waveDialog = waveDialog.New()

	return m
}

//
// model.Model interface implementation
//

func (m *Model) Run() error {
	go m.mediaHandle()
	_, err := m.program.Run()
	m.tracker.Stop()
	return err
}

func (m *Model) Send(msg tea.Msg) {
	go m.program.Send(msg)
}

//
// tea.Model interface implementation
//

func (m *Model) Init() tea.Cmd {
	m.isLoading = true
	go m.initialLoad()
	return tea.Batch(tea.SetWindowTitle(config.DirName), m.spinner.Tick)
}

func (m *Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	var (
		cmd  tea.Cmd
		cmds []tea.Cmd
	)

	switch msg := message.(type) {
	case LoadingMsg:
		m.isLoading = false
		return m, model.Cmd(playlist.CURSOR_UP)

	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		return m, tea.ClearScreen

	case tea.KeyMsg:
		controls := config.Current.Controls
		keypress := msg.String()

		switch {
		case controls.Quit.Contains(keypress):
			return m, tea.Quit
		case m.isWaveSettingsActive:
			m.waveDialog, cmd = m.waveDialog.Update(message)
			cmds = append(cmds, cmd)
		case m.isSearchActive || m.isAddPlaylistActive:
			m.searchDialog, cmd = m.searchDialog.Update(message)
			cmds = append(cmds, cmd)
		case m.isRenamePlaylistActive:
			m.inputDialog, cmd = m.inputDialog.Update(message)
			cmds = append(cmds, cmd)
		case controls.ShowAllKeys.Contains(keypress):
			m.playlists, cmd = m.playlists.Update(message)
			cmds = append(cmds, cmd)
			m.tracklist, cmd = m.tracklist.Update(message)
			cmds = append(cmds, cmd)
			m.tracker, cmd = m.tracker.Update(message)
			cmds = append(cmds, cmd)
			cmds = append(cmds, tea.ClearScreen)
			return m, tea.Batch(cmds...)
		case controls.Reload.Contains(keypress):
			m.isLoading = true
			cmd = m.playlists.Reset()
			cmds = append(cmds, cmd)
			cmds = append(cmds, m.spinner.Tick)
			go m.initialLoad()
		default:
			if m.isLoading {
				m.spinner, cmd = m.spinner.Update(message)
				cmds = append(cmds, cmd)
			} else {
				m.playlists, cmd = m.playlists.Update(message)
				cmds = append(cmds, cmd)
				m.tracklist, cmd = m.tracklist.Update(message)
				cmds = append(cmds, cmd)
				m.tracker, cmd = m.tracker.Update(message)
				cmds = append(cmds, cmd)
			}
		}

	// playlist control update
	case playlist.Control:
		switch msg {
		case playlist.CURSOR_UP, playlist.CURSOR_DOWN:
			selectedPlaylist := m.playlists.SelectedItem()
			if selectedPlaylist == nil {
				break
			}

			items := m.playlists.Items()
			if m.currentPlaylistIndex >= 0 && m.currentPlaylistIndex < len(items) {
				currentPlaylist := items[m.currentPlaylistIndex]
				if selectedPlaylist.IsSame(currentPlaylist) && len(selectedPlaylist.Tracks) > 0 && m.currentAlbumIndex == selectedPlaylist.SelectedAlbum {
					selectedPlaylist.SelectedTrack = selectedPlaylist.CurrentTrack
					m.playlists.SetItem(m.playlists.Index(), selectedPlaylist)
				}
			} else {
				m.currentPlaylistIndex = -1
			}

			m.displayPlaylist(selectedPlaylist)
			m.indicateCurrentTrackPlaying(true)

			m.tracklist.Shufflable = (selectedPlaylist.Kind != playlist.NONE && selectedPlaylist.Kind != playlist.MYWAVE && len(selectedPlaylist.Tracks) > 0)
		case playlist.RENAME:
			selectedPlaylist := m.playlists.SelectedItem()
			if selectedPlaylist.Kind < playlist.USER {
				break
			}
			m.inputDialog.Title = "Rename playlist " + selectedPlaylist.Name
			m.inputDialog.SetValue(selectedPlaylist.Name)
			m.isRenamePlaylistActive = true
		case playlist.WAVE_SETTINGS:
			m.waveDialog.SyncFromConfig()
			m.isWaveSettingsActive = true
		case playlist.TOGGLE_VIEW:
			m.isPlaylistHideOverride = !m.isPlaylistHideOverride
		}

	// tracklist control update
	case tracklist.Control:
		switch msg {
		case tracklist.PLAY:
			cmd = m.playSelected()
			cmds = append(cmds, cmd)
		case tracklist.CURSOR_UP, tracklist.CURSOR_DOWN:
			currentPlaylist := m.playlists.SelectedItem()
			cursorIndex := m.tracklist.Index()
			currentPlaylist.SelectedTrack = cursorIndex
			cmd = m.playlists.SetItem(m.playlists.Index(), currentPlaylist)
			cmds = append(cmds, cmd)
		case tracklist.LIKE:
			if !m.albumListActive() {
				cmd = m.likeSelectedTrack()
				cmds = append(cmds, cmd)
			}
		case tracklist.SHOW_ARTIST:
			if m.albumListActive() {
				break
			}
			track := m.tracklist.SelectedItem()
			if track.Track == nil {
				break
			}
			searchRes := api.SearchResult{
				Artists: api.SearchResultArtists{
					Results: track.Track.Artists,
				},
			}
			searchConf := config.Search{
				Artists: true,
			}
			m.isLoading = true
			go m.displaySearchResults(searchRes, nil, &searchConf)
			cmds = append(cmds, m.spinner.Tick)
		case tracklist.ADD_TO_PLAYLIST:
			if m.albumListActive() {
				break
			}
			selectedTrack := m.tracklist.SelectedItem()
			m.searchDialog.Title = "Add " + selectedTrack.Track.Title + " to"
			m.searchDialog.Action = "add"
			m.isAddPlaylistActive = true
			m.Send(search.UPDATE_SUGGESTIONS)
		case tracklist.REMOVE_FROM_PLAYLIST:
			selectedPlaylist := m.playlists.SelectedItem()
			cmd = m.removeFromPlaylist(selectedPlaylist, m.tracklist.Index())
			cmds = append(cmds, cmd)
		case tracklist.SEARCH:
			m.searchDialog.Title = "Search"
			m.searchDialog.Action = "search"
			m.isSearchActive = true
			m.Send(search.UPDATE_SUGGESTIONS)
		case tracklist.START_WAVE:
			cmd = m.startWaveOnSelected()
			cmds = append(cmds, cmd)
		case tracklist.START_ARTIST_WAVE:
			cmd = m.startArtistWaveOnSelected()
			cmds = append(cmds, cmd)
		case tracklist.WAVE_SETTINGS:
			m.waveDialog.SyncFromConfig()
			m.isWaveSettingsActive = true
		case tracklist.SHUFFLE:
			cmd = m.shufflePlaylist(m.playlists.SelectedItem())
			cmds = append(cmds, cmd)
		case tracklist.SHARE:
			if m.albumListActive() {
				break
			}
			link := api.ShareTrackLink(m.tracklist.SelectedItem().Track)
			if link != "" {
				m.clipboard.CopyText(link)
			}
		case tracklist.BACK:
			selectedPlaylist := m.playlists.SelectedItem()
			if len(selectedPlaylist.Albums) > 0 && selectedPlaylist.SelectedAlbum >= 0 {
				selectedPlaylist.SelectedTrack = selectedPlaylist.SelectedAlbum
				selectedPlaylist.SelectedAlbum = -1
				m.displayPlaylist(selectedPlaylist)
				m.indicateCurrentTrackPlaying(true)
				cmd = m.playlists.SetItem(m.playlists.Index(), selectedPlaylist)
				cmds = append(cmds, cmd)
			}
		}

	// player control update
	case tracker.Control:
		switch msg {
		case tracker.NEXT:
			m.nextTrack()
		case tracker.PREV:
			m.prevTrack()
		case tracker.LIKE:
			cmd = m.likePlayingTrack()
			cmds = append(cmds, cmd)
		case tracker.DISLIKE:
			cmd = m.dislikePlayingTrack()
			cmds = append(cmds, cmd)
		case tracker.REPEAT:
			// Redraws on next frame
		case tracker.REPLAY:
			track := m.tracker.CurrentTrack()
			if track != nil && track.Id != "" {
				m.playTrack(track)
			}
		case tracker.PLAY:
			if m.tracker.IsStoped() {
				cmd = m.playSelected()
				cmds = append(cmds, cmd)
			} else {
				m.mediaHandler.OnPlayPause()
			}
		case tracker.PAUSE:
			m.mediaHandler.OnPlayPause()
		case tracker.STOP:
			m.mediaHandler.OnEnded()
		case tracker.REWIND:
			m.mediaHandler.OnSeek(m.tracker.Position())
		case tracker.VOLUME:
			m.mediaHandler.OnVolume()
		case tracker.CACHE_TRACK:
			cmd = m.cacheCurrentTrack()
			cmds = append(cmds, cmd)
		case tracker.BUFFERING_COMPLETE:
			cacheMode := config.Current.CacheTracks
			if cacheMode == config.CACHE_ALL || (cacheMode == config.CACHE_LIKED_ONLY && m.likedTracksMap[m.tracker.CurrentTrack().Id]) {
				cmd = m.cacheCurrentTrack()
				cmds = append(cmds, cmd)
			}
		}

		m.tracker, cmd = m.tracker.Update(message)
		cmds = append(cmds, cmd)

	// search control update
	case search.Control:
		if m.isSearchActive {
			cmd = m.searchControl(msg)
			cmds = append(cmds, cmd)
		} else if m.isAddPlaylistActive {
			cmd = m.addPlaylistControl(msg)
			cmds = append(cmds, cmd)
		}

	// input dialog control update
	case input.Control:
		m.isRenamePlaylistActive = false
		cmd = m.renamePlaylistControl(msg)
		cmds = append(cmds, cmd)

	// wave settings dialog update
	case waveDialog.Control:
		m.isWaveSettingsActive = false
		if msg == waveDialog.APPLY {
			cmd = m.applyWaveSettings()
			cmds = append(cmds, cmd)
		}
		cmds = append(cmds, tea.ClearScreen)

	// cover loaded update
	case CoverLoadedMsg:
		m.coverData = msg.Data
		if m.coverData != nil {
			m.playlists.CoverLines = m.coverData.playlistLines(style.SidePanelWidth)
		} else {
			m.playlists.CoverLines = nil
		}

	default:
		if m.isLoading {
			m.spinner, cmd = m.spinner.Update(message)
			cmds = append(cmds, cmd)
		} else if m.isWaveSettingsActive {
			m.waveDialog, cmd = m.waveDialog.Update(message)
			cmds = append(cmds, cmd)
		} else if m.isSearchActive || m.isAddPlaylistActive {
			m.searchDialog, cmd = m.searchDialog.Update(message)
			cmds = append(cmds, cmd)
		} else if m.isRenamePlaylistActive {
			m.inputDialog, cmd = m.inputDialog.Update(message)
			cmds = append(cmds, cmd)
		} else {
			m.playlists, cmd = m.playlists.Update(message)
			cmds = append(cmds, cmd)
			m.tracklist, cmd = m.tracklist.Update(message)
			cmds = append(cmds, cmd)
			m.tracker, cmd = m.tracker.Update(message)
			cmds = append(cmds, cmd)
		}
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) View() string {
	if m.isLoading {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.spinner.View())
	}

	if m.isWaveSettingsActive {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.waveDialog.View())
	} else if m.isSearchActive || m.isAddPlaylistActive {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.searchDialog.View())
	} else if m.isRenamePlaylistActive {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.inputDialog.View())
	}

	return m.viewCompact()
}

func (m *Model) viewCompact() string {
	topTabs := m.renderPlaylistTabs(m.width)
	topH := lipgloss.Height(topTabs)

	m.tracker.SetWidth(m.width)
	trackerView := m.tracker.ViewCompact()
	trackerH := lipgloss.Height(trackerView)

	contentH := m.height - topH - trackerH
	if contentH < 6 {
		contentH = 6
	}

	var middleView string
	if config.Current.ShowCover && m.width >= 80 && contentH >= 12 {
		coverW := 32
		if m.width >= 120 {
			coverW = 36
		}
		tracklistW := m.width - coverW
		coverPanel := m.renderCoverPanel(coverW, contentH)
		m.tracklist.SetSize(tracklistW, contentH)
		tracklistView := m.tracklist.View()
		middleView = lipgloss.JoinHorizontal(lipgloss.Top, coverPanel, tracklistView)
	} else {
		m.tracklist.SetSize(m.width, contentH)
		middleView = m.tracklist.View()
	}

	view := lipgloss.JoinVertical(lipgloss.Left, topTabs, middleView, trackerView)
	if config.Current.ShowCover && m.width >= 80 && contentH >= 12 && m.coverData != nil {
		view = m.coverData.injectIntoView(view)
	}
	return view
}

func (m *Model) renderCoverPanel(width, height int) string {
	innerW := width - 3 // 1 left pad + 1 right pad + 1 right border
	if innerW < 10 {
		innerW = 10
	}

	maxCoverRows := height - 7
	if maxCoverRows > 15 {
		maxCoverRows = 15
	}
	if maxCoverRows < 6 {
		maxCoverRows = 6
	}

	var coverBlock string
	if m.coverData != nil {
		lines := m.coverData.SixelLines(innerW, maxCoverRows)
		if len(lines) > 0 {
			coverBlock = strings.Join(lines, "\n")
		}
	}
	if coverBlock == "" {
		placeholderH := maxCoverRows
		if placeholderH > 10 {
			placeholderH = 10
		}
		coverBlock = lipgloss.NewStyle().
			Width(innerW - 2).
			Height(placeholderH).
			Align(lipgloss.Center, lipgloss.Center).
			Border(lipgloss.NormalBorder()).
			BorderForeground(style.BorderColor).
			Foreground(style.InactiveTextColor).
			Render("NO COVER")
	}

	var parts []string
	parts = append(parts, coverBlock)

	if m.tracker != nil && !m.tracker.IsStoped() {
		track := m.tracker.CurrentTrack()
		if track != nil && track.Title != "" {
			title := track.Title
			if lipgloss.Width(title) > innerW {
				title = lipgloss.NewStyle().MaxWidth(innerW-2).Render(title) + ".."
			}
			artist := helpers.ArtistList(track.Artists)
			if lipgloss.Width(artist) > innerW {
				artist = lipgloss.NewStyle().MaxWidth(innerW-2).Render(artist) + ".."
			}
			parts = append(parts, "", style.TrackTitleStyle.Bold(true).Render(title), style.TrackArtistStyle.Render(artist))
			if len(track.Albums) > 0 && track.Albums[0].Title != "" {
				album := track.Albums[0].Title
				if lipgloss.Width(album) > innerW {
					album = lipgloss.NewStyle().MaxWidth(innerW-2).Render(album) + ".."
				}
				parts = append(parts, style.TrackVersionStyle.Render(album))
			}
		}
	}

	content := lipgloss.JoinVertical(lipgloss.Center, parts...)
	return lipgloss.NewStyle().
		Width(width - 1).
		MaxWidth(width).
		Height(height).
		Padding(1, 1, 0, 1).
		Align(lipgloss.Center, lipgloss.Top).
		Border(lipgloss.NormalBorder(), false, true, false, false).
		BorderForeground(style.BorderColor).
		Render(content)
}

func (m *Model) renderPlaylistTabs(width int) string {
	brand := lipgloss.NewStyle().
		Background(style.AccentColor).
		Foreground(style.BackgroundColor).
		Bold(true).
		Padding(0, 1).
		Render("YAMUSIC")

	var rightInfo []string
	if m.tracker != nil {
		switch m.tracker.RepeatMode() {
		case "all":
			rightInfo = append(rightInfo, style.AccentTextStyle.Bold(true).Render("[RPT:ALL]"))
		case "one":
			rightInfo = append(rightInfo, style.AccentTextStyle.Bold(true).Render("[RPT:1]"))
		}
		if config.Current.Crossfade {
			rightInfo = append(rightInfo, style.TrackVersionStyle.Render("[FADE]"))
		}
		vol := fmt.Sprintf("[VOL:%d%%]", int(m.tracker.Volume()*100))
		rightInfo = append(rightInfo, style.TrackVersionStyle.Render(vol))
	}
	rightMeta := strings.Join(rightInfo, " ")

	type renderedTab struct {
		text  string
		width int
		isSel bool
	}

	items := m.playlists.Items()
	var activeTabs []renderedTab
	selectedPos := 0
	tabNum := 0

	for i, it := range items {
		if !it.Active {
			continue
		}
		tabNum++
		name := strings.ToUpper(it.Name)
		if lipgloss.Width(name) > 14 {
			name = lipgloss.NewStyle().MaxWidth(12).Render(name) + ".."
		}
		label := fmt.Sprintf("%d:%s", tabNum, name)

		var tabStr string
		isSel := i == m.playlists.Index()
		if isSel {
			selectedPos = len(activeTabs)
			tabStr = lipgloss.NewStyle().
				Background(style.PlaylistSelectionColor).
				Foreground(style.AccentColor).
				Bold(true).
				Padding(0, 1).
				Render(label)
		} else {
			tabStr = lipgloss.NewStyle().
				Foreground(style.InactiveTextColor).
				Padding(0, 1).
				Render(label)
		}
		activeTabs = append(activeTabs, renderedTab{
			text:  tabStr,
			width: lipgloss.Width(tabStr),
			isSel: isSel,
		})
	}

	// Reserve space for brand + spacing + rightMeta + potential "< " / " >" indicators + padding(2)
	maxTabsW := width - lipgloss.Width(brand) - lipgloss.Width(rightMeta) - 10
	if maxTabsW < 16 {
		maxTabsW = 16
	}

	var visibleTabs []string
	if len(activeTabs) > 0 {
		left := selectedPos
		right := selectedPos
		usedW := activeTabs[selectedPos].width

		for {
			expanded := false
			if right+1 < len(activeTabs) && usedW+activeTabs[right+1].width <= maxTabsW {
				right++
				usedW += activeTabs[right].width
				expanded = true
			}
			if left-1 >= 0 && usedW+activeTabs[left-1].width <= maxTabsW {
				left--
				usedW += activeTabs[left].width
				expanded = true
			}
			if !expanded {
				break
			}
		}

		if left > 0 {
			visibleTabs = append(visibleTabs, style.TrackVersionStyle.Render("< "))
		}
		for i := left; i <= right; i++ {
			visibleTabs = append(visibleTabs, activeTabs[i].text)
		}
		if right < len(activeTabs)-1 {
			visibleTabs = append(visibleTabs, style.TrackVersionStyle.Render(" >"))
		}
	}

	leftPart := brand + " " + lipgloss.JoinHorizontal(lipgloss.Center, visibleTabs...)
	avail := width - lipgloss.Width(leftPart) - lipgloss.Width(rightMeta) - 2
	var fullBar string
	if avail > 0 {
		fullBar = leftPart + strings.Repeat(" ", avail) + rightMeta
	} else {
		fullBar = lipgloss.NewStyle().MaxWidth(width-2).Render(leftPart)
	}

	return lipgloss.NewStyle().
		Padding(0, 1).
		Border(lipgloss.NormalBorder(), false, false, true, false).
		BorderForeground(style.BorderColor).
		Width(width).
		MaxWidth(width).
		Render(fullBar)
}

//
// private methods
//

func (m *Model) resize(width, height int) {
	m.width, m.height = width, height

	m.playlists.SetSize(style.SidePanelWidth, height-4)
	if !m.isPlaylistHideOverride {
		m.playlists.Hidden = m.width < style.SidePanelAutohide
	}

	searchWidth := style.SearchModalWidth
	if searchWidth > m.width {
		searchWidth = m.width - 2
	}

	m.searchDialog.SetSize(searchWidth, m.height-4)
	m.waveDialog.SetSize(searchWidth, m.height-4)
	m.inputDialog.SetWidth(searchWidth)
}

func (m *Model) mediaHandle() {
	for msg := range m.mediaHandler.Message() {
		switch msg.Type {
		case handler.MSG_NEXT:
			m.Send(tracker.NEXT)
		case handler.MSG_PREVIOUS:
			m.Send(tracker.PREV)
		case handler.MSG_PLAY:
			m.tracker.Play()
			m.Send(tracker.PLAY)
		case handler.MSG_PAUSE:
			m.tracker.Pause()
			m.Send(tracker.PAUSE)
		case handler.MSG_PLAYPAUSE:
			if m.tracker.IsPlaying() {
				m.tracker.Pause()
				m.Send(tracker.PAUSE)
			} else {
				m.tracker.Play()
				m.Send(tracker.PLAY)
			}
		case handler.MSG_STOP:
			m.Send(tracker.STOP)
		case handler.MSG_SEEK:
			offset, ok := msg.Arg.(time.Duration)
			if ok {
				m.tracker.Rewind(offset)
			}
		case handler.MSG_SETPOS:
			pos, ok := msg.Arg.(time.Duration)
			if ok {
				m.tracker.SetPos(pos)
			}

		case handler.MSG_SET_SHUFFLE:
			val, ok := msg.Arg.(bool)
			if !ok || !val {
				break
			}
			currentPlaylist := m.playlists.Items()[m.currentPlaylistIndex]
			if len(currentPlaylist.Tracks) == 0 {
				break
			}
			if currentPlaylist.Kind >= playlist.LIKES {
				cmd := m.shufflePlaylist(currentPlaylist)
				m.Send(func() tea.Cmd {
					return cmd
				})
			}
		case handler.MSG_SET_VOLUME:
			vol, ok := msg.Arg.(float64)
			if ok {
				m.tracker.SetVolume(vol)
			}

		case handler.MSG_GET_PLAYBACKSTATUS:
			var state handler.PlaybackState
			if m.tracker.IsPlaying() {
				state = handler.STATE_PLAYING
			} else {
				if m.tracker.IsStoped() {
					state = handler.STATE_STOPED
				} else {
					state = handler.STATE_PAUSED
				}
			}
			m.mediaHandler.SendAnswer(state)
		case handler.MSG_GET_SHUFFLE:
			m.mediaHandler.SendAnswer(false)
		case handler.MSG_GET_METADATA:
			if m.tracker.IsStoped() {
				m.mediaHandler.SendAnswer(handler.TrackMetadata{})
				break
			}
			track := m.tracker.CurrentTrack()
			artists := make([]string, 0, len(track.Artists))
			for i := range track.Artists {
				artists = append(artists, track.Artists[i].Name)
			}
			albumArtists := make([]string, 0)
			var albumName string
			genre := make([]string, 0)
			if len(track.Albums) != 0 {
				for i := range track.Albums[0].Artists {
					albumArtists = append(albumArtists, track.Albums[0].Artists[i].Name)
				}
				albumName = track.Albums[0].Title
				genre = append(genre, track.Albums[0].Genre)
			}

			md := handler.TrackMetadata{
				TrackId:      track.Id,
				Length:       time.Duration(track.DurationMs) * time.Millisecond,
				CoverUrl:     m.coverFilePath(track),
				AlbumName:    albumName,
				AlbumArtists: albumArtists,
				Artists:      artists,
				Genre:        genre,
				Title:        track.Title,
				Url:          api.ShareTrackLink(track),
			}
			m.mediaHandler.SendAnswer(md)
		case handler.MSG_GET_VOLUME:
			m.mediaHandler.SendAnswer(m.tracker.Volume())
		case handler.MSG_GET_POSITION:
			m.mediaHandler.SendAnswer(m.tracker.Position())
		}
	}
}

func (m *Model) coverFilePath(track *api.Track) string {
	tempDir := filepath.Join(os.TempDir(), config.DirName)
	if os.MkdirAll(tempDir, 0755) != nil {
		return ""
	}
	return filepath.Join(tempDir, track.Id+".jpg")
}

func (m *Model) metadataFilePath() string {
	tempDir := filepath.Join(os.TempDir(), config.DirName)
	if os.MkdirAll(tempDir, 0755) != nil {
		return ""
	}
	return filepath.Join(tempDir, "metadata.mp3")
}

func (m *Model) applyWaveSettings() tea.Cmd {
	if m.client == nil {
		return nil
	}
	st, idx := m.playlists.GetFirst(playlist.MYWAVE)
	if st == nil || idx < 0 {
		return nil
	}
	session, err := m.client.RotorNewSessionSeeds(buildWaveSeeds())
	if err != nil || len(session.Sequence) == 0 {
		m.tracker.ShowError("wave settings")
		return nil
	}
	st.Name = "my wave"
	st.SessionId = session.RadioSessionId
	st.SessionBatch = session.BatchId
	if len(session.AcceptedSeeds) > 0 {
		st.StationId = session.AcceptedSeeds[0]
	}
	st.Tracks = []api.Track{session.Sequence[0].Track}
	st.SelectedTrack = 0
	st.CurrentTrack = 0
	cmd := m.playlists.SetItem(idx, st)
	m.playlists.Select(idx)
	m.displayPlaylist(st)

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

	return tea.Batch(cmd, m.playSelected())
}

func (m *Model) startWaveOnSelected() tea.Cmd {
	if m.client == nil || m.albumListActive() {
		return nil
	}
	selected := m.tracklist.SelectedItem()
	var track *api.Track
	if selected.Track != nil {
		track = selected.Track
	} else if !m.tracker.IsStoped() {
		track = m.tracker.CurrentTrack()
	}
	if track == nil || track.Id == "" {
		return nil
	}

	seed := fmt.Sprintf("track:%s", track.Id)
	seeds := []string{seed}
	if config.Current.Wave != nil {
		if l := config.Current.Wave.Language; l != "" && l != "any" {
			seeds = append(seeds, "settingLanguage:"+l)
		}
		if md := config.Current.Wave.Mood; md != "" && md != "all" {
			switch md {
			case "energetic":
				md = "active"
			case "happy":
				md = "fun"
			}
			seeds = append(seeds, "settingMoodEnergy:"+md)
		}
		if d := config.Current.Wave.Diversity; d != "" && d != "default" {
			seeds = append(seeds, "settingDiversity:"+d)
		}
	}

	session, err := m.client.RotorNewSessionSeeds(seeds)
	if err != nil || len(session.Sequence) == 0 {
		m.tracker.ShowError("start wave")
		return nil
	}

	var (
		st  *playlist.Item
		idx = -1
	)
	items := m.playlists.Items()
	for i, item := range items {
		if item.Kind == playlist.MYWAVE && item.StationId.Type == "track" {
			st = item
			idx = i
			break
		}
	}

	var insCmd tea.Cmd
	if st == nil {
		st = &playlist.Item{
			Kind:    playlist.MYWAVE,
			Active:  true,
			Subitem: true,
			Rotor:   true,
		}
		idx = 1
		insCmd = m.playlists.InsertItem(idx, st)
	}

	st.Name = fmt.Sprintf("wave: %s", track.Title)
	st.StationId = api.StationId{Type: "track", Tag: track.Id}
	st.SessionId = session.RadioSessionId
	st.SessionBatch = session.BatchId
	st.Tracks = []api.Track{session.Sequence[0].Track}
	st.SelectedTrack = 0
	st.CurrentTrack = 0

	cmd := m.playlists.SetItem(idx, st)
	m.playlists.Select(idx)
	m.displayPlaylist(st)
	m.tracklist.Title = fmt.Sprintf("Wave on: %s (%s)", track.Title, helpers.ArtistList(track.Artists))
	if insCmd != nil {
		return tea.Batch(insCmd, cmd, m.playSelected())
	}
	return tea.Batch(cmd, m.playSelected())
}

func (m *Model) startArtistWaveOnSelected() tea.Cmd {
	if m.client == nil || m.albumListActive() {
		return nil
	}
	selected := m.tracklist.SelectedItem()
	var track *api.Track
	if selected.Track != nil {
		track = selected.Track
	} else if !m.tracker.IsStoped() {
		track = m.tracker.CurrentTrack()
	}
	if track == nil || track.Id == "" || len(track.Artists) == 0 {
		return nil
	}

	artist := track.Artists[0]
	seed := fmt.Sprintf("artist:%d", artist.Id)
	seeds := []string{seed}
	if config.Current.Wave != nil {
		if l := config.Current.Wave.Language; l != "" && l != "any" {
			seeds = append(seeds, "settingLanguage:"+l)
		}
		if md := config.Current.Wave.Mood; md != "" && md != "all" {
			switch md {
			case "energetic":
				md = "active"
			case "happy":
				md = "fun"
			}
			seeds = append(seeds, "settingMoodEnergy:"+md)
		}
		if d := config.Current.Wave.Diversity; d != "" && d != "default" {
			seeds = append(seeds, "settingDiversity:"+d)
		}
	}

	session, err := m.client.RotorNewSessionSeeds(seeds)
	if err != nil || len(session.Sequence) == 0 {
		m.tracker.ShowError("start artist wave")
		return nil
	}

	var (
		st  *playlist.Item
		idx = -1
	)
	items := m.playlists.Items()
	for i, item := range items {
		if item.Kind == playlist.MYWAVE && item.StationId.Type == "artist" {
			st = item
			idx = i
			break
		}
	}

	var insCmd tea.Cmd
	if st == nil {
		st = &playlist.Item{
			Kind:    playlist.MYWAVE,
			Active:  true,
			Subitem: true,
			Rotor:   true,
		}
		idx = 1
		insCmd = m.playlists.InsertItem(idx, st)
	}

	st.Name = fmt.Sprintf("wave: %s", artist.Name)
	st.StationId = api.StationId{Type: "artist", Tag: fmt.Sprintf("%d", artist.Id)}
	st.SessionId = session.RadioSessionId
	st.SessionBatch = session.BatchId
	st.Tracks = []api.Track{session.Sequence[0].Track}
	st.SelectedTrack = 0
	st.CurrentTrack = 0

	cmd := m.playlists.SetItem(idx, st)
	m.playlists.Select(idx)
	m.displayPlaylist(st)
	m.tracklist.Title = fmt.Sprintf("Wave on artist: %s", artist.Name)
	if insCmd != nil {
		return tea.Batch(insCmd, cmd, m.playSelected())
	}
	return tea.Batch(cmd, m.playSelected())
}
