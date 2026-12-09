package mainpage

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dece2183/yamusic-tui/api"
	"github.com/dece2183/yamusic-tui/config"
	"github.com/dece2183/yamusic-tui/log"
	"github.com/dece2183/yamusic-tui/ui/components/playlist"
	"github.com/dece2183/yamusic-tui/ui/components/search"
	"github.com/dece2183/yamusic-tui/ui/helpers"
)

func (m *Model) searchControl(msg search.Control) tea.Cmd {
	var cmd tea.Cmd

	switch msg {
	case search.SELECT:
		m.isSearchActive = false

		req, ok := m.searchDialog.SuggestionValue()
		if !ok {
			return nil
		}

		searchRes, err := m.client.Search(req, api.SEARCH_ALL)
		if err != nil {
			log.Print(log.LVL_ERROR, "failed to search [%s]: %s", req, err)
			m.tracker.ShowError("search")
			return nil
		}

		waves, waveErr := m.client.SearchWaves(req)
		if waveErr != nil {
			log.Print(log.LVL_ERROR, "failed to search waves [%s]: %s", req, waveErr)
		}

		m.isLoading = true
		go m.displaySearchResults(searchRes, waves, nil)
		return m.spinner.Tick
	case search.CANCEL:
		m.isSearchActive = false
	case search.UPDATE_SUGGESTIONS:
		suggestions, err := m.client.SearchSuggest(m.searchDialog.InputValue())
		if err != nil {
			log.Print(log.LVL_ERROR, "failed to obtain search [%s] suggestions: %s", m.searchDialog.InputValue(), err)
			m.tracker.ShowError("search seggestion")
			return nil
		}
		m.searchDialog.SetSuggestions(suggestions.Suggestions)
	}

	return cmd
}

func (m *Model) displaySearchResults(res api.SearchResult, waves []api.WaveSearchItem, searchConfig *config.Search) {
	defer m.Send(LOADING_DONE)

	playlists := m.playlists.Items()
	searchResIndex := len(playlists) + 2
	for i, pl := range playlists {
		if !pl.Active && !pl.Subitem && pl.Name == "search results:" {
			searchResIndex = i + 1
			if m.currentPlaylistIndex > searchResIndex {
				m.currentPlaylistIndex = -1
				m.currentAlbumIndex = -1
			}
			playlists = playlists[:i-1]
			break
		}
	}

	playlists = append(playlists,
		&playlist.Item{Name: "", Kind: playlist.NONE, Active: false, Subitem: false},
		&playlist.Item{Name: "search results:", Kind: playlist.NONE, Active: false, Subitem: false},
	)

	var (
		wg             sync.WaitGroup
		waveBlocks     []menuBlock
		artistBlocks   []menuBlock
		albumBlocks    []menuBlock
		playlistBlocks []menuBlock
	)

	if searchConfig == nil {
		searchConfig = config.Current.Search
	}

	if len(waves) > 0 {
		waveBlocks = make([]menuBlock, len(waves))
		for i := range waves {
			wg.Add(1)
			go m.loadSearchWave(&wg, waves[i], &waveBlocks[i])
		}
	}

	if searchConfig.Artists && len(res.Artists.Results) > 0 {
		limit := min(len(res.Artists.Results), 3)
		artistBlocks = make([]menuBlock, limit)
		for i := 0; i < limit; i++ {
			artist := res.Artists.Results[i]
			if artist.Id == 0 {
				continue
			}
			card := &playlist.Item{
				Name:          "artist: " + artist.Name,
				Kind:          playlist.ARTIST,
				Active:        true,
				Subitem:       true,
				Artist:        &artist,
				SelectedAlbum: -1,
			}
			if i == 0 && len(res.Tracks.Results) > 0 {
				card.ArtistAllTracks = res.Tracks.Results
				card.ArtistAllLoaded = true
			}
			artistBlocks[i].items = []*playlist.Item{card}
			if i == 0 {
				wg.Add(1)
				go func(c *playlist.Item) {
					defer wg.Done()
					m.fetchArtistCardData(c)
				}(card)
			}
		}
	}

	if searchConfig.Albums && len(res.Albums.Results) > 0 {
		albumBlocks = make([]menuBlock, len(res.Albums.Results))
		for i := range res.Albums.Results {
			album := &res.Albums.Results[i]
			if album.Id == 0 {
				continue
			}
			wg.Add(1)
			go m.loadSearchAlbums(&wg, album, &albumBlocks[i])
		}
	}

	if searchConfig.Playlists && len(res.Playlists.Results) > 0 {
		playlistBlocks = make([]menuBlock, len(res.Playlists.Results))
		for i := range res.Playlists.Results {
			pl := &res.Playlists.Results[i]
			if pl.Kind == 0 || pl.Owner.Uid == 0 {
				continue
			}
			wg.Add(1)
			go m.loadSearchPlaylists(&wg, pl, &playlistBlocks[i])
		}
	}

	wg.Wait()
	for i := range artistBlocks {
		if artistBlocks[i].err != nil || len(artistBlocks[i].items) == 0 {
			continue
		}
		playlists = append(playlists, artistBlocks[i].items...)
	}
	if len(res.Tracks.Results) > 0 {
		playlists = append(playlists, &playlist.Item{
			Name:    "search \"" + res.Text + "\"",
			Active:  true,
			Subitem: true,
			Tracks:  res.Tracks.Results,
		})
	}
	for i := range waveBlocks {
		if waveBlocks[i].err != nil || len(waveBlocks[i].items) == 0 {
			continue
		}
		playlists = append(playlists, waveBlocks[i].items...)
	}
	for i := range albumBlocks {
		if albumBlocks[i].err != nil || len(albumBlocks[i].items) == 0 {
			continue
		}
		playlists = append(playlists, albumBlocks[i].items...)
	}
	for i := range playlistBlocks {
		if playlistBlocks[i].err != nil || len(playlistBlocks[i].items) == 0 {
			continue
		}
		playlists = append(playlists, playlistBlocks[i].items...)
	}

	if !playlists[len(playlists)-1].Active {
		return
	}

	m.playlists.SetItems(playlists)
	m.playlists.Select(searchResIndex)
	m.Send(playlist.CURSOR_DOWN)
}

