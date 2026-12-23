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

type drawSixelMsg struct {
	seq uint64
}

func (m *Model) scheduleSixelDraw() tea.Cmd {
	m.sixelSeq++
	seq := m.sixelSeq
	return tea.Tick(60*time.Millisecond, func(time.Time) tea.Msg {
		return drawSixelMsg{seq: seq}
	})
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

	focusPanel  int // 0 = tracklist, 1 = library
	rightTab    int // 0 = wave, 1 = lyrics (in triple layout)
	showAllKeys bool
	sixelSeq    uint64
	playSeq     uint64
	suggestSeq  uint64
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
		if msg == RECONNECT_READY {
			if m.client == nil && !m.isLoading {
				m.isLoading = true
				cmd = m.playlists.Reset()
				go m.initialLoad()
				return m, tea.Batch(cmd, m.spinner.Tick)
			}
			return m, nil
		}
		m.isLoading = false
		return m, tea.Batch(model.Cmd(playlist.CURSOR_UP), m.scheduleSixelDraw())

	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		return m, tea.Batch(tea.ClearScreen, m.scheduleSixelDraw())

	case drawSixelMsg:
		if msg.seq != m.sixelSeq {
			return m, nil
		}
		if !m.isLoading && !m.showAllKeys && !m.isWaveSettingsActive && !m.isSearchActive && !m.isAddPlaylistActive && !m.isRenamePlaylistActive {
			if m.coverData != nil && m.coverData.sixel != "" {
				if row, col := m.coverPosition(); row > 0 && col > 0 {
					fmt.Fprintf(os.Stdout, "\x1b[s\x1b[%d;%dH%s\x1b[u", row, col, m.coverData.sixel)
				}
			}
		}
		return m, nil

	case tea.KeyMsg:
		controls := config.Current.Controls
		keypress := msg.String()

		switch {
		case keypress == "f2" || keypress == "ctrl+l":
			return m, tea.Batch(m.toggleLayout(), m.scheduleSixelDraw())
		case keypress == "u" && !m.isSearchActive && !m.isAddPlaylistActive && !m.isRenamePlaylistActive && !m.isWaveSettingsActive && !m.showAllKeys:
			config.Current.Uncensored = !config.Current.Uncensored
			_ = config.Save()
			return m, nil
		case keypress == "tab" && config.Current.Layout == "triple" && !m.isSearchActive && !m.isAddPlaylistActive && !m.isRenamePlaylistActive && !m.isWaveSettingsActive:
			m.rightTab = (m.rightTab + 1) % 2
			if m.rightTab == 0 {
				return m, m.scheduleSixelDraw()
			}
			return m, nil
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
			m.showAllKeys = !m.showAllKeys
			if !m.showAllKeys {
				return m, tea.Batch(tea.ClearScreen, m.scheduleSixelDraw())
			}
			return m, tea.ClearScreen
		case m.showAllKeys && controls.Cancel.Contains(keypress):
			m.showAllKeys = false
			return m, tea.Batch(tea.ClearScreen, m.scheduleSixelDraw())
		case controls.PlayerToggleLyrics.Contains(keypress) && !m.isSearchActive && !m.isAddPlaylistActive && !m.isRenamePlaylistActive && !m.isWaveSettingsActive:
			m.tracker, cmd = m.tracker.Update(message)
			cmds = append(cmds, cmd)
			if config.Current.Layout == "triple" {
				if m.tracker.ShowLyrics() {
					m.rightTab = 1
				} else {
					m.rightTab = 0
					cmds = append(cmds, m.scheduleSixelDraw())
				}
			} else {
				cmds = append(cmds, m.scheduleSixelDraw())
			}
			return m, tea.Batch(cmds...)
		case controls.Reload.Contains(keypress):
			if !m.isLoading {
				m.isLoading = true
				cmd = m.playlists.Reset()
				cmds = append(cmds, cmd)
				cmds = append(cmds, m.spinner.Tick)
				go m.initialLoad()
			}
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
			m.focusPanel = 1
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
			if selectedPlaylist.Kind == playlist.ARTIST && !selectedPlaylist.ArtistLoaded && !m.isLoading {
				m.isLoading = true
				cmds = append(cmds, m.spinner.Tick, m.fetchArtistCardDataCmd(selectedPlaylist))
			}
			cmds = append(cmds, m.scheduleSixelDraw())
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
			m.focusPanel = 0
			cmd = m.playSelected()
			cmds = append(cmds, cmd, m.scheduleSixelDraw())
		case tracklist.CURSOR_UP, tracklist.CURSOR_DOWN:
			m.focusPanel = 0
			currentPlaylist := m.playlists.SelectedItem()
			cursorIndex := m.tracklist.Index()
			currentPlaylist.SelectedTrack = cursorIndex
			cmd = m.playlists.SetItem(m.playlists.Index(), currentPlaylist)
			cmds = append(cmds, cmd, m.scheduleSixelDraw())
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
			if track.Track == nil || len(track.Track.Artists) == 0 {
				break
			}
			m.isLoading = true
			cmds = append(cmds, m.spinner.Tick, m.openArtistCardsCmd(track.Track.Artists))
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
		case tracklist.ARTIST_TAB_POPULAR:
			cmds = append(cmds, m.switchArtistTab(0))
		case tracklist.ARTIST_TAB_ALBUMS:
			cmds = append(cmds, m.switchArtistTab(1))
		case tracklist.ARTIST_TAB_ALL:
			cmds = append(cmds, m.switchArtistTab(2))
		case tracklist.ARTIST_TAB_PREV:
			if pl := m.playlists.SelectedItem(); pl != nil && pl.Kind == playlist.ARTIST {
				cmds = append(cmds, m.switchArtistTab((pl.ArtistTab+2)%3))
			}
		case tracklist.ARTIST_TAB_NEXT:
			if pl := m.playlists.SelectedItem(); pl != nil && pl.Kind == playlist.ARTIST {
				cmds = append(cmds, m.switchArtistTab((pl.ArtistTab+1)%3))
			}
		}

	// player control update
	case tracker.Control:
		switch msg {
		case tracker.NEXT:
			cmd = m.nextTrack()
			cmds = append(cmds, cmd)
		case tracker.PREV:
			cmd = m.prevTrack()
			cmds = append(cmds, cmd)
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
				cmd = m.playTrack(track)
				cmds = append(cmds, cmd)
			}
		case tracker.PLAY:
			if m.tracker.IsStoped() {
				cmd = m.playSelected()
				cmds = append(cmds, cmd)
			} else {
				m.mediaHandler.OnPlayPause()
			}
			cmds = append(cmds, m.scheduleSixelDraw())
		case tracker.PAUSE:
			m.mediaHandler.OnPlayPause()
		case tracker.STOP:
			m.playSeq++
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
			cmds = append(cmds, m.scheduleSixelDraw())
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
		if !m.isSearchActive && !m.isAddPlaylistActive {
			cmds = append(cmds, m.scheduleSixelDraw())
		}

	// input dialog control update
	case input.Control:
		m.isRenamePlaylistActive = false
		cmd = m.renamePlaylistControl(msg)
		cmds = append(cmds, cmd, m.scheduleSixelDraw())

	// wave settings dialog update
	case waveDialog.Control:
		m.isWaveSettingsActive = false
		if msg == waveDialog.APPLY {
			cmd = m.applyWaveSettings()
			cmds = append(cmds, cmd)
		}
		cmds = append(cmds, tea.ClearScreen, m.scheduleSixelDraw())

	// cover loaded update
	case CoverLoadedMsg:
		m.coverData = msg.Data
		if m.coverData != nil {
			m.playlists.CoverLines = m.coverData.playlistLines(style.SidePanelWidth)
			cmds = append(cmds, m.scheduleSixelDraw())
		} else {
			m.playlists.CoverLines = nil
		}

	case trackLoadedMsg:
		cmds = append(cmds, m.handleTrackLoadedMsg(msg))
	case rotorTracksMsg:
		m.handleRotorTracksMsg(msg)
	case likeResultMsg:
		cmds = append(cmds, m.handleLikeResultMsg(msg))
	case cacheTrackDoneMsg:
		cmds = append(cmds, m.handleCacheTrackDoneMsg(msg))
	case playlistAddedMsg:
		cmds = append(cmds, m.handlePlaylistAddedMsg(msg))
	case playlistRenamedMsg:
		cmds = append(cmds, m.handlePlaylistRenamedMsg(msg))
	case playlistRemovedMsg:
		cmds = append(cmds, m.handlePlaylistRemovedMsg(msg))
	case playlistTrackRemovedMsg:
		cmds = append(cmds, m.handlePlaylistTrackRemovedMsg(msg))
	case albumLoadedMsg:
		cmds = append(cmds, m.handleAlbumLoadedMsg(msg))
	case searchSuggestMsg:
		m.handleSearchSuggestMsg(msg)
	case searchResultsMsg:
		cmds = append(cmds, m.handleSearchResultsMsg(msg))
	case artistCardsLoadedMsg:
		cmds = append(cmds, m.handleArtistCardsLoadedMsg(msg))
	case artistCardDataMsg:
		cmds = append(cmds, m.handleArtistCardDataMsg(msg))
	case artistAllTracksMsg:
		cmds = append(cmds, m.handleArtistAllTracksMsg(msg))
	case waveSessionMsg:
		cmds = append(cmds, m.handleWaveSessionMsg(msg))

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

	if m.showAllKeys {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.renderHelpModal())
	} else if m.isWaveSettingsActive {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.waveDialog.View())
	} else if m.isSearchActive || m.isAddPlaylistActive {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.searchDialog.View())
	} else if m.isRenamePlaylistActive {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.inputDialog.View())
	}

	if config.Current.Layout == "triple" {
		return m.viewTriple()
	}
	return m.viewBento()
}

