package mainpage

import (
	"image"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/dece2183/yamusic-tui/api"
	"github.com/dece2183/yamusic-tui/config"
	"github.com/dece2183/yamusic-tui/ui/components/playlist"
	"github.com/dece2183/yamusic-tui/ui/components/tracker"
	"github.com/dece2183/yamusic-tui/ui/components/tracklist"
	"github.com/dece2183/yamusic-tui/ui/style"
	"github.com/muesli/termenv"
)

func TestCompactLayoutExactBounds(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	_ = config.InitialLoad()
	style.Apply(config.Current.Style)
	config.Current.Layout = "bento"
	config.Current.ShowCover = true

	likes := map[string]bool{"1": true}
	cached := map[string]bool{}

	m := &Model{
		width:           140,
		height:          40,
		likedTracksMap:  likes,
		cachedTracksMap: cached,
		playlists:       playlist.New(nil, "yamusic"),
		tracklist:       tracklist.New(nil, &likes, &cached),
		tracker:         tracker.New(nil, &likes),
		coverData: &coverRenderData{
			trackId: "1",
			img:     image.NewRGBA(image.Rect(0, 0, 100, 100)),
		},
	}

	var pls []*playlist.Item
	for i := 0; i < 12; i++ {
		pls = append(pls, &playlist.Item{
			Name:   "Very Long Playlist Name Number",
			Kind:   playlist.USER,
			Active: true,
		})
	}
	m.playlists.SetItems(pls)
	m.playlists.Select(3)

	m.tracklist.SetItems([]tracklist.Item{
		{
			IsPlaying: true,
			Artists:   "Barrabás & Very Long Featured Artist Name",
			Track: &api.Track{
				Id:         "1",
				Title:      "Dolores With Extremely Long Track Title That Must Truncate",
				DurationMs: 303000,
				Available:  true,
				Albums:     []api.Album{{Title: "Bestial Long Album Name"}},
			},
		},
		{
			IsPlaying: false,
			Artists:   "МакЅим",
			Track: &api.Track{
				Id:         "2",
				Title:      "Трудный возраст",
				DurationMs: 224000,
				Available:  true,
				Albums:     []api.Album{{Title: "ТРУДНЫЙ ВОЗРАСТ"}},
			},
		},
	})

	for _, tc := range []struct {
		name   string
		render func() string
	}{
		{"bento", m.viewBento},
		{"triple", m.viewTriple},
	} {
		out := tc.render()
		lines := strings.Split(out, "\n")
		if len(lines) > m.height {
			t.Fatalf("%s height overflow: got %d lines, max %d", tc.name, len(lines), m.height)
		}
		for i, l := range lines {
			w := lipgloss.Width(l)
			if w > m.width {
				t.Fatalf("%s line %d width overflow: got %d, max %d; line=%q", tc.name, i, w, m.width, l)
			}
		}
	}

	// Laptop quake-panel compact sizes: left panel and lyrics must stay visible without overflow.
	m.tracker.SetLirycs(true)
	for _, sz := range []struct{ w, h int }{{64, 18}, {72, 20}, {90, 20}} {
		m.width = sz.w
		m.height = sz.h
		m.playlists.Hidden = m.width < style.SidePanelAutohide
		outBento := m.viewBento()
		if !strings.Contains(outBento, "YAMUSIC") {
			t.Fatalf("bento %dx%d (hidden=%v autohide=%d) should render left library panel; got:\n%s", sz.w, sz.h, m.playlists.Hidden, style.SidePanelAutohide, outBento)
		}
		if !strings.Contains(outBento, "Lyrics") {
			t.Fatalf("bento %dx%d should render lyrics panel", sz.w, sz.h)
		}
		for i, l := range strings.Split(outBento, "\n") {
			if lw := lipgloss.Width(l); lw > sz.w {
				t.Fatalf("bento %dx%d line %d width overflow: got %d, max %d", sz.w, sz.h, i, lw, sz.w)
			}
		}
		outTriple := m.viewTriple()
		if !strings.Contains(outTriple, "Library") {
			t.Fatalf("triple %dx%d should render left library panel", sz.w, sz.h)
		}
		for i, l := range strings.Split(outTriple, "\n") {
			if lw := lipgloss.Width(l); lw > sz.w {
				t.Fatalf("triple %dx%d line %d width overflow: got %d, max %d", sz.w, sz.h, i, lw, sz.w)
			}
		}
	}
}
