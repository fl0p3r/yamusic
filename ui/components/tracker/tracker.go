package tracker

import (
	"fmt"
	"io"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/dece2183/yamusic-tui/api"
	"github.com/dece2183/yamusic-tui/config"
	"github.com/dece2183/yamusic-tui/log"
	"github.com/dece2183/yamusic-tui/stream"
	"github.com/dece2183/yamusic-tui/ui/helpers"
	"github.com/dece2183/yamusic-tui/ui/model"
	"github.com/dece2183/yamusic-tui/ui/style"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ebitengine/oto/v3"
)

type Control uint

const (
	PLAY Control = iota
	PAUSE
	STOP
	NEXT
	PREV
	LIKE
	DISLIKE
	REPEAT
	REPLAY
	TRACK_FINISHED
	REWIND
	VOLUME
	CACHE_TRACK
	BUFFERING_COMPLETE
	TOGGLE_LYRICS
	TOGGLE_VIEW
)

type ProgressControl float64

func (p ProgressControl) Value() float64 {
	return float64(p)
}

const (
	_VOLUME_FADE_STEPS     = 2
	_VOLUME_SNAP_THRESHOLD = 0.005 // snap to 0/1 when close enough
	_VOLUME_FADE_PERIOD    = 60 * time.Millisecond
)

type Model struct {
	width      int
	track      api.Track
	lyrics     []api.LyricPair
	progress   progress.Model
	volumeBar  progress.Model
	help       help.Model
	helpMap    *helpKeyMap
	Hidden     bool
	showLyrics bool
	showError  bool
	errorText  string

	paused         bool
	isUncensored   bool
	repeatMode     string
	playtime       time.Duration
	playStarted    time.Time
	volume         float64
	volumeIncremet float64
	lastVolumeKey  time.Time
	rewindAmount   time.Duration
	playerContext  *oto.Context
	player         *oto.Player
	trackWrapper   *readWrapper
	mu             sync.Mutex

	program  *tea.Program
	likesMap *map[string]bool
}

func New(p *tea.Program, likesMap *map[string]bool) *Model {
	m := &Model{
		program:    p,
		likesMap:   likesMap,
		progress:   progress.New(),
		volumeBar:  progress.New(),
		help:       help.New(),
		helpMap:    newHelpMap(),
		paused:     true,
		volume:     config.Current.Volume,
		showLyrics: config.Current.ShowLyrics,
		repeatMode: config.Current.Repeat,
	}
	if m.repeatMode == "" {
		m.repeatMode = "off"
	}

	m.volumeIncremet = m.volume / _VOLUME_FADE_STEPS
	m.rewindAmount = time.Duration(config.Current.RewindDuration) * time.Second

	m.progress.ShowPercentage = false
	m.progress.Empty = m.progress.Full
	m.progress.FullColor = string(style.AccentColor)
	m.progress.EmptyColor = string(style.PlaylistSelectionColor)
	m.progress.SetSpringOptions(60, 1)

	m.volumeBar.FullColor = string(style.AccentColor)
	m.volumeBar.EmptyColor = string(style.PlaylistSelectionColor)
	m.volumeBar.Width = style.VolumeIndicatorWidth

	m.help.Ellipsis = "…"
	m.trackWrapper = &readWrapper{program: m.program}

	op := &oto.NewContextOptions{
		SampleRate:   44100,
		ChannelCount: 2,
		BufferSize:   time.Millisecond * time.Duration(config.Current.BufferSize),
		Format:       oto.FormatSignedInt16LE,
	}

	var err error
	var readyChan chan struct{}
	m.playerContext, readyChan, err = oto.NewContext(op)
	if err != nil {
		log.Print(log.LVL_PANIC, "failed to create player context: %s", err)
		model.PrettyExit(err, 12)
	}
	<-readyChan

	go m.volumeFader()
	return m
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) View() string {
	if m.Hidden {
		return ""
	}
	return m.ViewBentoPlayer(m.width)
}