func (m *Model) loadSearchWave(wg *sync.WaitGroup, wave api.WaveSearchItem, block *menuBlock) {
	defer wg.Done()

	if m.client == nil || len(wave.Seeds) == 0 {
		return
	}

	session, err := m.client.RotorNewSessionSeeds(wave.Seeds)
	if err != nil || len(session.Sequence) == 0 {
		log.Print(log.LVL_ERROR, "failed to start searched wave [%s]: %s", wave.Title, err)
		block.err = errors.New("search wave")
		return
	}

	item := &playlist.Item{
		Name:         "wave: " + wave.Title,
		Kind:         playlist.MYWAVE,
		Active:       true,
		Subitem:      true,
		Rotor:        true,
		SessionId:    session.RadioSessionId,
		SessionBatch: session.BatchId,
		StationId:    wave.Id,
		Tracks:       []api.Track{session.Sequence[0].Track},
	}
	if len(session.AcceptedSeeds) > 0 {
		item.StationId = session.AcceptedSeeds[0]
	}
	block.items = append(block.items, item)
}

func (m *Model) fetchArtistCardData(pl *playlist.Item) {
	if m.client == nil || pl == nil || pl.Artist == nil || pl.Artist.Id == 0 {
		return
	}

	var wg sync.WaitGroup
	var popular []api.Track
	var albums []api.Album

	wg.Add(2)
	go func() {
		defer wg.Done()
		artistTracks, err := m.client.ArtistPopularTracks(pl.Artist.Id)
		if err != nil {
			log.Print(log.LVL_ERROR, "failed to obtain artist [%s] popular tracks: %s", pl.Artist.Name, err)
			return
		}
		if len(artistTracks.Tracks) == 0 {
			return
		}
		tracks, err := m.client.Tracks(artistTracks.Tracks)
		if err != nil {
			log.Print(log.LVL_ERROR, "failed to obtain artist [%s] popular tracks full info: %s", pl.Artist.Name, err)
			return
		}
		popular = tracks
	}()

	go func() {
		defer wg.Done()
		artistAlbums, err := m.client.ArtistAlbums(pl.Artist.Id)
		if err != nil {
			log.Print(log.LVL_ERROR, "failed to obtain artist [%s] albums: %s", pl.Artist.Name, err)
			return
		}
		slices.SortFunc(artistAlbums, func(a, b api.Album) int {
			return b.Year - a.Year
		})
		albums = artistAlbums
	}()

	wg.Wait()

	pl.ArtistPopular = popular
	pl.Albums = albums
	pl.ArtistLoaded = true
	if pl.ArtistTab == 0 {
		pl.Tracks = popular
	}
}

