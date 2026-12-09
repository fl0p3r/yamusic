package mainpage

import (
	"testing"

	"github.com/dece2183/yamusic-tui/api"
	"github.com/dece2183/yamusic-tui/config"
	"github.com/dece2183/yamusic-tui/ui/components/playlist"
	"github.com/dece2183/yamusic-tui/ui/components/tracklist"
)

// A pinned album is stored as a playlist.Item with Kind == ALBUMS but with
// Tracks filled and Albums left empty, and thus SelectedAlbum keeps its zero
// value (0). displayPlaylist must not index into the empty Albums slice.
func TestDisplayPlaylistPinnedAlbumDoesNotPanic(t *testing.T) {
	if err := config.InitialLoad(); err != nil {
		t.Fatalf("config init: %v", err)
	}

	likes := make(map[string]bool)
	cache := make(map[string]bool)

	m := &Model{
		tracklist: tracklist.New(nil, &likes, &cache),
	}

	pl := &playlist.Item{
		Name:    "Pinned Album",
		Kind:    playlist.ALBUMS,
		Active:  true,
		Subitem: true,
		Tracks:  []api.Track{{Id: "1", Title: "track"}},
	}

	m.displayPlaylist(pl)
}

func TestArtistCardDisplayAndTabs(t *testing.T) {
	if err := config.InitialLoad(); err != nil {
		t.Fatalf("config init: %v", err)
	}

	likes := make(map[string]bool)
	cache := make(map[string]bool)

	m := &Model{
		tracklist: tracklist.New(nil, &likes, &cache),
	}

	artist := &api.Artist{
		Id:     42,
		Name:   "Depeche Mode",
		Genres: []string{"synthpop", "electronic"},
	}

	pl := &playlist.Item{
		Name:            "artist: Depeche Mode",
		Kind:            playlist.ARTIST,
		Active:          true,
		Subitem:         true,
		Artist:          artist,
		ArtistTab:       0,
		ArtistLoaded:    true,
		ArtistAllLoaded: true,
		ArtistPopular: []api.Track{
			{Id: "1", Title: "Enjoy the Silence"},
			{Id: "2", Title: "Personal Jesus"},
		},
		ArtistAllTracks: []api.Track{
			{Id: "3", Title: "Never Let Me Down Again"},
		},
		Albums: []api.Album{
			{Id: 100, Title: "Violator", Year: 1990, MetaType: "album"},
			{Id: 101, Title: "Music for the Masses", Year: 1987, MetaType: "album"},
		},
		SelectedAlbum: -1,
	}
	pl.Tracks = pl.ArtistPopular

	m.displayPlaylist(pl)
	if !m.tracklist.ArtistCardActive {
		t.Fatalf("expected ArtistCardActive to be true")
	}
	if m.tracklist.ArtistName != "Depeche Mode" {
		t.Fatalf("unexpected ArtistName: %q", m.tracklist.ArtistName)
	}
	if len(m.tracklist.Items()) != 2 {
		t.Fatalf("expected 2 popular tracks, got %d", len(m.tracklist.Items()))
	}

	pl.ArtistTab = 1
	m.displayPlaylist(pl)
	if len(m.tracklist.Items()) != 2 || m.tracklist.Items()[0].Album == nil {
		t.Fatalf("expected 2 album items on Albums tab, got %+v", m.tracklist.Items())
	}

	pl.ArtistTab = 2
	pl.Tracks = pl.ArtistAllTracks
	m.displayPlaylist(pl)
	if len(m.tracklist.Items()) != 1 || m.tracklist.Items()[0].Track == nil || m.tracklist.Items()[0].Track.Id != "3" {
		t.Fatalf("expected 1 track on All tracks tab, got %+v", m.tracklist.Items())
	}

	other := &playlist.Item{
		Name:   "other name",
		Kind:   playlist.ARTIST,
		Artist: &api.Artist{Id: 42, Name: "Depeche Mode"},
	}
	if !pl.IsSame(other) {
		t.Fatalf("expected IsSame to match artist cards with same artist ID")
	}
}
