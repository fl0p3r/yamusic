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

type searchSuggestMsg struct {
	seq         uint64
	suggestions []string
	err         error
}

type searchResultsMsg struct {
	query        string
	addedItems   []*playlist.Item
	err          error
	searchConfig *config.Search
}

type artistCardsLoadedMsg struct {
	cards []*playlist.Item
}

type artistCardDataMsg struct {
	pl      *playlist.Item
	popular []api.Track
	albums  []api.Album
}

type artistAllTracksMsg struct {
	pl     *playlist.Item
	tracks []api.Track
}

func (m *Model) searchControl(msg search.Control) tea.Cmd {
	switch msg {
	case search.SELECT:
		m.isSearchActive = false

		req, ok := m.searchDialog.SuggestionValue()
		if !ok {
			return nil
		}
		if m.client == nil {
			m.tracker.ShowError("offline")
			return nil
		}

		m.isLoading = true
		return tea.Batch(m.spinner.Tick, m.runSearchCmd(req, config.Current.Search))
	case search.CANCEL:
		m.isSearchActive = false
	case search.UPDATE_SUGGESTIONS:
		if m.client == nil {
			return nil
		}
		m.suggestSeq++
		seq := m.suggestSeq
		part := m.searchDialog.InputValue()
		client := m.client
		return func() tea.Msg {
			suggestions, err := client.SearchSuggest(part)
			return searchSuggestMsg{
				seq:         seq,
				suggestions: suggestions.Suggestions,
				err:         err,
			}
		}
	}

	return nil
}

func (m *Model) handleSearchSuggestMsg(msg searchSuggestMsg) {
	if msg.seq != m.suggestSeq || !m.isSearchActive {
		return
	}
	if msg.err != nil {
		log.Print(log.LVL_ERROR, "failed to obtain search suggestions: %s", msg.err)
		m.tracker.ShowError("search suggestion")
		return
	}
	m.searchDialog.SetSuggestions(msg.suggestions)
}

func (m *Model) runSearchCmd(req string, searchConfig *config.Search) tea.Cmd {
	client := m.client
	return func() tea.Msg {
		searchRes, err := client.Search(req, api.SEARCH_ALL)
		if err != nil {
			return searchResultsMsg{query: req, err: err}
		}

		waves, waveErr := client.SearchWaves(req)
		if waveErr != nil {
			log.Print(log.LVL_ERROR, "failed to search waves [%s]: %s", req, waveErr)
		}

		added := m.buildSearchResultItems(client, searchRes, waves, searchConfig)
		return searchResultsMsg{
			query:        req,
			addedItems:   added,
			searchConfig: searchConfig,
		}
	}
}

func (m *Model) handleSearchResultsMsg(msg searchResultsMsg) tea.Cmd {
	m.isLoading = false
	if msg.err != nil {
		log.Print(log.LVL_ERROR, "failed to search [%s]: %s", msg.query, msg.err)
		m.tracker.ShowError("search")
		return m.scheduleSixelDraw()
	}

	if len(msg.addedItems) == 0 {
		return m.scheduleSixelDraw()
	}

	playlists := m.playlists.Items()
	searchResIndex := len(playlists) + 2
	for i, pl := range playlists {
		if !pl.Active && !pl.Subitem && pl.Name == "search results:" {
			searchResIndex = i + 1
			if m.currentPlaylistIndex > searchResIndex {
				m.currentPlaylistIndex = -1
				m.currentAlbumIndex = -1
			}
			if i > 0 {
				playlists = playlists[:i-1]
			} else {
				playlists = playlists[:0]
			}
			searchResIndex = len(playlists) + 2
			break
		}
	}

	playlists = append(playlists,
		&playlist.Item{Name: "", Kind: playlist.NONE, Active: false, Subitem: false},
		&playlist.Item{Name: "search results:", Kind: playlist.NONE, Active: false, Subitem: false},
	)
	playlists = append(playlists, msg.addedItems...)

	cmd := m.playlists.SetItems(playlists)
	m.playlists.Select(searchResIndex)
	m.Send(playlist.CURSOR_DOWN)
	return tea.Batch(cmd, m.scheduleSixelDraw())
}