func (m *Model) ViewCompact() string {
	durTotal := time.Millisecond * time.Duration(m.track.DurationMs)
	durEllapsed := time.Millisecond * time.Duration(float64(m.track.DurationMs)*m.progress.Percent())
	timeStr := fmt.Sprintf("[%02d:%02d / %02d:%02d]",
		int(durEllapsed.Minutes()),
		int(durEllapsed.Seconds())%60,
		int(durTotal.Minutes()),
		int(durTotal.Seconds())%60,
	)

	var statusTag string
	if m.IsPlaying() {
		statusTag = style.AccentTextStyle.Bold(true).Render("> PLAY")
	} else {
		statusTag = style.TrackVersionStyle.Render("|| PAUSE")
	}

	var repeatStr string
	switch m.repeatMode {
	case "all":
		repeatStr = style.AccentTextStyle.Render("[RPT:ALL]")
	case "one":
		repeatStr = style.AccentTextStyle.Render("[RPT:1]")
	}

	volStr := fmt.Sprintf("[VOL: %d%%]", int(m.volume*100))

	titleArtist := m.track.Title + " - " + helpers.ArtistList(m.track.Artists)
	if m.track.Version != "" {
		titleArtist += " (" + m.track.Version + ")"
	}

	rightMeta := timeStr + "  " + volStr
	if repeatStr != "" {
		rightMeta = repeatStr + "  " + rightMeta
	}

	avail := m.width - lipgloss.Width(rightMeta) - lipgloss.Width(statusTag) - 6
	if avail > 10 && lipgloss.Width(titleArtist) > avail {
		titleArtist = lipgloss.NewStyle().MaxWidth(avail-1).Render(titleArtist) + ".."
	}

	line1 := " " + statusTag + "  " + style.TrackTitleStyle.Bold(true).Render(titleArtist)
	pad := m.width - lipgloss.Width(line1) - lipgloss.Width(rightMeta) - 2
	if pad > 0 {
		line1 += strings.Repeat(" ", pad) + rightMeta
	} else {
		line1 += "  " + rightMeta
	}

	m.progress.Width = m.width - 4
	progressLine := " " + style.TrackProgressStyle.Padding(0).Render(m.progress.View())

	content := lipgloss.JoinVertical(lipgloss.Left, line1, progressLine)
	return lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), true, false, false, false).
		BorderForeground(style.BorderColor).
		Width(m.width).
		MaxWidth(m.width).
		Render(content)
}

func (m *Model) ViewBentoPlayer(width int) string {
	innerW := width - 2
	if innerW < 20 {
		innerW = 20
	}

	var playIcon string
	if m.IsPlaying() {
		playIcon = style.AccentTextStyle.Bold(true).Render("►")
	} else {
		playIcon = style.TrackVersionStyle.Render("❚❚")
	}

	var trackDesc string
	if m.IsStoped() || m.track.Title == "" {
		trackDesc = style.TrackVersionStyle.Render("Nothing playing")
	} else {
		title := m.track.Title
		artist := helpers.ArtistList(m.track.Artists)
		album := ""
		if len(m.track.Albums) > 0 && m.track.Albums[0].Title != "" {
			album = " (" + m.track.Albums[0].Title + ")"
		}
		trackDesc = style.TrackTitleStyle.Bold(true).Render(title) +
			style.TrackArtistStyle.Render(" — "+artist) +
			style.TrackVersionStyle.Render(album)
	}

	var badges []string
	if m.isUncensored && !m.IsStoped() {
		badges = append(badges, style.AccentTextStyle.Bold(true).Render("[UNCENS]"))
	}
	if m.repeatMode == "all" {
		badges = append(badges, style.AccentTextStyle.Render("↻ ALL"))
	} else if m.repeatMode == "one" {
		badges = append(badges, style.AccentTextStyle.Render("↻ ONE"))
	}
	if config.Current.Crossfade {
		badges = append(badges, style.TrackVersionStyle.Render("⇄ FADE"))
	}
	volBar := style.RenderThinProgress(8, m.volume)
	volText := fmt.Sprintf("VOL %s %d%%", volBar, int(m.volume*100))
	badges = append(badges, style.TrackVersionStyle.Render(volText))
	rightMeta := strings.Join(badges, "   ")

	leftMax := innerW - lipgloss.Width(rightMeta) - 6
	if leftMax > 6 && lipgloss.Width(trackDesc) > leftMax {
		trackDesc = lipgloss.NewStyle().MaxWidth(leftMax-2).Render(trackDesc) + ".."
	}
	leftPart := "  " + playIcon + "  " + trackDesc
	pad1 := innerW - lipgloss.Width(leftPart) - lipgloss.Width(rightMeta) - 2
	if pad1 < 1 {
		pad1 = 1
	}
	line1 := leftPart + strings.Repeat(" ", pad1) + rightMeta

	durTotal := time.Millisecond * time.Duration(m.track.DurationMs)
	durEllapsed := time.Millisecond * time.Duration(float64(m.track.DurationMs)*m.progress.Percent())
	tLeft := style.TrackVersionStyle.Render(fmt.Sprintf("%02d:%02d", int(durEllapsed.Minutes()), int(durEllapsed.Seconds())%60))
	tRight := style.TrackVersionStyle.Render(fmt.Sprintf("%02d:%02d", int(durTotal.Minutes()), int(durTotal.Seconds())%60))

	barW := innerW - lipgloss.Width(tLeft) - lipgloss.Width(tRight) - 8
	if barW < 6 {
		barW = 6
	}
	progBar := style.RenderThinProgress(barW, m.progress.Percent())
	line2 := "  " + tLeft + "  " + progBar + "  " + tRight

	body := line1 + "\n" + line2
	return style.RenderTitledBox("", "", width, 4, false, body)
}

