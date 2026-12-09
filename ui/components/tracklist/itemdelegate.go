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

	isSelected := index == m.Index()
	leftMark := " "
	if isSelected {
		leftMark = style.AccentTextStyle.Render("▎")
	}

	var numCell string
	if item.IsPlaying {
		numCell = style.AccentTextStyle.Bold(true).Render("► ")
	} else {
		numCell = style.TrackVersionStyle.Render(fmt.Sprintf("%02d", (index%99)+1))
	}

	showAlbum := m.Width() >= 82

	if item.Album != nil {
		meta := fmt.Sprintf("%d trk", item.Album.TrackCount)
		if item.Album.Year > 0 {
			meta = fmt.Sprintf("%d", item.Album.Year)
		}
		colMeta := style.TrackVersionStyle.Render(fmt.Sprintf("%-5s", meta))

		// leftMark(1) + " "(1) + num(2) + "  "(2) + "  "(2) + meta(5) + "  "(2) = 15
		remWidth := m.Width() - 16
		if remWidth < 16 {
			remWidth = 16
		}
		titleW := remWidth * 58 / 100
		artistW := remWidth - titleW

		titleRaw := item.Album.Title
		switch item.Album.MetaType {
		case "single":
			titleRaw += " [single]"
		case "compilation":
			titleRaw += " [comp]"
		}
		title := truncatePad(titleRaw, titleW)
		artist := truncatePad(item.Artists, artistW)

		line := leftMark + " " + numCell + "  " + style.TrackTitleStyle.Render(title) + "  " + style.TrackArtistStyle.Render(artist) + "  " + colMeta
		rowStyle := lipgloss.NewStyle().Width(m.Width()).MaxWidth(m.Width())
		if isSelected {
			rowStyle = rowStyle.Background(style.PlaylistSelectionColor).Bold(true)
		}
		fmt.Fprint(w, rowStyle.Render(line))
		return
	}

	if item.Track == nil {
		return
	}

	durTotal := time.Millisecond * time.Duration(item.Track.DurationMs)
	durStr := fmt.Sprintf("%02d:%02d", int(durTotal.Minutes()), int(durTotal.Seconds())%60)

	var likeStr string
	if (*d.likesMap)[item.Track.Id] {
		likeStr = style.AccentTextStyle.Bold(true).Render("★")
	} else {
		likeStr = " "
	}

	// Fixed width:
	// leftMark(1) + " "(1) + num(2) + "  "(2) + ... + "  "(2) + dur(5) + "  "(2) + like(1) + " "(1) = 17
	// Plus 2 spaces per extra column gap.
	fixedW := 19
	if showAlbum {
		fixedW = 21
	}
	remWidth := m.Width() - fixedW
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

	titleRaw := item.Track.Title
	if item.Track.Version != "" {
		titleRaw += " (" + item.Track.Version + ")"
	}
	title := truncatePad(titleRaw, titleW)
	artist := truncatePad(item.Artists, artistW)

	titleSt := style.TrackTitleStyle
	if item.IsPlaying {
		titleSt = titleSt.Foreground(style.AccentColor).Bold(true)
	}

	var cols string
	if showAlbum {
		var albumRaw string
		if len(item.Track.Albums) > 0 {
			albumRaw = item.Track.Albums[0].Title
		}
		album := truncatePad(albumRaw, albumW)
		cols = titleSt.Render(title) + "  " + style.TrackArtistStyle.Render(artist) + "  " + style.TrackVersionStyle.Render(album)
	} else {
		cols = titleSt.Render(title) + "  " + style.TrackArtistStyle.Render(artist)
	}

	line := leftMark + " " + numCell + "  " + cols + "  " + style.TrackVersionStyle.Render(durStr) + "  " + likeStr + " "
	rowStyle := lipgloss.NewStyle().Width(m.Width()).MaxWidth(m.Width())
	if isSelected {
		rowStyle = rowStyle.Background(style.PlaylistSelectionColor).Bold(true)
	}
	fmt.Fprint(w, rowStyle.Render(line))
}

func truncatePad(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) > width {
		if width > 2 {
			s = lipgloss.NewStyle().MaxWidth(width-2).Render(s) + ".."
		} else {
			s = lipgloss.NewStyle().MaxWidth(width).Render(s)
		}
	}
	if pad := width - lipgloss.Width(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}
