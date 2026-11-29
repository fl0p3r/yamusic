package style

import (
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