func (m *Model) ViewTriplePlayer(width int) string {
	innerW := width - 2
	if innerW < 20 {
		innerW = 20
	}

	var playIcon string
	if m.IsPlaying() {
		playIcon = style.AccentTextStyle.Bold(true).Render("►")
	} else {
		playIcon = style.TrackVersionStyle.Render("❚❚")
	}

	durTotal := time.Millisecond * time.Duration(m.track.DurationMs)
	durEllapsed := time.Millisecond * time.Duration(float64(m.track.DurationMs)*m.progress.Percent())
	tLeft := style.TrackVersionStyle.Render(fmt.Sprintf("%02d:%02d", int(durEllapsed.Minutes()), int(durEllapsed.Seconds())%60))
	tRight := style.TrackVersionStyle.Render(fmt.Sprintf("%02d:%02d", int(durTotal.Minutes()), int(durTotal.Seconds())%60))

	likeMark := " "
	if !m.IsStoped() && (*m.likesMap)[m.track.Id] {
		likeMark = style.AccentTextStyle.Bold(true).Render("★")
	}
	var rptMark string
	switch m.repeatMode {
	case "all":
		rptMark = style.AccentTextStyle.Render("↻") + " "
	case "one":
		rptMark = style.AccentTextStyle.Render("↻1") + " "
	}
	volStr := style.TrackVersionStyle.Render(fmt.Sprintf("VOL %d%%", int(m.volume*100)))

	uncensMark := ""
	if m.isUncensored && !m.IsStoped() {
		uncensMark = style.AccentTextStyle.Bold(true).Render("[U]") + " "
	}
	rightPart := uncensMark + likeMark + "  " + rptMark + volStr

	var titlePart string
	if m.IsStoped() || m.track.Title == "" {
		titlePart = style.TrackVersionStyle.Render("Nothing playing")
	} else {
		raw := m.track.Title + " — " + helpers.ArtistList(m.track.Artists)
		maxTitle := innerW / 3
		if maxTitle < 16 {
			maxTitle = 16
		}
		if lipgloss.Width(raw) > maxTitle {
			raw = lipgloss.NewStyle().MaxWidth(maxTitle-2).Render(raw) + ".."
		}
		titlePart = style.TrackTitleStyle.Bold(true).Render(raw)
	}

	leftPart := " " + playIcon + "  " + titlePart

	barW := innerW - lipgloss.Width(leftPart) - lipgloss.Width(tLeft) - lipgloss.Width(tRight) - lipgloss.Width(rightPart) - 9
	if barW < 6 {
		barW = 6
	}
	progBar := style.RenderThinProgress(barW, m.progress.Percent())

	line := leftPart + "   " + tLeft + " " + progBar + " " + tRight + "   " + rightPart
	return style.RenderTitledBox("", "", width, 3, false, line)
}