func (m *Model) toggleLayout() tea.Cmd {
	if config.Current.Layout == "triple" {
		config.Current.Layout = "bento"
	} else {
		config.Current.Layout = "triple"
	}
	_ = config.Save()
	m.resize(m.width, m.height)
	return tea.ClearScreen
}

func (m *Model) bentoLayoutDims(playerH, hintH int) (bodyH, sideW, rightW, libH, nowPlayingH int) {
	bodyH = m.height - playerH - hintH
	if bodyH < 10 {
		bodyH = 10
	}
	if m.width >= 56 && !m.playlists.Hidden {
		switch {
		case m.width >= 115:
			sideW = 32
		case m.width >= 76:
			sideW = 28
		default:
			sideW = 22
		}
		rightW = m.width - sideW

		nowPlayingH = bodyH * 46 / 100
		minNow := 11
		if bodyH < 18 {
			minNow = 7
		}
		if nowPlayingH < minNow {
			nowPlayingH = minNow
		}
		if nowPlayingH > 22 {
			nowPlayingH = 22
		}
		libH = bodyH - nowPlayingH
		minLib := 6
		if bodyH < 13 {
			minLib = bodyH / 2
		}
		if libH < minLib {
			libH = minLib
			nowPlayingH = bodyH - libH
		}
	} else {
		rightW = m.width
	}
	return
}

