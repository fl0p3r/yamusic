# yamusic

A modern, fast, and feature-rich Yandex Music TUI player tailored for Linux and the Omarchy desktop environment.

> **Note**: This project is a modern fork of [dece2183/yamusic-tui](https://github.com/DECE2183/yamusic-tui), enhanced with dynamic Omarchy theming, high-resolution Sixel album art, full Rotor v2 My Wave settings, crossfade, dislike/skip support, and repeat modes.

![yamusic preview](assets/preview.jpg)

---

## ✨ Features

- 🎨 **Dynamic Omarchy Theme Sync**: Automatically synchronizes UI colors with your active Omarchy theme (`~/.local/state/omarchy/current/theme/colors.toml`), highlighting only active panels, tracks, and progress bars.
- 🖥️ **2 Modern UI Layouts** (Switch on the fly with <kbd>F2</kbd> / <kbd>Ctrl</kbd>+<kbd>L</kbd>):
  - **Modern Bento (`bento`)**: Rounded panels with embedded titles, vertical library sidebar, left-aligned Now Playing card with HD Sixel cover, clean borderless-column tracklist, and sleek thin progress bar.
  - **Triple Column (`triple`)**: 3-pane layout (`Library` | `Tracks` | `[Wave] / [Lyrics]`) with <kbd>Tab</kbd> switching between Wave Tuning + cover and full-height word-wrapped synced lyrics.
- 🖼️ **Flicker-Free HD Sixel Album Cover Art**: Dynamic per-monitor cell-bounded Sixel overlay (`TIOCGWINSZ`) with automatic 24-bit TrueColor ANSI fallback.
- 🔍 **Search Mood Waves**: Search results automatically include matching My Wave stations by mood/query (via `/search/instant/mixed`).
- 🔓 **Uncensored Mode (<kbd>u</kbd>)**: Optional playback substitution for censored tracks using open community catalogs (`FckCensorData` / `FkCensorData`) with instant fallback to official streams.
- 🌊 **Моя Волна (My Wave) & Rotor v2**:
  - Filter radio stream by **Mood** (*Calm*, *Energetic*, *Happy*, *Sad*).
  - Filter by **Diversity** (*Favorite*, *Discover*, *Popular*, *Default*).
  - Filter by **Language** (*Russian*, *Foreign*, *Any*).
  - **Wave on Track** (<kbd>w</kbd>): launch a radio wave seeded by any track.
  - **Wave on Artist** (<kbd>A</kbd>): launch an infinite radio wave seeded by the artist.
  - Wave Settings dialog (<kbd>W</kbd> or <kbd>Ctrl</kbd>+<kbd>W</kbd>).
- 🔁 **Repeat Modes**: Cycle between `Off` ➔ `Repeat All` (🔁) ➔ `Repeat One` (🔂) with <kbd>r</kbd>.
- 👎 **Track Dislike & Skip**: Dislike a track and instantly skip to the next in radio mode with <kbd>d</kbd> or <kbd>x</kbd>.
- 🎚️ **Crossfade Audio Transitions**: Smooth volume fade-out and fade-in between tracks without pops or sudden cuts.
- 🎤 **Synchronized Lyrics**: Real-time synchronized lyrics display (<kbd>t</kbd>).
- ❤️ **Likes & Playlist Management**: Like/unlike tracks (<kbd>l</kbd>, <kbd>L</kbd>), view user playlists, add/remove tracks, search across Yandex Music catalog.
- ⚡ **Omarchy Scratchpad Ready**: Pre-configured to run as a toggleable drop-down scratchpad in Omarchy Hyprland (`$mainMod, S`).

---

## ⌨️ Keybindings

### Global & Player Controls
| Key | Action |
| --- | --- |
| <kbd>F2</kbd> / <kbd>Ctrl</kbd> + <kbd>L</kbd> | Switch UI layout (`bento` ⇄ `triple`) |
| <kbd>Tab</kbd> | Switch right panel (`Wave` ⇄ `Lyrics` in `triple`) |
| <kbd>Space</kbd> | Play / Pause |
| <kbd>→</kbd> | Next track |
| <kbd>←</kbd> | Previous track |
| <kbd>Ctrl</kbd> + <kbd>→</kbd> | Seek forward (+5s) |
| <kbd>Ctrl</kbd> + <kbd>←</kbd> | Seek backward (-5s) |
| <kbd>+</kbd> / <kbd>=</kbd> | Volume up |
| <kbd>-</kbd> | Volume down |
| <kbd>L</kbd> | Like / Unlike currently playing track |
| <kbd>d</kbd> / <kbd>x</kbd> | Dislike track & skip (in wave) |
| <kbd>r</kbd> | Toggle repeat mode (`off` ➔ `all` ➔ `one`) |
| <kbd>t</kbd> | Toggle synchronized lyrics |
| <kbd>S</kbd> | Cache current track locally |
| <kbd>?</kbd> | Toggle all keyboard shortcuts |
| <kbd>Ctrl</kbd> + <kbd>Q</kbd> / <kbd>Ctrl</kbd> + <kbd>C</kbd> | Quit |

### Playlist & Tracklist
| Key | Action |
| --- | --- |
| <kbd>w</kbd> | Start wave seeded from selected track |
| <kbd>A</kbd> | Start wave seeded from artist of selected track |
| <kbd>W</kbd> / <kbd>Ctrl</kbd> + <kbd>W</kbd> | Open My Wave settings dialog |
| <kbd>Enter</kbd> | Play selected track |
| <kbd>l</kbd> | Like / Unlike selected track |
| <kbd>Ctrl</kbd> + <kbd>j</kbd> | Jump to artist page |
| <kbd>a</kbd> | Add selected track to playlist |
| <kbd>Ctrl</kbd> + <kbd>a</kbd> | Remove track from playlist |
| <kbd>Ctrl</kbd> + <kbd>f</kbd> | Search tracks, artists, albums |
| <kbd>Ctrl</kbd> + <kbd>x</kbd> | Shuffle current playlist |
| <kbd>Ctrl</kbd> + <kbd>s</kbd> | Copy track share link to clipboard |
| <kbd>Ctrl</kbd> + <kbd>↑</kbd> / <kbd>Ctrl</kbd> + <kbd>↓</kbd> | Navigate sidebar playlists |

---

## 📦 Installation & Build

### Prerequisites
- Go 1.22+
- `libasound2-dev` (ALSA) / PipeWire / PulseAudio
- Sixel-capable terminal recommended (e.g. `foot`, `wezterm`)

### Build from source
```bash
git clone https://github.com/fl0p3r/yamusic.git
cd yamusic
go build -o ~/.local/bin/yamusic .
```

### Omarchy Scratchpad Setup
To bind `yamusic` to a scratchpad in Hyprland (`~/.config/hypr/hyprland.conf` or Omarchy bindings):

```ini
bind = $mainMod, S, togglespecialworkspace, scratchpad
windowrulev2 = workspace special:scratchpad, class:^(yamusic-scratchpad)$
exec-once = foot --app-id=yamusic-scratchpad -e ~/.local/bin/yamusic
```

---

## ⚙️ Configuration

The configuration file is located at `~/.config/yamusic-tui/config.yaml`.

Key options:
```yaml
token: <your_yandex_music_token>
buffer-size-ms: 80
rewind-duration-s: 5
volume: 0.5
volume-step: 0.05
repeat: off       # off, all, one
crossfade: true   # smooth fading between tracks
show-cover: true  # render album covers (sixel/ansi)
show-lyrics: false
wave:
  mood: all       # all, energetic, happy, sad, calm
  diversity: default # default, favorite, discover, popular
  language: any   # any, russian, not-russian, without-words
```

---

## 📜 License & Credits

This project is licensed under the [GNU General Public License v3.0](LICENSE).  
Original base project by [DECE2183](https://github.com/DECE2183/yamusic-tui).