func (m *Model) ShowLyrics() bool {
	return m.showLyrics
}

func (m *Model) SetUncensored(v bool) {
	m.isUncensored = v
}

func (m *Model) IsUncensored() bool {
	return m.isUncensored
}

func wrapLyricsLine(s string, maxW int) []string {
	if maxW < 8 {
		maxW = 8
	}
	if lipgloss.Width(s) <= maxW {
		return []string{s}
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{""}
	}
	var res []string
	cur := words[0]
	for _, w := range words[1:] {
		if lipgloss.Width(cur+" "+w) <= maxW {
			cur += " " + w
		} else {
			res = append(res, cur)
			cur = w
		}
	}
	res = append(res, cur)
	return res
}

func (m *Model) RenderLyricsPanel(width, maxLines int) string {
	if maxLines < 3 {
		maxLines = 3
	}
	if m.IsStoped() || m.track.Id == "" {
		return style.TrackVersionStyle.Render("  No track playing")
	}
	if !m.track.LyricsInfo.HasAvailableSyncLyrics || len(m.lyrics) == 0 {
		return style.TrackVersionStyle.Render("  No synced lyrics available")
	}

	posMs := int(m.Position().Milliseconds())
	curIdx := 0
	for idx, line := range m.lyrics {
		if line.Timestamp > posMs-600 {
			if idx > 0 {
				curIdx = idx - 1
			}
			break
		}
		curIdx = idx
	}

	type vLine struct {
		text string
		isCur bool
	}
	wrapW := width - 4
	if wrapW < 10 {
		wrapW = 10
	}

	var all []vLine
	curVisualIdx := 0
	for i, l := range m.lyrics {
		txt := strings.TrimSpace(l.Line)
		if txt == "" {
			txt = "· · ·"
		}
		if i == curIdx {
			curVisualIdx = len(all)
		}
		for _, wl := range wrapLyricsLine(txt, wrapW) {
			all = append(all, vLine{text: wl, isCur: i == curIdx})
		}
	}

	half := maxLines / 2
	start := curVisualIdx - half
	if start < 0 {
		start = 0
	}
	end := start + maxLines
	if end > len(all) {
		end = len(all)
		start = end - maxLines
		if start < 0 {
			start = 0
		}
	}

	var out []string
	for i := start; i < end; i++ {
		if all[i].isCur {
			out = append(out, "  "+style.AccentTextStyle.Bold(true).Render(all[i].text))
		} else {
			out = append(out, "  "+style.TrackVersionStyle.Render(all[i].text))
		}
	}
	return strings.Join(out, "\n")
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

		switch {
		case controls.ShowAllKeys.Contains(keypress):
			m.help.ShowAll = !m.help.ShowAll

		case controls.PlayerPause.Contains(keypress):
			if m.player != nil && m.player.IsPlaying() {
				m.Pause()
				cmds = append(cmds, model.Cmd(PAUSE))
			} else {
				m.Play()
				cmds = append(cmds, model.Cmd(PLAY))
			}

		case controls.PlayerRewindForward.Contains(keypress):
			cmd = m.Rewind(m.rewindAmount)
			cmds = append(cmds, cmd, model.Cmd(REWIND))

		case controls.PlayerRewindBackward.Contains(keypress):
			cmd = m.Rewind(-m.rewindAmount)
			cmds = append(cmds, cmd, model.Cmd(REWIND))

		case controls.PlayerNext.Contains(keypress):
			cmds = append(cmds, model.Cmd(NEXT))

		case controls.PlayerPrevious.Contains(keypress):
			cmds = append(cmds, model.Cmd(PREV))

		case controls.PlayerLike.Contains(keypress):
			cmds = append(cmds, model.Cmd(LIKE))

		case controls.PlayerDislike.Contains(keypress):
			cmds = append(cmds, model.Cmd(DISLIKE))

		case controls.PlayerRepeat.Contains(keypress):
			m.ToggleRepeat()
			cmds = append(cmds, model.Cmd(REPEAT))

		case controls.PlayerCache.Contains(keypress):
			if !m.IsStoped() {
				cmds = append(cmds, model.Cmd(CACHE_TRACK))
			}

		case controls.PlayerVolUp.Contains(keypress):
			m.SetVolume(m.volume + m.dynamicVolumeStep())
			cmds = append(cmds, model.Cmd(VOLUME))

		case controls.PlayerVolDown.Contains(keypress):
			m.SetVolume(m.volume - m.dynamicVolumeStep())
			cmds = append(cmds, model.Cmd(VOLUME))

		case controls.PlayerToggleLyrics.Contains(keypress):
			m.SetLirycs(!m.showLyrics)
			cmds = append(cmds, model.Cmd(TOGGLE_LYRICS))
		case controls.PlayerHide.Contains(keypress):
			m.Hidden = !m.Hidden
			cmds = append(cmds, model.Cmd(TOGGLE_VIEW))
		}

	// player control update
	case Control:
		switch msg {
		case PLAY:
			m.Play()
		case PAUSE:
			m.Pause()
		case STOP:
			m.Stop()
		case TRACK_FINISHED:
			if m.repeatMode == "one" {
				cmds = append(cmds, model.Cmd(REPLAY))
			} else {
				cmds = append(cmds, model.Cmd(NEXT))
			}
		}

	// track progress update
	case ProgressControl:
		cmd = m.progress.SetPercent(msg.Value())
		cmds = append(cmds, cmd)

	case progress.FrameMsg:
		var progressModel tea.Model
		progressModel, cmd = m.progress.Update(msg)
		m.progress = progressModel.(progress.Model)
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) SetWidth(width int) {
	m.width = width
	m.help.Width = width - 4
}