func (m *Model) tripleLayoutDims(playerH int) (bodyH, libW, midW, rightW int) {
	bodyH = m.height - playerH
	if bodyH < 10 {
		bodyH = 10
	}

	if m.width >= 56 && !m.playlists.Hidden {
		switch {
		case m.width >= 120:
			libW = 25
		case m.width >= 76:
			libW = 22
		default:
			libW = 18
		}
	}

	if m.width >= 84 {
		switch {
		case m.width >= 135:
			rightW = 32
		case m.width >= 105:
			rightW = 28
		default:
			rightW = 22
		}
	}

	midW = m.width - libW - rightW
	if midW < 26 {
		rightW = 0
		midW = m.width - libW
	}
	return
}

func (m *Model) viewBento() string {
	playerView := m.tracker.ViewBentoPlayer(m.width)
	playerH := lipgloss.Height(playerView)

	hintLine := lipgloss.NewStyle().
		Foreground(style.InactiveTextColor).
		MaxWidth(m.width).
		Render("  [Space] Play/Pause   [Ctrl+↑/↓] Library   [l] Like   [t] Lyrics   [Ctrl+F] Search   [w/W] Wave   [F2] Style   [?] Help")
	hintH := 1

	bodyH, sideW, rightW, libH, nowPlayingH := m.bentoLayoutDims(playerH, hintH)

	trackTitle := m.tracklist.Title
	if trackTitle == "" {
		trackTitle = "Tracks"
	}

	rightBadge := "[BENTO]"
	if config.Current.Uncensored {
		rightBadge = "[BENTO · UNCENS]"
	}

	renderRightCol := func(rw int) string {
		if m.tracker.ShowLyrics() && bodyH >= 10 {
			lyricsH := 7
			if bodyH < 16 {
				lyricsH = 5
			}
			tlH := bodyH - lyricsH
			m.tracklist.SetSize(rw-2, tlH-2)
			tlBox := style.RenderTitledBox(trackTitle, rightBadge, rw, tlH, m.focusPanel == 0, m.tracklist.View())
			lyrContent := m.tracker.RenderLyricsPanel(rw-2, lyricsH-2)
			lyrBox := style.RenderTitledBox("Lyrics", "[t]", rw, lyricsH, false, lyrContent)
			return lipgloss.JoinVertical(lipgloss.Left, tlBox, lyrBox)
		}
		m.tracklist.SetSize(rw-2, bodyH-2)
		return style.RenderTitledBox(trackTitle, rightBadge, rw, bodyH, m.focusPanel == 0, m.tracklist.View())
	}

	var mainRow string
	if sideW > 0 {
		libContent := m.renderLibraryContent(sideW-2, libH-2)
		libBox := style.RenderTitledBox("YAMUSIC", "", sideW, libH, m.focusPanel == 1, libContent)

		nowContent := m.renderNowPlayingBento(sideW-2, nowPlayingH-2)
		nowBox := style.RenderTitledBox("Сейчас играет", "", sideW, nowPlayingH, false, nowContent)

		leftCol := lipgloss.JoinVertical(lipgloss.Left, libBox, nowBox)
		rightCol := renderRightCol(rightW)

		mainRow = lipgloss.JoinHorizontal(lipgloss.Top, leftCol, rightCol)
	} else {
		mainRow = renderRightCol(m.width)
	}

	return lipgloss.JoinVertical(lipgloss.Left, mainRow, playerView, hintLine)
}