func (m *Model) fetchArtistAllTracks(pl *playlist.Item) {
	if m.client == nil || pl == nil || pl.Artist == nil || pl.Artist.Name == "" {
		return
	}
	res, err := m.client.Search(pl.Artist.Name, api.SEARCH_TRACK)
	if err != nil {
		log.Print(log.LVL_ERROR, "failed to search artist [%s] tracks: %s", pl.Artist.Name, err)
		return
	}
	pl.ArtistAllTracks = res.Tracks.Results
	pl.ArtistAllLoaded = true
	if pl.ArtistTab == 2 {
		pl.Tracks = res.Tracks.Results
	}
}

func (m *Model) openArtistCards(artists []api.Artist) {
	defer m.Send(LOADING_DONE)

	playlists := m.playlists.Items()
	searchResIndex := len(playlists) + 2
	for i, pl := range playlists {
		if !pl.Active && !pl.Subitem && pl.Name == "search results:" {
			searchResIndex = i + 1
			if m.currentPlaylistIndex > searchResIndex {
				m.currentPlaylistIndex = -1
				m.currentAlbumIndex = -1
			}
			playlists = playlists[:i-1]
			break
		}
	}

	playlists = append(playlists,
		&playlist.Item{Name: "", Kind: playlist.NONE, Active: false, Subitem: false},
		&playlist.Item{Name: "search results:", Kind: playlist.NONE, Active: false, Subitem: false},
	)

	var firstCard *playlist.Item
	for i := range artists {
		if artists[i].Id == 0 {
			continue
		}
		artistCopy := artists[i]
		card := &playlist.Item{
			Name:          "artist: " + artistCopy.Name,
			Kind:          playlist.ARTIST,
			Active:        true,
			Subitem:       true,
			Artist:        &artistCopy,
			SelectedAlbum: -1,
		}
		if firstCard == nil {
			firstCard = card
		}
		playlists = append(playlists, card)
	}

	if firstCard == nil {
		return
	}

	m.fetchArtistCardData(firstCard)
	m.playlists.SetItems(playlists)
	m.playlists.Select(searchResIndex)
	m.Send(playlist.CURSOR_DOWN)
}

func (m *Model) loadSearchAlbums(wg *sync.WaitGroup, album *api.Album, block *menuBlock) {
	defer wg.Done()

	if m.client == nil {
		return
	}

	albumWithTracks, err := m.client.Album(album.Id, true)
	if err != nil {
		sval, _ := m.searchDialog.SuggestionValue()
		log.Print(log.LVL_ERROR, "failed to obtain search [%s] album [%s] tracks: %s", sval, album.Title, err)
		block.err = errors.New("search album tracks")
		return
	}

	albumArtists := helpers.ArtistList(albumWithTracks.Artists)
	albumTracks := make([]api.Track, 0, len(albumWithTracks.Volumes[0]))
	for _, volume := range albumWithTracks.Volumes {
		albumTracks = append(albumTracks, volume...)
	}

	block.items = append(block.items, &playlist.Item{
		Name:    fmt.Sprintf("%s (%s)", albumWithTracks.Title, albumArtists),
		Active:  true,
		Subitem: true,
		Tracks:  albumTracks,
	})
}

func (m *Model) loadSearchPlaylists(wg *sync.WaitGroup, pl *api.Playlist, block *menuBlock) {
	defer wg.Done()

	if m.client == nil {
		return
	}

	playlistTracks, err := m.client.PlaylistTracks(pl.Kind, pl.Owner.Uid, false)
	if err != nil {
		sval, _ := m.searchDialog.SuggestionValue()
		log.Print(log.LVL_ERROR, "failed to obtain search [%s] playlist [%s] tracks: %s", sval, pl.Title, err)
		block.err = errors.New("search playlist tracks")
		return
	}

	block.items = append(block.items, &playlist.Item{
		Name:    pl.Title + " by " + pl.Owner.Name,
		Active:  true,
		Subitem: true,
		Tracks:  playlistTracks,
	})
}