func (m *Model) Width() int {
	return m.width
}

func (m *Model) Height() int {
	baseHeight := 4
	if m.showLyrics {
		baseHeight += 4
	}
	if m.showError && !config.Current.SuppressErrors {
		baseHeight += 2
	}
	return baseHeight
}

func (m *Model) Progress() float64 {
	return m.progress.Percent()
}

func (m *Model) Position() time.Duration {
	return time.Duration(float64(m.track.DurationMs)*m.trackWrapper.Progress()) * time.Millisecond
}

func toAudioGain(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	if config.Current.VolumeLogarithmic {
		return v * v
	}
	return v
}

func (m *Model) SetVolume(v float64) {
	if v < _VOLUME_SNAP_THRESHOLD {
		v = 0
	} else if v > 1-_VOLUME_SNAP_THRESHOLD {
		v = 1
	}
	m.mu.Lock()
	m.volume = v
	gain := toAudioGain(m.volume)
	m.volumeIncremet = gain / _VOLUME_FADE_STEPS
	if m.player != nil && !m.paused {
		m.player.SetVolume(gain)
	}
	m.mu.Unlock()
	config.Current.Volume = m.volume
	config.Save()
}

func (m *Model) SetLirycs(show bool) {
	m.showLyrics = show
	config.Current.ShowLyrics = m.showLyrics
	config.Save()
}

func (m *Model) Volume() float64 {
	return m.volume
}

func (m *Model) StartTrack(track *api.Track, reader *stream.BufferedStream, lyrics []api.LyricPair) {
	m.showError = false

	if m.player != nil {
		m.Stop()
	}

	if err := m.trackWrapper.NewReader(reader); err != nil {
		m.ShowError("track decode")
		if reader != nil {
			_ = reader.Close()
		}
		return
	}

	m.mu.Lock()
	m.volume = config.Current.Volume
	m.volumeIncremet = toAudioGain(m.volume) / _VOLUME_FADE_STEPS
	m.track = *track
	m.player = m.playerContext.NewPlayer(m.trackWrapper)
	m.player.SetVolume(0)
	m.player.Play()
	m.lyrics = lyrics
	m.paused = false
	m.playtime = 0
	m.playStarted = time.Now()
	m.mu.Unlock()
}

