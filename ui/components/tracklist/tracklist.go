package tracklist

import (
	"fmt"
	"strings"

	"github.com/dece2183/yamusic-tui/config"
	"github.com/dece2183/yamusic-tui/ui/model"
	"github.com/dece2183/yamusic-tui/ui/style"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type Control uint

const (
	PLAY Control = iota
	CURSOR_UP
	CURSOR_DOWN
	PAGE_UP
	PAGE_DOWN
	SEARCH
	SHUFFLE
	SHARE
	LIKE
	SHOW_ARTIST
	START_WAVE
	START_ARTIST_WAVE
	WAVE_SETTINGS
	ADD_TO_PLAYLIST
	REMOVE_FROM_PLAYLIST
	BACK
	TOGGLE_VIEW
	ARTIST_TAB_POPULAR
	ARTIST_TAB_ALBUMS
	ARTIST_TAB_ALL
	ARTIST_TAB_PREV
	ARTIST_TAB_NEXT
)

type Model struct {
	program          *tea.Program
	list             list.Model
	help             help.Model
	helpMap          *helpKeyMap
	width, height    int
	Hidden           bool
	Title            string
	Shufflable       bool
	ArtistCardActive bool
	ArtistName       string
	ArtistGenres     string
	ArtistTab        int
	ArtistAlbumTitle string
}

func New(p *tea.Program, likesMap *map[string]bool, cacheMap *map[string]bool) *Model {
	m := &Model{
		program: p,
		help:    help.New(),
		helpMap: newHelpMap(),
		Title:   "Tracks",
	}

	controls := config.Current.Controls

	m.list = list.New([]list.Item{}, ItemDelegate{likesMap: likesMap, cacheMap: cacheMap}, 512, 512)
	m.list.Styles.Title = style.TrackListTitleStyle
	m.list.KeyMap = list.KeyMap{
		CursorUp:   key.NewBinding(controls.CursorUp.Binding(), controls.CursorUp.Help("up")),
		CursorDown: key.NewBinding(controls.CursorDown.Binding(), controls.CursorDown.Help("down")),
		NextPage:   key.NewBinding(controls.TracksPrevPage.Binding(), controls.TracksPrevPage.Help("next page")),
		PrevPage:   key.NewBinding(controls.TracksNextPage.Binding(), controls.TracksNextPage.Help("prev page")),
	}
	m.list.Paginator.KeyMap.NextPage.SetEnabled(false)
	m.list.Paginator.KeyMap.PrevPage.SetEnabled(false)
	m.list.SetShowHelp(false)
	m.list.SetShowTitle(false)
	m.list.SetShowStatusBar(false)
	m.list.SetShowPagination(false)
	m.list.SetShowFilter(false)
	m.list.Styles.TitleBar = lipgloss.NewStyle()

	m.help.Ellipsis = "…"
	m.help.Styles.FullDesc = m.help.Styles.FullDesc.PaddingRight(1)

	return m
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) View() string {
	if m.Hidden {
		return ""
	}

	titleLen := lipgloss.Width(m.Title)
	if titleLen > m.width-8 {
		m.list.Title = lipgloss.NewStyle().MaxWidth(m.width-9).Render(m.Title) + "…"
	} else {
		m.list.Title = m.Title
	}

	track := m.list.SelectedItem()
	if track != nil {
		m.helpMap.Shafflable = m.Shufflable
		m.helpMap.HasArtist = false
		if track.(Item).Track != nil {
			artists := track.(Item).Track.Artists
			for i := range artists {
				if artists[i].Id > 0 {
					m.helpMap.HasArtist = true
					break
				}
			}
		}
	} else {
		m.helpMap.Shafflable = false
		m.helpMap.HasArtist = false
	}

	m.list.SetShowTitle(false)
	m.list.SetShowStatusBar(false)
	var header string
	if m.ArtistCardActive {
		header = m.renderArtistHeader(m.width)
	} else {
		header = m.renderCompactHeader(m.width)
	}
	headerH := lipgloss.Height(header)

	footer := ""
	footerH := 0
	if m.height >= 8 {
		footer = m.renderQueueFooter(m.width)
		footerH = 1
	}

	listH := m.height - headerH - footerH
	if listH < 2 {
		listH = 2
	}
	m.list.SetHeight(listH)
	m.list.SetWidth(m.width)
	listView := m.list.View()

	if footer != "" {
		// Pad listView if shorter than listH so footer sticks to bottom
		listLines := strings.Split(listView, "\n")
		for len(listLines) < listH {
			listLines = append(listLines, "")
		}
		if len(listLines) > listH {
			listLines = listLines[:listH]
		}
		return header + "\n" + strings.Join(listLines, "\n") + "\n" + footer
	}

	return header + "\n" + listView
}

func (m *Model) renderQueueFooter(width int) string {
	litems := m.list.Items()
	totalMs := 0
	for _, it := range litems {
		if ti, ok := it.(Item); ok && ti.Track != nil {
			totalMs += ti.Track.DurationMs
		}
	}
	mins := totalMs / 60000
	var info string
	if mins > 0 {
		info = fmt.Sprintf("  Queue: %d items · %d min", len(litems), mins)
	} else {
		info = fmt.Sprintf("  Queue: %d items", len(litems))
	}
	return style.TrackVersionStyle.MaxWidth(width).Render(info)
}

func (m *Model) renderCompactHeader(width int) string {
	showAlbum := width >= 82
	fixedW := 19
	if showAlbum {
		fixedW = 21
	}
	remWidth := width - fixedW
	if remWidth < 16 {
		remWidth = 16
	}

	var titleW, artistW, albumW int
	if showAlbum {
		titleW = remWidth * 44 / 100
		artistW = remWidth * 28 / 100
		albumW = remWidth - titleW - artistW
	} else {
		titleW = remWidth * 58 / 100
		artistW = remWidth - titleW
	}

	padCol := func(s string, w int) string {
		if w <= 0 {
			return ""
		}
		if lipgloss.Width(s) > w {
			return lipgloss.NewStyle().MaxWidth(w).Render(s)
		}
		return s + strings.Repeat(" ", w-lipgloss.Width(s))
	}

	var cols string
	if showAlbum {
		cols = padCol("TITLE", titleW) + "  " + padCol("ARTIST", artistW) + "  " + padCol("ALBUM", albumW)
	} else {
		cols = padCol("TITLE", titleW) + "  " + padCol("ARTIST", artistW)
	}

	hdr := "  #   " + cols + "  TIME   ★ "
	line := " " + strings.Repeat("─", maxInt(1, width-2)) + " "
	return lipgloss.NewStyle().MaxWidth(width).Foreground(style.InactiveTextColor).Bold(true).Render(hdr) +
		"\n" +
		lipgloss.NewStyle().MaxWidth(width).Foreground(style.BorderColor).Render(line)
}

func (m *Model) renderArtistHeader(width int) string {
	// Line 1: Artist name + genres + [A] Wave hint
	nameStr := style.AccentTextStyle.Bold(true).Render(m.ArtistName)
	genresStr := ""
	if m.ArtistGenres != "" {
		genresStr = style.TrackVersionStyle.Render("  ·  " + m.ArtistGenres)
	}
	waveHint := style.TrackVersionStyle.Render("[A] Wave")
	leftTop := "  " + nameStr + genresStr
	gap := width - lipgloss.Width(leftTop) - lipgloss.Width(waveHint) - 2
	var topLine string
	if gap > 1 {
		topLine = leftTop + strings.Repeat(" ", gap) + waveHint
	} else {
		topLine = lipgloss.NewStyle().MaxWidth(width).Render(leftTop)
	}

	// Line 2: Tabs
	tabLabels := []string{"[1] Popular", "[2] Albums", "[3] All tracks"}
	var renderedTabs []string
	for i, lbl := range tabLabels {
		if i == m.ArtistTab {
			renderedTabs = append(renderedTabs, style.AccentTextStyle.Bold(true).Underline(true).Render(lbl))
		} else {
			renderedTabs = append(renderedTabs, style.TrackVersionStyle.Render(lbl))
		}
	}
	tabsLine := "  " + strings.Join(renderedTabs, "   ")
	if m.ArtistTab == 1 && m.ArtistAlbumTitle != "" {
		tabsLine += style.TrackVersionStyle.Render("  ›  ") +
			style.TrackTitleStyle.Bold(true).Render(m.ArtistAlbumTitle) +
			style.TrackVersionStyle.Render("  ([Backspace] Back)")
	}
	tabsLine = lipgloss.NewStyle().MaxWidth(width).Render(tabsLine)

	// Line 3 & 4: Column headers (Albums list vs Tracks list)
	if m.ArtistTab == 1 && m.ArtistAlbumTitle == "" {
		remWidth := width - 16
		if remWidth < 16 {
			remWidth = 16
		}
		titleW := remWidth * 58 / 100
		artistW := remWidth - titleW
		padCol := func(s string, w int) string {
			if w <= 0 {
				return ""
			}
			if lipgloss.Width(s) > w {
				return lipgloss.NewStyle().MaxWidth(w).Render(s)
			}
			return s + strings.Repeat(" ", w-lipgloss.Width(s))
		}
		cols := padCol("ALBUM", titleW) + "  " + padCol("ARTIST", artistW)
		hdr := "  #   " + cols + "  YEAR "
		line := " " + strings.Repeat("─", maxInt(1, width-2)) + " "
		return topLine + "\n" + tabsLine + "\n" +
			lipgloss.NewStyle().MaxWidth(width).Foreground(style.InactiveTextColor).Bold(true).Render(hdr) +
			"\n" +
			lipgloss.NewStyle().MaxWidth(width).Foreground(style.BorderColor).Render(line)
	}

	return topLine + "\n" + tabsLine + "\n" + m.renderCompactHeader(width)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (m *Model) Update(message tea.Msg) (*Model, tea.Cmd) {
	var (
		cmd  tea.Cmd
		cmds []tea.Cmd
	)

	switch msg := message.(type) {
	case tea.KeyMsg:
		controls := config.Current.Controls
		keypress := msg.String()

		m.list, cmd = m.list.Update(msg)
		cmds = append(cmds, cmd)

		switch {
		case controls.ShowAllKeys.Contains(keypress):
			m.help.ShowAll = !m.help.ShowAll
		case controls.Apply.Contains(keypress):
			cmds = append(cmds, model.Cmd(PLAY))
		case controls.CursorUp.Contains(keypress):
			cmds = append(cmds, model.Cmd(CURSOR_UP))
		case controls.CursorDown.Contains(keypress):
			cmds = append(cmds, model.Cmd(CURSOR_DOWN))
		case controls.TracksNextPage.Contains(keypress):
			cmds = append(cmds, model.Cmd(PAGE_UP))
		case controls.TracksPrevPage.Contains(keypress):
			cmds = append(cmds, model.Cmd(PAGE_DOWN))
		case controls.TracksSearch.Contains(keypress):
			cmds = append(cmds, model.Cmd(SEARCH))
		case controls.TracksWave.Contains(keypress):
			cmds = append(cmds, model.Cmd(START_WAVE))
		case controls.TracksArtistWave.Contains(keypress):
			cmds = append(cmds, model.Cmd(START_ARTIST_WAVE))
		case controls.WaveSettings.Contains(keypress):
			cmds = append(cmds, model.Cmd(WAVE_SETTINGS))
		case controls.TracksShuffle.Contains(keypress):
			cmds = append(cmds, model.Cmd(SHUFFLE))
		case controls.TracksShare.Contains(keypress):
			cmds = append(cmds, model.Cmd(SHARE))
		case controls.TracksLike.Contains(keypress):
			cmds = append(cmds, model.Cmd(LIKE))
		case controls.TracksArtist.Contains(keypress):
			cmds = append(cmds, model.Cmd(SHOW_ARTIST))
		case controls.TracksAddToPlaylist.Contains(keypress):
			cmds = append(cmds, model.Cmd(ADD_TO_PLAYLIST))
		case controls.TracksRemoveFromPlaylist.Contains(keypress):
			cmds = append(cmds, model.Cmd(REMOVE_FROM_PLAYLIST))
		case controls.TracksBack.Contains(keypress):
			cmds = append(cmds, model.Cmd(BACK))
		case controls.TracksHide.Contains(keypress):
			m.Hidden = !m.Hidden
			cmds = append(cmds, model.Cmd(TOGGLE_VIEW))
		case m.ArtistCardActive && keypress == "1":
			cmds = append(cmds, model.Cmd(ARTIST_TAB_POPULAR))
		case m.ArtistCardActive && keypress == "2":
			cmds = append(cmds, model.Cmd(ARTIST_TAB_ALBUMS))
		case m.ArtistCardActive && keypress == "3":
			cmds = append(cmds, model.Cmd(ARTIST_TAB_ALL))
		case m.ArtistCardActive && keypress == "[":
			cmds = append(cmds, model.Cmd(ARTIST_TAB_PREV))
		case m.ArtistCardActive && keypress == "]":
			cmds = append(cmds, model.Cmd(ARTIST_TAB_NEXT))
		}
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) Items() []Item {
	litems := m.list.Items()
	items := make([]Item, len(litems))
	for i := range litems {
		items[i] = litems[i].(Item)
	}
	return items
}

func (m *Model) SetItems(items []Item) tea.Cmd {
	newItems := make([]list.Item, len(items))
	for i := 0; i < len(items); i++ {
		newItems[i] = items[i]
	}
	return m.list.SetItems(newItems)
}

func (m *Model) InsertItem(index int, item Item) tea.Cmd {
	if index < 0 {
		index = len(m.list.Items()) + 1
	}
	return m.list.InsertItem(index, item)
}

func (m *Model) RemoveItem(index int) {
	m.list.RemoveItem(index)
}

func (m *Model) RemoveItemAfter(index int) tea.Cmd {
	items := m.list.Items()[:index+1]
	return m.list.SetItems(items)
}

func (m *Model) SetItem(index int, item Item) tea.Cmd {
	return m.list.SetItem(index, item)
}

func (m *Model) SelectedItem() Item {
	return m.list.SelectedItem().(Item)
}

func (m *Model) Index() int {
	return m.list.Index()
}

func (m *Model) Select(index int) {
	m.list.Select(index)
}

func (m *Model) SetSize(w, h int) {
	m.width = w
	m.help.Width = m.width - 2
	m.list.SetWidth(m.width)
	m.SetHeight(h)
}

func (m *Model) SetWidth(w int) {
	m.width = w
	m.help.Width = m.width - 2
	m.list.SetWidth(m.width)
}

func (m *Model) Width() int {
	return m.width
}

func (m *Model) SetHeight(h int) {
	m.height = h
}

func (m *Model) Height() int {
	return m.height
}