func (m *Model) buildSearchResultItems(client *api.YaMusicClient, res api.SearchResult, waves []api.WaveSearchItem, searchConfig *config.Search) []*playlist.Item {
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
			go m.loadSearchWave(&wg, client, waves[i], &waveBlocks[i])
		}
	}

	if searchConfig != nil && searchConfig.Artists && len(res.Artists.Results) > 0 {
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
					popular, albums := fetchArtistCardDataSync(client, c)
					c.ArtistPopular = popular
					c.Albums = albums
					c.ArtistLoaded = true
					if c.ArtistTab == 0 {
						c.Tracks = popular
					}
				}(card)
			}
		}
	}

	if searchConfig != nil && searchConfig.Albums && len(res.Albums.Results) > 0 {
		albumBlocks = make([]menuBlock, len(res.Albums.Results))
		for i := range res.Albums.Results {
			album := &res.Albums.Results[i]
			if album.Id == 0 {
				continue
			}
			wg.Add(1)
			go m.loadSearchAlbums(&wg, client, album, &albumBlocks[i])
		}
	}

	if searchConfig != nil && searchConfig.Playlists && len(res.Playlists.Results) > 0 {
		playlistBlocks = make([]menuBlock, len(res.Playlists.Results))
		for i := range res.Playlists.Results {
			pl := &res.Playlists.Results[i]
			if pl.Kind == 0 || pl.Owner.Uid == 0 {
				continue
			}
			wg.Add(1)
			go m.loadSearchPlaylists(&wg, client, pl, &playlistBlocks[i])
		}
	}

	wg.Wait()

	var added []*playlist.Item
	for i := range artistBlocks {
		if artistBlocks[i].err != nil || len(artistBlocks[i].items) == 0 {
			continue
		}
		added = append(added, artistBlocks[i].items...)
	}
	if len(res.Tracks.Results) > 0 {
		added = append(added, &playlist.Item{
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
		added = append(added, waveBlocks[i].items...)
	}
	for i := range albumBlocks {
		if albumBlocks[i].err != nil || len(albumBlocks[i].items) == 0 {
			continue
		}
		added = append(added, albumBlocks[i].items...)
	}
	for i := range playlistBlocks {
		if playlistBlocks[i].err != nil || len(playlistBlocks[i].items) == 0 {
			continue
		}
		added = append(added, playlistBlocks[i].items...)
	}
	return added
}

func (m *Model) loadSearchWave(wg *sync.WaitGroup, client *api.YaMusicClient, wave api.WaveSearchItem, block *menuBlock) {
	defer wg.Done()

	if client == nil || len(wave.Seeds) == 0 {
		return
	}

	session, err := client.RotorNewSessionSeeds(wave.Seeds)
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

func fetchArtistCardDataSync(client *api.YaMusicClient, pl *playlist.Item) ([]api.Track, []api.Album) {
	if client == nil || pl == nil || pl.Artist == nil || pl.Artist.Id == 0 {
		return nil, nil
	}

	var wg sync.WaitGroup
	var popular []api.Track
	var albums []api.Album

	wg.Add(2)
	go func() {
		defer wg.Done()
		artistTracks, err := client.ArtistPopularTracks(pl.Artist.Id)
		if err != nil {
			log.Print(log.LVL_ERROR, "failed to obtain artist [%s] popular tracks: %s", pl.Artist.Name, err)
			return
		}
		if len(artistTracks.Tracks) == 0 {
			return
		}
		tracks, err := client.Tracks(artistTracks.Tracks)
		if err != nil {
			log.Print(log.LVL_ERROR, "failed to obtain artist [%s] popular tracks full info: %s", pl.Artist.Name, err)
			return
		}
		popular = tracks
	}()

	go func() {
		defer wg.Done()
		artistAlbums, err := client.ArtistAlbums(pl.Artist.Id)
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
	return popular, albums
}

func (m *Model) fetchArtistCardDataCmd(pl *playlist.Item) tea.Cmd {
	client := m.client
	return func() tea.Msg {
		popular, albums := fetchArtistCardDataSync(client, pl)
		return artistCardDataMsg{
			pl:      pl,
			popular: popular,
			albums:  albums,
		}
	}
}

func (m *Model) handleArtistCardDataMsg(msg artistCardDataMsg) tea.Cmd {
	m.isLoading = false
	if msg.pl != nil {
		msg.pl.ArtistPopular = msg.popular
		msg.pl.Albums = msg.albums
		msg.pl.ArtistLoaded = true
		if msg.pl.ArtistTab == 0 {
			msg.pl.Tracks = msg.popular
		}
		if sel := m.playlists.SelectedItem(); sel != nil && sel.IsSame(msg.pl) {
			m.displayPlaylist(msg.pl)
			m.indicateCurrentTrackPlaying(m.tracker.IsPlaying())
		}
	}
	return m.scheduleSixelDraw()
}

func (m *Model) fetchArtistAllTracksCmd(pl *playlist.Item) tea.Cmd {
	client := m.client
	return func() tea.Msg {
		if client == nil || pl == nil || pl.Artist == nil || pl.Artist.Name == "" {
			return artistAllTracksMsg{pl: pl}
		}
		res, err := client.Search(pl.Artist.Name, api.SEARCH_TRACK)
		if err != nil {
			log.Print(log.LVL_ERROR, "failed to search artist [%s] tracks: %s", pl.Artist.Name, err)
			return artistAllTracksMsg{pl: pl}
		}
		return artistAllTracksMsg{
			pl:     pl,
			tracks: res.Tracks.Results,
		}
	}
}

func (m *Model) handleArtistAllTracksMsg(msg artistAllTracksMsg) tea.Cmd {
	m.isLoading = false
	if msg.pl != nil {
		msg.pl.ArtistAllTracks = msg.tracks
		msg.pl.ArtistAllLoaded = true
		if msg.pl.ArtistTab == 2 {
			msg.pl.Tracks = msg.tracks
		}
		if sel := m.playlists.SelectedItem(); sel != nil && sel.IsSame(msg.pl) {
			m.displayPlaylist(msg.pl)
			m.indicateCurrentTrackPlaying(m.tracker.IsPlaying())
		}
	}
	return m.scheduleSixelDraw()
}

func (m *Model) openArtistCardsCmd(artists []api.Artist) tea.Cmd {
	client := m.client
	artistsCopy := make([]api.Artist, len(artists))
	copy(artistsCopy, artists)

	return func() tea.Msg {
		var cards []*playlist.Item
		var firstCard *playlist.Item
		for i := range artistsCopy {
			if artistsCopy[i].Id == 0 {
				continue
			}
			artistCopy := artistsCopy[i]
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
			cards = append(cards, card)
		}

		if firstCard != nil {
			popular, albums := fetchArtistCardDataSync(client, firstCard)
			firstCard.ArtistPopular = popular
			firstCard.Albums = albums
			firstCard.ArtistLoaded = true
			if firstCard.ArtistTab == 0 {
				firstCard.Tracks = popular
			}
		}

		return artistCardsLoadedMsg{cards: cards}
	}
}

func (m *Model) handleArtistCardsLoadedMsg(msg artistCardsLoadedMsg) tea.Cmd {
	m.isLoading = false
	if len(msg.cards) == 0 {
		return m.scheduleSixelDraw()
	}

	playlists := m.playlists.Items()
	searchResIndex := len(playlists) + 2
	for i, pl := range playlists {
		if !pl.Active && !pl.Subitem && pl.Name == "search results:" {
			searchResIndex = i + 1
			if m.currentPlaylistIndex > searchResIndex {
				m.currentPlaylistIndex = -1
				m.currentAlbumIndex = -1
			}
			if i > 0 {
				playlists = playlists[:i-1]
			} else {
				playlists = playlists[:0]
			}
			searchResIndex = len(playlists) + 2
			break
		}
	}

	playlists = append(playlists,
		&playlist.Item{Name: "", Kind: playlist.NONE, Active: false, Subitem: false},
		&playlist.Item{Name: "search results:", Kind: playlist.NONE, Active: false, Subitem: false},
	)
	playlists = append(playlists, msg.cards...)

	cmd := m.playlists.SetItems(playlists)
	m.playlists.Select(searchResIndex)
	m.Send(playlist.CURSOR_DOWN)
	return tea.Batch(cmd, m.scheduleSixelDraw())
}

func (m *Model) loadSearchAlbums(wg *sync.WaitGroup, client *api.YaMusicClient, album *api.Album, block *menuBlock) {
	defer wg.Done()

	if client == nil {
		return
	}

	albumWithTracks, err := client.Album(album.Id, true)
	if err != nil {
		log.Print(log.LVL_ERROR, "failed to obtain album [%s] tracks: %s", album.Title, err)
		block.err = errors.New("search album tracks")
		return
	}

	albumArtists := helpers.ArtistList(albumWithTracks.Artists)
	albumTracks := make([]api.Track, 0)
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

func (m *Model) loadSearchPlaylists(wg *sync.WaitGroup, client *api.YaMusicClient, pl *api.Playlist, block *menuBlock) {
	defer wg.Done()

	if client == nil {
		return
	}

	playlistTracks, err := client.PlaylistTracks(pl.Kind, pl.Owner.Uid, false)
	if err != nil {
		log.Print(log.LVL_ERROR, "failed to obtain playlist [%s] tracks: %s", pl.Title, err)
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
