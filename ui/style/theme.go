package style

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type OmarchyTheme struct {
	Mode               string
	Accent             string
	Selection          string
	Muted              string
	Background         string
	LighterBackground  string
	Foreground         string
	DarkForeground     string
	LightForeground    string
	BrightForeground   string
	ActiveBorderColor  string
	HyprActiveBorder   string
	HyprInactiveBorder string
	Red                string
	BrightRed          string
	Green              string
	Yellow             string
	Blue               string
}

func loadOmarchyTheme() (*OmarchyTheme, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	themePath := filepath.Join(home, ".local", "state", "omarchy", "current", "theme", "colors.toml")
	f, err := os.Open(themePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	t := &OmarchyTheme{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.Trim(strings.TrimSpace(parts[1]), "\"")

		switch key {
		case "mode":
			t.Mode = val
		case "accent":
			t.Accent = val
		case "selection":
			t.Selection = val
		case "muted":
			t.Muted = val
		case "background":
			t.Background = val
		case "lighter_background":
			t.LighterBackground = val
		case "foreground":
			t.Foreground = val
		case "dark_foreground":
			t.DarkForeground = val
		case "light_foreground":
			t.LightForeground = val
		case "bright_foreground":
			t.BrightForeground = val
		case "active_border_color":
			t.ActiveBorderColor = val
		case "red":
			t.Red = val
		case "bright_red":
			t.BrightRed = val
		case "green":
			t.Green = val
		case "yellow":
			t.Yellow = val
		case "blue":
			t.Blue = val
		}
	}
	return t, nil
}

func applyOmarchyTheme() bool {
	theme, err := loadOmarchyTheme()
	if err != nil || theme.Accent == "" {
		return false
	}

	if theme.Accent != "" {
		AccentColor = lipgloss.Color(theme.Accent)
	}
	if theme.BrightRed != "" {
		ErrorColor = lipgloss.Color(theme.BrightRed)
	} else if theme.Red != "" {
		ErrorColor = lipgloss.Color(theme.Red)
	}
	if theme.ActiveBorderColor != "" {
		ActiveBorderColor = lipgloss.Color(theme.ActiveBorderColor)
	} else if theme.Accent != "" {
		ActiveBorderColor = lipgloss.Color(theme.Accent)
	}

	// Non-active borders should stay muted to avoid visual clutter
	if theme.Muted != "" {
		BorderColor = lipgloss.Color(theme.Muted)
	} else if theme.DarkForeground != "" {
		BorderColor = lipgloss.Color(theme.DarkForeground)
	}

	if theme.Background != "" {
		BackgroundColor = lipgloss.Color(theme.Background)
	}
	if theme.LighterBackground != "" {
		PlaylistSelectionColor = lipgloss.Color(theme.LighterBackground)
	} else if theme.Selection != "" {
		PlaylistSelectionColor = lipgloss.Color(theme.Selection)
	}
	if theme.BrightForeground != "" {
		ActiveTextColor = lipgloss.Color(theme.BrightForeground)
	} else if theme.Foreground != "" {
		ActiveTextColor = lipgloss.Color(theme.Foreground)
	}
	if theme.Foreground != "" {
		NormalTextColor = lipgloss.Color(theme.Foreground)
		TrackTitleTextColor = lipgloss.Color(theme.Foreground)
	}
	if theme.Muted != "" {
		InactiveTextColor = lipgloss.Color(theme.Muted)
		LyricsPreviosTextColor = lipgloss.Color(theme.Muted)
		LyricsNextTextColor = lipgloss.Color(theme.Muted)
	}
	if theme.DarkForeground != "" {
		TrackVersionTextColor = lipgloss.Color(theme.DarkForeground)
	} else if theme.Muted != "" {
		TrackVersionTextColor = lipgloss.Color(theme.Muted)
	}
	if theme.LightForeground != "" {
		TrackArtistTextColor = lipgloss.Color(theme.LightForeground)
	} else if theme.Muted != "" {
		TrackArtistTextColor = lipgloss.Color(theme.Muted)
	}
	if theme.Foreground != "" {
		LyricsCurrentTextColor = lipgloss.Color(theme.Foreground)
	}
	return true
}
