package tracklist

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/dece2183/yamusic-tui/ui/style"
)

type ItemDelegate struct {
	likesMap *map[string]bool
	cacheMap *map[string]bool
}

func (d ItemDelegate) Height() int {
	return 1
}

func (d ItemDelegate) Spacing() int {
	return 0
}

func (d ItemDelegate) Update(msg tea.Msg, m *list.Model) tea.Cmd {
	return nil
}

func (d ItemDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	item, ok := listItem.(Item)
	if !ok {
		return
	}

	// 1-line dense tabular format
	sep := style.TrackVersionStyle.Render("│")

	if item.Album != nil {
			prefix := "   "
			if item.IsPlaying {
				prefix = style.AccentTextStyle.Bold(true).Render(" > ")
			}
			colNum := " " + style.TrackVersionStyle.Render(fmt.Sprintf("%02d", index+1)) + " "
			meta := fmt.Sprintf("%d trk", item.Album.TrackCount)
			if item.Album.Year > 0 {
				meta = fmt.Sprintf("%d", item.Album.Year)
			}
			colMeta := " " + style.TrackVersionStyle.Render(fmt.Sprintf("%-5s", meta)) + " " + sep + "   "

			remWidth := m.Width() - 30
			if remWidth < 20 {
				remWidth = 20
			}
			titleW := remWidth * 55 / 100
			artistW := remWidth - titleW

			title := item.Album.Title
			if lipgloss.Width(title) > titleW-1 {
				title = lipgloss.NewStyle().MaxWidth(titleW-2).Render(title) + ".."
			}
			if titleW > lipgloss.Width(title) {
				title += strings.Repeat(" ", titleW-lipgloss.Width(title))
			}

			artist := item.Artists
			if lipgloss.Width(artist) > artistW-1 {
				artist = lipgloss.NewStyle().MaxWidth(artistW-2).Render(artist) + ".."
			}
			if artistW > lipgloss.Width(artist) {
				artist += strings.Repeat(" ", artistW-lipgloss.Width(artist))
			}

			line := prefix + sep + colNum + sep + " " + style.TrackTitleStyle.Render(title) + " " + sep + " " + style.TrackArtistStyle.Render(artist) + " " + sep + colMeta
			rowStyle := lipgloss.NewStyle().Width(m.Width()).MaxWidth(m.Width())
			if index == m.Index() {
				rowStyle = rowStyle.Background(style.PlaylistSelectionColor).Bold(true)
			}
			fmt.Fprint(w, rowStyle.Render(line))
			return
		}

		if item.Track == nil {
			return
		}

		var prefix string
		if item.IsPlaying {
			prefix = style.AccentTextStyle.Bold(true).Render(" > ")
		} else if index == m.Index() {
			prefix = style.AccentTextStyle.Bold(true).Render(" * ")
		} else {
			prefix = "   "
		}

		numStr := fmt.Sprintf("%02d", (index%99)+1)
		colNum := " " + style.TrackVersionStyle.Render(numStr) + " "

		durTotal := time.Millisecond * time.Duration(item.Track.DurationMs)
		durStr := fmt.Sprintf("%02d:%02d", int(durTotal.Minutes()), int(durTotal.Seconds())%60)
		var likeStr string
		if (*d.likesMap)[item.Track.Id] {
			likeStr = " " + style.AccentTextStyle.Bold(true).Render("*") + " "
		} else {
			likeStr = "   "
		}

		colMeta := " " + style.TrackVersionStyle.Render(durStr) + " " + sep + likeStr

		// Fixed columns total width:
		// prefix(3) + sep(1) + colNum(4) + sep(1) + " "(1) + " "(1) + sep(1) + " "(1) + " "(1) + sep(1) + " "(1) + " "(1) + sep(1) + colMeta(11) = 29
		// Use 30 to keep 1 char safety margin.
		remWidth := m.Width() - 30
		if remWidth < 20 {
			remWidth = 20
		}

		titleW := remWidth * 42 / 100
		artistW := remWidth * 28 / 100
		albumW := remWidth - titleW - artistW

		title := item.Track.Title
		if item.Track.Version != "" {
			title += " (" + item.Track.Version + ")"
		}
		if lipgloss.Width(title) > titleW-1 {
			title = lipgloss.NewStyle().MaxWidth(titleW-2).Render(title) + ".."
		}
		if titleW > lipgloss.Width(title) {
			title += strings.Repeat(" ", titleW-lipgloss.Width(title))
		}

		artist := item.Artists
		if lipgloss.Width(artist) > artistW-1 {
			artist = lipgloss.NewStyle().MaxWidth(artistW-2).Render(artist) + ".."
		}
		if artistW > lipgloss.Width(artist) {
			artist += strings.Repeat(" ", artistW-lipgloss.Width(artist))
		}

		var albumName string
		if len(item.Track.Albums) > 0 {
			albumName = item.Track.Albums[0].Title
		}
		if lipgloss.Width(albumName) > albumW-1 {
			albumName = lipgloss.NewStyle().MaxWidth(albumW-2).Render(albumName) + ".."
		}
		if albumW > lipgloss.Width(albumName) {
			albumName += strings.Repeat(" ", albumW-lipgloss.Width(albumName))
		}

		colTitle := style.TrackTitleStyle.Render(title)
		colArtist := style.TrackArtistStyle.Render(artist)
		colAlbum := style.TrackVersionStyle.Render(albumName)

		line := prefix + sep + colNum + sep + " " + colTitle + " " + sep + " " + colArtist + " " + sep + " " + colAlbum + " " + sep + colMeta
		rowStyle := lipgloss.NewStyle().Width(m.Width()).MaxWidth(m.Width())
		if index == m.Index() {
			rowStyle = rowStyle.Background(style.PlaylistSelectionColor).Bold(true)
		}
		fmt.Fprint(w, rowStyle.Render(line))
}