func (m *Model) viewTriple() string {
	playerView := m.tracker.ViewTriplePlayer(m.width)
	playerH := lipgloss.Height(playerView)

	bodyH, libW, midW, rightW := m.tripleLayoutDims(playerH)

	trackTitle := m.tracklist.Title
	if trackTitle == "" {
		trackTitle = "Tracks"
	}

	var cols []string
	if libW > 0 {
		libContent := m.renderLibraryContent(libW-2, bodyH-2)
		libBox := style.RenderTitledBox("Library", "", libW, bodyH, m.focusPanel == 1, libContent)
		cols = append(cols, libBox)
	}

	m.tracklist.SetSize(midW-2, bodyH-2)
	tlContent := m.tracklist.View()
	tlBox := style.RenderTitledBox(trackTitle, "[F2:Style]", midW, bodyH, m.focusPanel == 0, tlContent)
	cols = append(cols, tlBox)

	if rightW > 0 {
		rightTitle := "[Wave] Lyrics"
		if m.rightTab == 1 {
			rightTitle = "Wave [Lyrics]"
		}
		rightContent := m.renderRightPanelTriple(rightW-2, bodyH-2)
		rightBox := style.RenderTitledBox(rightTitle, "[Tab]", rightW, bodyH, false, rightContent)
		cols = append(cols, rightBox)
	}

	mainRow := lipgloss.JoinHorizontal(lipgloss.Top, cols...)
	return lipgloss.JoinVertical(lipgloss.Left, mainRow, playerView)
}

