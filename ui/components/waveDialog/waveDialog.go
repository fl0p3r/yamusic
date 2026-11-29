package waveDialog

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/dece2183/yamusic-tui/config"
	"github.com/dece2183/yamusic-tui/ui/model"
	"github.com/dece2183/yamusic-tui/ui/style"
)

type Control uint

const (
	APPLY Control = iota
	CANCEL
)

type optionGroup struct {
	label  string
	keys   []string
	labels []string
	index  int
}

type helpKeyMap struct {
	Up     key.Binding
	Down   key.Binding
	Left   key.Binding
	Right  key.Binding
	Apply  key.Binding
	Cancel key.Binding
}

func (k helpKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Up, k.Down, k.Left, k.Right, k.Apply, k.Cancel}
}

func (k helpKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{k.ShortHelp()}
}

type Model struct {
	width  int
	height int
	row    int
	groups []optionGroup
	help   help.Model
	keys   helpKeyMap
}

func New() *Model {
	controls := config.Current.Controls
	m := &Model{
		help: help.New(),
		keys: helpKeyMap{
			Up:     key.NewBinding(controls.CursorUp.Binding(), controls.CursorUp.Help("row")),
			Down:   key.NewBinding(controls.CursorDown.Binding(), controls.CursorDown.Help("row")),
			Left:   key.NewBinding(controls.PlayerPrevious.Binding(), controls.PlayerPrevious.Help("prev")),
			Right:  key.NewBinding(controls.PlayerNext.Binding(), controls.PlayerNext.Help("next")),
			Apply:  key.NewBinding(controls.Apply.Binding(), controls.Apply.Help("apply")),
			Cancel: key.NewBinding(controls.Cancel.Binding(), controls.Cancel.Help("cancel")),
		},
		groups: []optionGroup{
			{
				label:  "Mood",
				keys:   []string{"all", "active", "fun", "calm", "sad"},
				labels: []string{"All", "Energetic", "Happy", "Calm", "Sad"},
			},
			{
				label:  "Diversity",
				keys:   []string{"default", "favorite", "discover", "popular"},
				labels: []string{"Default", "Favorite", "Discover", "Popular"},
			},
			{
				label:  "Language",
				keys:   []string{"any", "russian", "not-russian", "without-words"},
				labels: []string{"Any", "Russian", "Foreign", "No words"},
			},
		},
	}
	m.SyncFromConfig()
	return m
}

func (m *Model) SyncFromConfig() {
	if config.Current.Wave == nil {
		return
	}
	mood := config.Current.Wave.Mood
	if mood == "energetic" {
		mood = "active"
	} else if mood == "happy" {
		mood = "fun"
	}
	vals := []string{
		mood,
		config.Current.Wave.Diversity,
		config.Current.Wave.Language,
	}
	for i, val := range vals {
		m.groups[i].index = 0
		for j, k := range m.groups[i].keys {
			if k == val {
				m.groups[i].index = j
				break
			}
		}
	}
}

func (m *Model) SaveToConfig() {
	if config.Current.Wave == nil {
		config.Current.Wave = &config.WaveConfig{}
	}
	config.Current.Wave.Mood = m.groups[0].keys[m.groups[0].index]
	config.Current.Wave.Diversity = m.groups[1].keys[m.groups[1].index]
	config.Current.Wave.Language = m.groups[2].keys[m.groups[2].index]
	config.Save()
}

func (m *Model) SetSize(w, h int) {
	m.width = w
	m.height = h
	m.help.Width = w - 6
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(message tea.Msg) (*Model, tea.Cmd) {
	switch msg := message.(type) {
	case tea.KeyMsg:
		controls := config.Current.Controls
		keypress := msg.String()

		switch {
		case controls.Cancel.Contains(keypress):
			return m, model.Cmd(CANCEL)
		case controls.Apply.Contains(keypress):
			m.SaveToConfig()
			return m, model.Cmd(APPLY)
		case controls.CursorUp.Contains(keypress) || keypress == "k":
			if m.row > 0 {
				m.row--
			} else {
				m.row = len(m.groups) - 1
			}
		case controls.CursorDown.Contains(keypress) || keypress == "j":
			m.row = (m.row + 1) % len(m.groups)
		case controls.PlayerPrevious.Contains(keypress) || keypress == "h":
			g := &m.groups[m.row]
			if g.index > 0 {
				g.index--
			} else {
				g.index = len(g.keys) - 1
			}
		case controls.PlayerNext.Contains(keypress) || keypress == "l":
			g := &m.groups[m.row]
			g.index = (g.index + 1) % len(g.keys)
		}
	}
	return m, nil
}

func (m *Model) View() string {
	title := style.DialogTitleStyle.Render("My Wave Settings")
	var rows []string

	for i, g := range m.groups {
		var opts []string
		for j, lbl := range g.labels {
			if j == g.index {
				if i == m.row {
					opts = append(opts, lipgloss.NewStyle().Foreground(style.AccentColor).Bold(true).Render("["+lbl+"]"))
				} else {
					opts = append(opts, lipgloss.NewStyle().Foreground(style.ActiveTextColor).Bold(true).Render("["+lbl+"]"))
				}
			} else {
				opts = append(opts, lipgloss.NewStyle().Foreground(style.InactiveTextColor).Render(" "+lbl+" "))
			}
		}

		labelStyle := lipgloss.NewStyle().Width(12).Foreground(style.NormalTextColor)
		prefix := "  "
		if i == m.row {
			prefix = lipgloss.NewStyle().Foreground(style.AccentColor).Render("▶ ")
			labelStyle = labelStyle.Foreground(style.AccentColor).Bold(true)
		}

		rows = append(rows, fmt.Sprintf("%s%s %s", prefix, labelStyle.Render(g.label+":"), strings.Join(opts, " ")))
	}

	body := strings.Join(rows, "\n\n")
	helpView := style.DialogHelpStyle.Render(m.help.View(m.keys))
	content := lipgloss.JoinVertical(lipgloss.Left, title, body, helpView)

	boxWidth := m.width
	if boxWidth < 56 {
		boxWidth = 56
	}
	return style.DialogBoxStyle.Width(boxWidth).Render(content)
}
