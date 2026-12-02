package style

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/dece2183/yamusic-tui/config"
)

var (
	VolumeIndicatorWidth    = 16
	VolumeIndicatorAutohide = 64
	SidePanelWidth          = 32
	SidePanelAutohide       = 64
	SearchModalWidth        = 56
)

var (
	AccentColor            lipgloss.Color
	ErrorColor             lipgloss.Color
	BorderColor            lipgloss.Color
	ActiveBorderColor      lipgloss.Color
	BackgroundColor        lipgloss.Color
	PlaylistSelectionColor lipgloss.Color
	ActiveTextColor        lipgloss.Color
	NormalTextColor        lipgloss.Color
	InactiveTextColor      lipgloss.Color
	TrackTitleTextColor    lipgloss.Color
	TrackVersionTextColor  lipgloss.Color
	TrackArtistTextColor   lipgloss.Color
	LyricsPreviosTextColor lipgloss.Color
	LyricsCurrentTextColor lipgloss.Color
	LyricsNextTextColor    lipgloss.Color
)

var (
	IconPlay       = "▶"
	IconStop       = "■"
	IconLiked      = "💛"
	IconNotLiked   = "🤍"
	IconCached     = "💿"
	IconDotLight   = "•"
	IconDotDark    = "•"
	IconVolumeOff  = "🔇"
	IconVolumeLow  = "🔈"
	IconVolumeMid  = "🔉"
	IconVolumeHigh = "🔊"
)

var (
	AccentTextStyle lipgloss.Style
	ErrorTextStyle  lipgloss.Style
)

var (
	DialogTitleStyle lipgloss.Style
	DialogBoxStyle   lipgloss.Style
	DialogHelpStyle  lipgloss.Style
)

var (
	ButtonStyle       lipgloss.Style
	ActiveButtonStyle lipgloss.Style
)

var (
	SideBoxStyle             lipgloss.Style
	SideBoxItemStyle         lipgloss.Style
	SideBoxSelItemStyle      lipgloss.Style
	SideBoxInactiveItemStyle lipgloss.Style
	SideBoxSubItemStyle      lipgloss.Style
	SideBoxSelSubItemStyle   lipgloss.Style
)

var (
	TrackBoxStyle      lipgloss.Style
	TrackTitleStyle    lipgloss.Style
	TrackVersionStyle  lipgloss.Style
	TrackArtistStyle   lipgloss.Style
	TrackProgressStyle lipgloss.Style
	TrackAddInfoStyle  lipgloss.Style
)

var (
	TrackListTitleStyle  lipgloss.Style
	TrackListStyle       lipgloss.Style
	TrackListActiveStyle lipgloss.Style
)