func (m *Model) Stop() {
	m.mu.Lock()
	player := m.player
	if player == nil {
		m.mu.Unlock()
		return
	}

	if player.IsPlaying() {
		player.SetVolume(0)
		player.Pause()
	}

	if m.trackWrapper != nil && m.trackWrapper.trackBuffer != nil && m.trackWrapper.trackBuffer.Error() != nil {
		m.ShowError("track buffering")
	}

	m.player = nil
	m.playtime += time.Since(m.playStarted)
	m.paused = true
	m.mu.Unlock()

	if m.trackWrapper != nil {
		m.trackWrapper.Close()
	}
	player.Close()
}

func (m *Model) IsPlaying() bool {
	return m.player != nil && m.trackWrapper.trackBuffer != nil && m.player.IsPlaying() && !m.paused
}

func (m *Model) IsStoped() bool {
	return m.player == nil || m.trackWrapper.trackBuffer == nil
}

func (m *Model) CurrentTrack() *api.Track {
	return &m.track
}

func (m *Model) Play() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.player == nil || m.trackWrapper.trackBuffer == nil {
		return
	}
	if m.player.IsPlaying() {
		return
	}
	m.volume = config.Current.Volume
	m.volumeIncremet = toAudioGain(m.volume) / _VOLUME_FADE_STEPS
	m.player.SetVolume(0)
	m.player.Play()
	m.paused = false
	m.playStarted = time.Now()
}

func (m *Model) Pause() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.player == nil || m.trackWrapper.trackBuffer == nil {
		return
	}
	if !m.player.IsPlaying() {
		return
	}
	m.playtime += time.Since(m.playStarted)
	m.paused = true
}

func (m *Model) Rewind(amount time.Duration) tea.Cmd {
	if m.player == nil || m.trackWrapper == nil {
		go m.program.Send(STOP)
		return nil
	}

	m.player.SetVolume(0)

	amountMs := float64(amount.Milliseconds())
	currentPos := int64(float64(m.trackWrapper.Length()) * m.trackWrapper.Progress())
	byteOffset := int64(math.Round((float64(m.trackWrapper.Length()) / float64(m.track.DurationMs)) * amountMs))

	// align position by 4 bytes
	currentPos += byteOffset
	currentPos += currentPos % 4

	if currentPos <= 0 {
		m.player.Seek(0, io.SeekStart)
	} else if currentPos >= m.trackWrapper.Length() {
		m.player.Seek(0, io.SeekEnd)
	} else {
		m.player.Seek(currentPos, io.SeekStart)
	}

	return m.progress.SetPercent(m.trackWrapper.Progress())
}

func (m *Model) SetPos(pos time.Duration) {
	if m.player == nil || m.trackWrapper == nil {
		go m.program.Send(STOP)
		return
	}

	posMs := pos.Milliseconds()
	byteOffset := int64(math.Round((float64(m.trackWrapper.Length()) / float64(m.track.DurationMs)) * float64(posMs)))

	// align position by 4 bytes
	byteOffset += byteOffset % 4
	m.player.Seek(byteOffset, io.SeekStart)
}

func (m *Model) TrackBuffer() *stream.BufferedStream {
	return m.trackWrapper.trackBuffer
}

func (m *Model) Playtime() time.Duration {
	if m.paused {
		return m.playtime
	}
	return m.playtime + time.Since(m.playStarted)
}

func (m *Model) ShowError(text string) {
	m.showError = true
	m.errorText = text
}

func (m *Model) HideError() {
	m.showError = false
}

func (m *Model) dynamicVolumeStep() float64 {
	now := time.Now()
	delta := now.Sub(m.lastVolumeKey)
	m.lastVolumeKey = now

	if m.volume < 0.15 {
		return 0.005
	}

	step := config.Current.VolumeStep
	switch {
	case delta < 80*time.Millisecond:
		return step
	case delta < 200*time.Millisecond:
		return step * 0.4
	default:
		return step * 0.2
	}
}