func (m *Model) coverPosition() (int, int) {
	if m.coverData == nil || !config.Current.ShowCover {
		return 0, 0
	}

	if config.Current.Layout == "triple" {
		if m.rightTab != 0 {
			return 0, 0
		}
		_, libW, midW, rightW := m.tripleLayoutDims(3)
		if rightW == 0 || midW < 26 {
			return 0, 0
		}
		row := 2
		col := libW + midW + 2 + m.coverData.pad
		return row, col
	}

	// bento layout
	_, sideW, _, libH, nowPlayingH := m.bentoLayoutDims(4, 1)
	if sideW == 0 || nowPlayingH-2 < 5 {
		return 0, 0
	}

	row := libH + 2
	col := 2 + m.coverData.pad
	return row, col
}

func (m *Model) renderLibraryContent(innerW, innerH int) string {
	if innerH < 1 || innerW < 4 {
		return ""
	}
	items := m.playlists.Items()
	if len(items) == 0 {
		return ""
	}

	selIdx := m.playlists.Index()
	if selIdx < 0 {
		selIdx = 0
	}
	if selIdx >= len(items) {
		selIdx = len(items) - 1
	}

	start := 0
	if len(items) > innerH {
		half := innerH / 2
		start = selIdx - half
		if start < 0 {
			start = 0
		}
		if start+innerH > len(items) {
			start = len(items) - innerH
		}
	}
	end := start + innerH
	if end > len(items) {
		end = len(items)
	}

	var lines []string
	for i := start; i < end; i++ {
		it := items[i]
		if !it.Active {
			if it.Name == "" {
				lines = append(lines, "")
				continue
			}
			headerName := strings.TrimSuffix(it.Name, ":")
			hdr := " ── " + headerName + " "
			if rem := innerW - lipgloss.Width(hdr) - 1; rem > 0 {
				hdr += strings.Repeat("─", rem)
			}
			lines = append(lines, style.TrackVersionStyle.MaxWidth(innerW).Render(hdr))
			continue
		}

		prefix := "   "
		if i == selIdx {
			prefix = style.AccentTextStyle.Bold(true).Render(" ▸ ")
		} else if it.Subitem {
			prefix = "   "
		}

		name := it.Name
		maxNameW := innerW - 4
		if maxNameW < 4 {
			maxNameW = 4
		}
		if lipgloss.Width(name) > maxNameW {
			name = lipgloss.NewStyle().MaxWidth(maxNameW-2).Render(name) + ".."
		}

		var line string
		if i == selIdx {
			line = prefix + style.AccentTextStyle.Bold(true).Render(name)
			pad := innerW - lipgloss.Width(line)
			if pad > 0 {
				line += strings.Repeat(" ", pad)
			}
			line = lipgloss.NewStyle().Background(style.PlaylistSelectionColor).Width(innerW).Render(line)
		} else {
			line = prefix + lipgloss.NewStyle().Foreground(style.NormalTextColor).Render(name)
		}
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

func (m *Model) renderNowPlayingBento(innerW, innerH int) string {
	if innerW < 8 || innerH < 2 {
		return ""
	}

	var parts []string
	if innerH >= 5 {
		maxCoverRows := innerH - 4
		if innerH <= 6 {
			maxCoverRows = innerH - 2
		}
		if maxCoverRows > 13 {
			maxCoverRows = 13
		}
		if maxCoverRows < 3 {
			maxCoverRows = 3
		}

		var coverBlock string
		if config.Current.ShowCover && m.coverData != nil {
			lines := m.coverData.SixelLines(innerW, maxCoverRows)
			if len(lines) > 0 {
				coverBlock = strings.Join(lines, "\n")
			}
		}
		if coverBlock == "" {
			phH := maxCoverRows
			if phH > 6 {
				phH = 6
			}
			phW := innerW - 6
			if phW < 10 {
				phW = 10
			}
			box := lipgloss.NewStyle().
				Width(phW).
				Height(phH).
				Align(lipgloss.Center, lipgloss.Center).
				Border(lipgloss.RoundedBorder()).
				BorderForeground(style.BorderColor).
				Foreground(style.InactiveTextColor).
				Render("NO COVER")
			coverBlock = lipgloss.PlaceHorizontal(innerW, lipgloss.Center, box)
		}
		parts = append(parts, coverBlock)
	}

	if m.tracker != nil && !m.tracker.IsStoped() {
		track := m.tracker.CurrentTrack()
		if track != nil && track.Title != "" {
			likeStr := ""
			if m.likedTracksMap[track.Id] {
				likeStr = style.AccentTextStyle.Bold(true).Render("★")
			}

			titleMax := innerW - 4
			if likeStr != "" {
				titleMax -= 2
			}
			title := track.Title
			if lipgloss.Width(title) > titleMax {
				title = lipgloss.NewStyle().MaxWidth(titleMax-2).Render(title) + ".."
			}
			titleLine := "  " + style.TrackTitleStyle.Bold(true).Render(title)
			if likeStr != "" {
				gap := innerW - lipgloss.Width(titleLine) - 2
				if gap < 1 {
					gap = 1
				}
				titleLine += strings.Repeat(" ", gap) + likeStr
			}

			sub := helpers.ArtistList(track.Artists)
			if len(track.Albums) > 0 && track.Albums[0].Title != "" {
				sub += " · " + track.Albums[0].Title
			}
			if lipgloss.Width(sub) > innerW-3 {
				sub = lipgloss.NewStyle().MaxWidth(innerW-5).Render(sub) + ".."
			}
			subLine := "  " + style.TrackArtistStyle.Render(sub)

			if innerH >= 7 {
				parts = append(parts, "", titleLine, subLine)
			} else {
				parts = append(parts, titleLine, subLine)
			}
		}
	}

	return strings.Join(parts, "\n")
}

func (m *Model) renderRightPanelTriple(innerW, innerH int) string {
	if innerW < 8 || innerH < 6 {
		return ""
	}

	maxCoverRows := innerH / 3
	if maxCoverRows > 10 {
		maxCoverRows = 10
	}
	if maxCoverRows < 4 {
		maxCoverRows = 4
	}

	var parts []string
	if m.rightTab == 0 && config.Current.ShowCover && m.coverData != nil {
		lines := m.coverData.SixelLines(innerW, maxCoverRows)
		if len(lines) > 0 {
			parts = append(parts, strings.Join(lines, "\n"))
		}
	}

	if m.tracker != nil && !m.tracker.IsStoped() {
		track := m.tracker.CurrentTrack()
		if track != nil && track.Title != "" {
			title := track.Title
			if lipgloss.Width(title) > innerW-4 {
				title = lipgloss.NewStyle().MaxWidth(innerW-6).Render(title) + ".."
			}
			artist := helpers.ArtistList(track.Artists)
			if lipgloss.Width(artist) > innerW-4 {
				artist = lipgloss.NewStyle().MaxWidth(innerW-6).Render(artist) + ".."
			}
			if m.rightTab == 0 {
				parts = append(parts, "")
			}
			parts = append(parts, "  "+style.TrackTitleStyle.Bold(true).Render(title), "  "+style.TrackArtistStyle.Render(artist))
		}
	}

	sep := " " + lipgloss.NewStyle().Foreground(style.BorderColor).Render(strings.Repeat("─", innerW-2))
	parts = append(parts, sep)

	usedLines := lipgloss.Height(strings.Join(parts, "\n"))
	remH := innerH - usedLines - 1
	if remH < 3 {
		remH = 3
	}

	if m.rightTab == 1 {
		parts = append(parts, m.tracker.RenderLyricsPanel(innerW, remH))
	} else {
		mood := "all"
		div := "default"
		lang := "any"
		if config.Current.Wave != nil {
			if config.Current.Wave.Mood != "" {
				mood = config.Current.Wave.Mood
			}
			if config.Current.Wave.Diversity != "" {
				div = config.Current.Wave.Diversity
			}
			if config.Current.Wave.Language != "" {
				lang = config.Current.Wave.Language
			}
		}
		parts = append(parts,
			"  "+style.AccentTextStyle.Bold(true).Render("WAVE TUNING"),
			fmt.Sprintf("  %s  %s", style.TrackVersionStyle.Render("Mood:     "), style.TrackTitleStyle.Render(mood)),
			fmt.Sprintf("  %s  %s", style.TrackVersionStyle.Render("Diversity:"), style.TrackTitleStyle.Render(div)),
			fmt.Sprintf("  %s  %s", style.TrackVersionStyle.Render("Language: "), style.TrackTitleStyle.Render(lang)),
			"",
			"  "+style.TrackVersionStyle.Render("[W] Tune  [Tab] Lyrics"),
		)
	}

	return strings.Join(parts, "\n")
}

func (m *Model) renderHelpModal() string {
	w := 68
	if m.width-4 < w {
		w = m.width - 4
	}
	if w < 36 {
		w = 36
	}

	row := func(k, desc string) string {
		keySt := style.AccentTextStyle.Bold(true).Render(fmt.Sprintf("  %-18s", k))
		descSt := style.TrackTitleStyle.Render(desc)
		return keySt + descSt
	}
	sec := func(title string) string {
		return "  " + style.TrackArtistStyle.Bold(true).Render(title)
	}

	lines := []string{
		"",
		sec("PLAYER & PLAYBACK"),
		row("Space", "Play / Pause"),
		row("← / →", "Previous / Next track"),
		row("Ctrl+← / Ctrl+→", "Seek backward / forward"),
		row("+ / -", "Volume up / down"),
		row("r", "Cycle repeat mode (off / all / one)"),
		row("t", "Toggle synced lyrics"),
		row("L", "Like / Unlike playing track"),
		row("d / x", "Dislike & skip (in wave)"),
		row("S", "Cache current track"),
		row("u", "Toggle Uncensored mode (community catalog)"),
		"",
		sec("LIBRARY & WAVE"),
		row("↑ / ↓", "Navigate tracks"),
		row("Enter", "Play selected track"),
		row("Ctrl+↑ / Ctrl+↓", "Switch playlist / wave"),
		row("Ctrl+f", "Search tracks, artists & mood waves"),
		row("Ctrl+j", "Open artist card for selected track"),
		row("1 / 2 / 3", "Artist card tabs (Popular / Albums / Search)"),
		row("Backspace", "Back from album to albums list"),
		row("w / A", "Start wave on selected track / artist"),
		row("W / Ctrl+w", "Open My Wave settings"),
		row("l / a / Ctrl+x", "Like track / Add to playlist / Shuffle"),
		"",
		sec("INTERFACE"),
		row("F2 / Ctrl+l", "Switch UI layout (Bento <-> Triple)"),
		row("Tab", "Switch right panel (Wave <-> Lyrics in Triple)"),
		row("? / Esc", "Toggle / Close this help"),
		row("Ctrl+q", "Quit"),
		"",
	}

	h := len(lines) + 2
	if h > m.height-2 {
		h = m.height - 2
	}
	return style.RenderTitledBox("Keyboard Shortcuts", "[?/Esc]", w, h, true, strings.Join(lines, "\n"))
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

type waveSessionMsg struct {
	kind    string // "settings", "track", "artist"
	track   *api.Track
	artist  api.Artist
	session api.StationTracks
	err     error
}

func (m *Model) applyWaveSettings() tea.Cmd {
	if m.client == nil {
		return nil
	}
	st, idx := m.playlists.GetFirst(playlist.MYWAVE)
	if st == nil || idx < 0 {
		return nil
	}
	client := m.client
	seeds := buildWaveSeeds()
	return func() tea.Msg {
		session, err := client.RotorNewSessionSeeds(seeds)
		return waveSessionMsg{
			kind:    "settings",
			session: session,
			err:     err,
		}
	}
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

	client := m.client
	trackCopy := *track
	return func() tea.Msg {
		session, err := client.RotorNewSessionSeeds(seeds)
		return waveSessionMsg{
			kind:    "track",
			track:   &trackCopy,
			session: session,
			err:     err,
		}
	}
}

func (m *Model) switchArtistTab(tab int) tea.Cmd {
	pl := m.playlists.SelectedItem()
	if pl == nil || pl.Kind != playlist.ARTIST {
		return nil
	}
	pl.ArtistTab = tab
	pl.SelectedAlbum = -1
	pl.SelectedTrack = 0

	var cmds []tea.Cmd
	switch tab {
	case 0:
		pl.Tracks = pl.ArtistPopular
	case 2:
		if pl.ArtistAllLoaded {
			pl.Tracks = pl.ArtistAllTracks
		} else {
			pl.Tracks = nil
			if !m.isLoading {
				m.isLoading = true
				cmds = append(cmds, m.spinner.Tick, m.fetchArtistAllTracksCmd(pl))
			}
		}
	}

	m.displayPlaylist(pl)
	m.indicateCurrentTrackPlaying(m.tracker.IsPlaying())
	cmds = append(cmds, m.playlists.SetItem(m.playlists.Index(), pl), m.scheduleSixelDraw())
	return tea.Batch(cmds...)
}

func (m *Model) startArtistWaveOnSelected() tea.Cmd {
	if m.client == nil {
		return nil
	}

	var artist api.Artist
	if selectedPl := m.playlists.SelectedItem(); selectedPl != nil && selectedPl.Kind == playlist.ARTIST && selectedPl.Artist != nil && selectedPl.Artist.Id > 0 {
		artist = *selectedPl.Artist
	} else {
		if m.albumListActive() {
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
		artist = track.Artists[0]
	}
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

	client := m.client
	return func() tea.Msg {
		session, err := client.RotorNewSessionSeeds(seeds)
		return waveSessionMsg{
			kind:    "artist",
			artist:  artist,
			session: session,
			err:     err,
		}
	}
}

func (m *Model) handleWaveSessionMsg(msg waveSessionMsg) tea.Cmd {
	switch msg.kind {
	case "settings":
		if msg.err != nil || len(msg.session.Sequence) == 0 {
			m.tracker.ShowError("wave settings")
			return nil
		}
		st, idx := m.playlists.GetFirst(playlist.MYWAVE)
		if st == nil || idx < 0 {
			return nil
		}
		st.Name = "my wave"
		st.SessionId = msg.session.RadioSessionId
		st.SessionBatch = msg.session.BatchId
		if len(msg.session.AcceptedSeeds) > 0 {
			st.StationId = msg.session.AcceptedSeeds[0]
		}
		st.Tracks = []api.Track{msg.session.Sequence[0].Track}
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

	case "track":
		if msg.err != nil || len(msg.session.Sequence) == 0 || msg.track == nil {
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
		st.Name = fmt.Sprintf("wave: %s", msg.track.Title)
		st.StationId = api.StationId{Type: "track", Tag: msg.track.Id}
		st.SessionId = msg.session.RadioSessionId
		st.SessionBatch = msg.session.BatchId
		st.Tracks = []api.Track{msg.session.Sequence[0].Track}
		st.SelectedTrack = 0
		st.CurrentTrack = 0

		cmd := m.playlists.SetItem(idx, st)
		m.playlists.Select(idx)
		m.displayPlaylist(st)
		m.tracklist.Title = fmt.Sprintf("Wave on: %s (%s)", msg.track.Title, helpers.ArtistList(msg.track.Artists))
		if insCmd != nil {
			return tea.Batch(insCmd, cmd, m.playSelected())
		}
		return tea.Batch(cmd, m.playSelected())

	case "artist":
		if msg.err != nil || len(msg.session.Sequence) == 0 {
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
		st.Name = fmt.Sprintf("wave: %s", msg.artist.Name)
		st.StationId = api.StationId{Type: "artist", Tag: fmt.Sprintf("%d", msg.artist.Id)}
		st.SessionId = msg.session.RadioSessionId
		st.SessionBatch = msg.session.BatchId
		st.Tracks = []api.Track{msg.session.Sequence[0].Track}
		st.SelectedTrack = 0
		st.CurrentTrack = 0

		cmd := m.playlists.SetItem(idx, st)
		m.playlists.Select(idx)
		m.displayPlaylist(st)
		m.tracklist.Title = fmt.Sprintf("Wave on artist: %s", msg.artist.Name)
		if insCmd != nil {
			return tea.Batch(insCmd, cmd, m.playSelected())
		}
		return tea.Batch(cmd, m.playSelected())
	}
	return nil
}