func Apply(style *config.Style) {
	VolumeIndicatorWidth = style.VolumeIndicatorWidth
	VolumeIndicatorAutohide = style.VolumeIndicatorAutohide
	SidePanelWidth = style.SidePanelWidth
	SidePanelAutohide = style.SidePanelAutohide
	SearchModalWidth = style.SearchModalWidth

	AccentColor = lipgloss.Color(style.Colors.Accent)
	ErrorColor = lipgloss.Color(style.Colors.Error)
	BorderColor = lipgloss.Color(style.Colors.Border)
	ActiveBorderColor = AccentColor
	BackgroundColor = lipgloss.Color(style.Colors.Background)
	PlaylistSelectionColor = lipgloss.Color(style.Colors.PlaylistSelection)
	ActiveTextColor = lipgloss.Color(style.Colors.ActiveText)
	NormalTextColor = lipgloss.Color(style.Colors.NormalText)
	InactiveTextColor = lipgloss.Color(style.Colors.InactiveText)
	TrackTitleTextColor = lipgloss.Color(style.Colors.TrackTitleText)
	TrackVersionTextColor = lipgloss.Color(style.Colors.TrackVersionText)
	TrackArtistTextColor = lipgloss.Color(style.Colors.TrackArtistText)
	LyricsPreviosTextColor = lipgloss.Color(style.Colors.LyricsPrevious)
	LyricsCurrentTextColor = lipgloss.Color(style.Colors.LyricsCurrent)
	LyricsNextTextColor = lipgloss.Color(style.Colors.LyricsNext)

	// Automatically override with live Omarchy theme if present
	applyOmarchyTheme()

	IconPlay = style.Icons.Play
	IconStop = style.Icons.Stop
	IconLiked = style.Icons.Liked
	IconNotLiked = style.Icons.NotLiked
	IconCached = style.Icons.Cached
	IconDotLight = lipgloss.NewStyle().Foreground(LyricsCurrentTextColor).Render(style.Icons.LyricsDot)
	IconDotDark = lipgloss.NewStyle().Foreground(LyricsPreviosTextColor).Render(style.Icons.LyricsDot)
	IconVolumeOff = style.Icons.VolumeOff
	IconVolumeLow = style.Icons.VolumeLow
	IconVolumeMid = style.Icons.VolumeMid
	IconVolumeHigh = style.Icons.VolumeHigh

	AccentTextStyle = lipgloss.NewStyle().Foreground(AccentColor)
	ErrorTextStyle = lipgloss.NewStyle().Foreground(ErrorColor)

	DialogTitleStyle = lipgloss.NewStyle().
		Foreground(AccentColor).
		MarginLeft(2).
		MarginBottom(1)
	DialogBoxStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(AccentColor).
		Padding(1, 2).
		BorderTop(true).
		BorderLeft(true).
		BorderRight(true).
		BorderBottom(true)
	DialogHelpStyle = lipgloss.NewStyle().
		PaddingLeft(2).
		PaddingTop(1)

	ButtonStyle = lipgloss.NewStyle().
		Foreground(NormalTextColor).
		Background(PlaylistSelectionColor).
		Padding(0, 2)
	ActiveButtonStyle = ButtonStyle.
		Foreground(BackgroundColor).
		Background(AccentColor).
		Bold(true)

	SideBoxStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(BorderColor).
		Padding(1, 0)
	SideBoxItemStyle = lipgloss.NewStyle().
		Foreground(NormalTextColor).
		PaddingLeft(2)
	SideBoxSelItemStyle = SideBoxItemStyle.
		Foreground(ActiveTextColor).
		Background(PlaylistSelectionColor).
		PaddingLeft(1).
		Border(lipgloss.InnerHalfBlockBorder()).
		BorderForeground(AccentColor).
		BorderTop(false).
		BorderLeft(true).
		BorderRight(false).
		BorderBottom(false)
	SideBoxInactiveItemStyle = SideBoxItemStyle.
		Foreground(InactiveTextColor).
		Padding(0, 0, 0, 2)
	SideBoxSubItemStyle = SideBoxItemStyle.
		Padding(0, 0, 0, 4)
	SideBoxSelSubItemStyle = SideBoxSelItemStyle.
		Padding(0, 0, 0, 3)

	TrackBoxStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(BorderColor).
		Padding(1, 2)
	TrackTitleStyle = lipgloss.NewStyle().
		Foreground(TrackTitleTextColor).
		Bold(true)
	TrackVersionStyle = lipgloss.NewStyle().
		Foreground(TrackVersionTextColor)
	TrackArtistStyle = lipgloss.NewStyle().
		Foreground(TrackArtistTextColor)
	TrackProgressStyle = lipgloss.NewStyle().
		PaddingLeft(2).
		PaddingBottom(1)
	TrackAddInfoStyle = lipgloss.NewStyle().
		Align(lipgloss.Right)

	TrackListTitleStyle = lipgloss.NewStyle().
		Foreground(NormalTextColor).
		Bold(true).
		UnsetBackground()
	TrackListStyle = lipgloss.NewStyle().
		Padding(0, 1)
	TrackListActiveStyle = lipgloss.NewStyle().
		Padding(0, 1).
		Background(PlaylistSelectionColor).
		Border(lipgloss.InnerHalfBlockBorder()).
		BorderForeground(AccentColor).
		BorderTop(false).
		BorderRight(false).
		BorderBottom(false).
		BorderLeft(true)
}