func (m *Model) RepeatMode() string {
	if m.repeatMode == "" {
		return "off"
	}
	return m.repeatMode
}

func (m *Model) ToggleRepeat() string {
	switch m.repeatMode {
	case "off":
		m.repeatMode = "all"
	case "all":
		m.repeatMode = "one"
	case "one":
		m.repeatMode = "off"
	default:
		m.repeatMode = "off"
	}
	config.Current.Repeat = m.repeatMode
	config.Save()
	return m.repeatMode
}

func (m *Model) volumeFadeTick() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.player == nil || !m.player.IsPlaying() {
		return
	}

	if m.volumeIncremet == 0 {
		m.player.SetVolume(0)
		return
	}

	var targetVolume float64
	if m.paused {
		targetVolume = 0
	} else {
		targetVolume = toAudioGain(m.volume)
		if config.Current.Crossfade && m.track.DurationMs > 5000 {
			posMs := m.Position().Milliseconds()
			totalMs := int64(m.track.DurationMs)
			fadeMs := int64(2000)

			if posMs < fadeMs {
				factor := float64(posMs) / float64(fadeMs)
				if factor < 0.05 {
					factor = 0.05
				}
				targetVolume *= factor
			} else if totalMs-posMs < fadeMs {
				factor := float64(totalMs-posMs) / float64(fadeMs)
				if factor < 0.05 {
					factor = 0.05
				}
				targetVolume *= factor
			}
		}
	}

	currVol := m.player.Volume()
	step := m.volumeIncremet
	if step < 0.02 {
		step = 0.02
	}
	if currVol >= targetVolume+step {
		m.player.SetVolume(currVol - step/2)
	} else if currVol <= targetVolume-step {
		m.player.SetVolume(currVol + step/2)
	} else if currVol != targetVolume {
		m.player.SetVolume(targetVolume)
		if m.paused {
			m.player.Pause()
		}
	}
}

func (m *Model) volumeFader() {
	t := time.NewTicker(_VOLUME_FADE_PERIOD)
	for range t.C {
		m.volumeFadeTick()
	}
}

func (m *Model) renderLyrics() string {
	currentLine := " "
	nextLine := " "
	previousLine := " "

	if m.player != nil && m.showLyrics {
		switch m.track.LyricsInfo.HasAvailableSyncLyrics {
		case true:
			for idx, line := range m.lyrics {
				if line.Timestamp > int(m.Position().Milliseconds()-1000) {
					previousLine = m.tryGetLyricsLine(idx - 2)
					currentLine = m.lyricsBreak(m.tryGetLyricsLine(idx - 1))
					nextLine = m.tryGetLyricsLine(idx)
					break
				}
			}
		case false:
			currentLine = "This song doesn't have synced lyrics!"
		}
	}

	previousLine = lipgloss.NewStyle().Foreground(style.LyricsPreviosTextColor).Render(previousLine)
	nextLine = lipgloss.NewStyle().Foreground(style.LyricsNextTextColor).Render(nextLine)
	currentLine = lipgloss.NewStyle().Foreground(style.LyricsCurrentTextColor).Render(currentLine)

	lyrics := lipgloss.JoinVertical(lipgloss.Center, previousLine, currentLine, nextLine)
	lyrics = lipgloss.NewStyle().Width(m.width - 4).AlignHorizontal(lipgloss.Center).Render(lyrics)

	return lyrics
}

func (m *Model) tryGetLyricsLine(idx int) (line string) {
	if idx < 0 || idx >= len(m.lyrics) {
		return
	}
	return m.lyrics[idx].Line
}

func (m *Model) lyricsBreak(line string) (newLine string) {
	if strings.TrimSpace(strings.TrimSpace(line)) != "" {
		return line
	}

	switch m.Position().Milliseconds() % 900 / 300 {
	default:
		newLine = style.IconDotLight + style.IconDotDark + style.IconDotDark
	case 1:
		newLine = style.IconDotDark + style.IconDotLight + style.IconDotDark
	case 2:
		newLine = style.IconDotDark + style.IconDotDark + style.IconDotLight
	}

	return
}