// SafeBox renders content inside a styled box ensuring outer dimensions exactly match targetWidth and targetHeight.
func SafeBox(st lipgloss.Style, targetWidth, targetHeight int, content string) string {
	w := targetWidth - st.GetHorizontalFrameSize()
	if w < 1 {
		w = 1
	}
	s := st.Width(w)
	if targetHeight > 0 {
		h := targetHeight - st.GetVerticalFrameSize()
		if h < 1 {
			h = 1
		}
		s = s.Height(h)
	}
	return s.Render(content)
}

// RenderTitledBox draws a rounded-border box (╭─ title ─── rightBadge ─╮) with exact outer width and height.
func RenderTitledBox(title, rightBadge string, width, height int, focused bool, content string) string {
	if width < 4 {
		width = 4
	}
	if height < 3 {
		height = 3
	}

	bColor := BorderColor
	tColor := TrackArtistTextColor
	if focused {
		bColor = ActiveBorderColor
		tColor = AccentColor
	}

	bSt := lipgloss.NewStyle().Foreground(bColor)
	tSt := lipgloss.NewStyle().Foreground(tColor).Bold(true)

	innerW := width - 2
	innerH := height - 2

	// Build top border: ╭─ title ────── rightBadge ─╮
	var topMiddle strings.Builder
	usedW := 0

	if title != "" {
		maxTitleW := innerW - 4
		if rightBadge != "" {
			maxTitleW -= lipgloss.Width(rightBadge) + 3
		}
		if maxTitleW < 4 {
			maxTitleW = 4
		}
		t := title
		if lipgloss.Width(t) > maxTitleW {
			t = lipgloss.NewStyle().MaxWidth(maxTitleW-2).Render(t) + ".."
		}
		topMiddle.WriteString(bSt.Render("─ "))
		topMiddle.WriteString(tSt.Render(t))
		topMiddle.WriteString(bSt.Render(" "))
		usedW += 3 + lipgloss.Width(t)
	}

	rightStr := ""
	rightW := 0
	if rightBadge != "" && innerW-usedW > lipgloss.Width(rightBadge)+3 {
		rightStr = bSt.Render(" ") + rightBadge + bSt.Render(" ─")
		rightW = lipgloss.Width(rightBadge) + 3
	}

	dashCount := innerW - usedW - rightW
	if dashCount < 0 {
		dashCount = 0
	}
	topLine := bSt.Render("╭") + topMiddle.String() + bSt.Render(strings.Repeat("─", dashCount)) + rightStr + bSt.Render("╮")

	// Build body lines
	rawLines := strings.Split(content, "\n")
	var outLines []string
	outLines = append(outLines, topLine)

	leftWall := bSt.Render("│")
	rightWall := bSt.Render("│")

	for i := 0; i < innerH; i++ {
		var line string
		if i < len(rawLines) {
			line = rawLines[i]
		}
		lw := lipgloss.Width(line)
		if lw > innerW {
			line = lipgloss.NewStyle().MaxWidth(innerW).Render(line)
			lw = lipgloss.Width(line)
		}
		if lw < innerW {
			line += strings.Repeat(" ", innerW-lw)
		}
		outLines = append(outLines, leftWall+line+rightWall)
	}

	botLine := bSt.Render("╰" + strings.Repeat("─", innerW) + "╯")
	outLines = append(outLines, botLine)

	return strings.Join(outLines, "\n")
}

// RenderThinProgress draws a sleek thin progress bar using ━, ╸, and ─.
func RenderThinProgress(width int, percent float64) string {
	if width < 3 {
		return ""
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 1 {
		percent = 1
	}

	filled := int(float64(width) * percent)
	if filled >= width {
		return lipgloss.NewStyle().Foreground(AccentColor).Render(strings.Repeat("━", width))
	}

	filledStr := ""
	if filled > 0 {
		filledStr = lipgloss.NewStyle().Foreground(AccentColor).Render(strings.Repeat("━", filled))
	}
	knob := lipgloss.NewStyle().Foreground(AccentColor).Render("╸")
	rem := width - filled - 1
	remStr := ""
	if rem > 0 {
		remStr = lipgloss.NewStyle().Foreground(BorderColor).Render(strings.Repeat("─", rem))
	}
	return filledStr + knob + remStr
}
