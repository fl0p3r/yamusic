package mainpage

import (
	"context"
	"errors"
	"net"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dece2183/yamusic-tui/api"
	"github.com/dece2183/yamusic-tui/cache"
	"github.com/dece2183/yamusic-tui/config"
	"github.com/dece2183/yamusic-tui/log"
	"github.com/dece2183/yamusic-tui/ui/components/playlist"
)

type LoadingMsg uint

const (
	LOADING_DONE LoadingMsg = iota
	RECONNECT_READY
)

var reconnectActive atomic.Bool

type menuBlock struct {
	items []*playlist.Item
	err   error
}

func (m *Model) initialLoad() {
	m.tracker.HideError()
	m.playlists.Reset()
	go api.InitUncensoredCatalog()

	if len(config.Current.Token) == 0 {
		log.Print(log.LVL_ERROR, "missing client token, check the config file at '%s'", config.Path())
		m.tracker.ShowError("missing token")
		m.client = nil
	} else {
		c, err := api.NewClient(config.DirName, config.Current.Token)
		m.client = c
		if err != nil {
			var urlErr *url.Error
			var netErr net.Error
			if errors.As(err, &urlErr) || errors.As(err, &netErr) || errors.Is(err, context.DeadlineExceeded) {
				log.Print(log.LVL_ERROR, "failed to connect to the Yandex server: %s", err)
				m.tracker.ShowError("unable to connect to the Yandex server")
				go m.waitAndReconnect()
			} else {
				log.Print(log.LVL_ERROR, "client init error: %s", err)
				m.tracker.ShowError("unable to login: " + err.Error())
			}
		}
	}

	var (
		wg                     sync.WaitGroup
		myWaveMenuBlock        menuBlock
		localTracksMenuBlock   menuBlock
		likedTracksMenuBlock   menuBlock
		likedAlbumsMenuBlock   menuBlock
		pinnedAlbumsMenuBlock  menuBlock
		userPlaylistsMenuBlock menuBlock
	)

	wg.Add(6)
	go m.loadMyWave(&wg, &myWaveMenuBlock)
	go m.loadLocalTracks(&wg, &localTracksMenuBlock)
	go m.loadLikedTracks(&wg, &likedTracksMenuBlock)
	go m.loadLikedAlbums(&wg, &likedAlbumsMenuBlock)
	go m.loadPinnedAlbums(&wg, &pinnedAlbumsMenuBlock)
	go m.loadUserPlaylists(&wg, &userPlaylistsMenuBlock)
	wg.Wait()

	if myWaveMenuBlock.err == nil {
		for _, item := range myWaveMenuBlock.items {
			m.playlists.InsertItem(-1, item)
		}
	} else {
		log.Print(log.LVL_ERROR, "unable to init rotor session: %s", myWaveMenuBlock.err)
		m.tracker.ShowError("unable to init rotor session")
	}

	if localTracksMenuBlock.err == nil {
		for _, item := range localTracksMenuBlock.items {
			m.playlists.InsertItem(-1, item)
			for _, tr := range item.Tracks {
				m.cachedTracksMap[tr.Id] = true
			}
		}
	} else {
		log.Print(log.LVL_ERROR, "failed to list cached tracks: %s", localTracksMenuBlock.err)
		m.tracker.ShowError("cache list")
	}

	m.playlists.InsertItem(-1, playlist.ItemEmpty())
	m.playlists.InsertItem(-1, playlist.ItemCategory("likes:"))

	if likedTracksMenuBlock.err == nil {
		for _, item := range likedTracksMenuBlock.items {
			m.playlists.InsertItem(-1, item)
			for _, tr := range item.Tracks {
				m.likedTracksMap[tr.Id] = true
			}
		}
	} else {
		log.Print(log.LVL_ERROR, "failed to obtain liked tracks: %s", likedTracksMenuBlock.err)
		m.tracker.ShowError("liked tracks")
	}

	if likedAlbumsMenuBlock.err == nil {
		for _, item := range likedAlbumsMenuBlock.items {
			m.playlists.InsertItem(-1, item)
		}
	} else {
		log.Print(log.LVL_ERROR, "failed to obtain liked albums: %s", likedAlbumsMenuBlock.err)
		m.tracker.ShowError("liked albums")
	}

	if pinnedAlbumsMenuBlock.err == nil {
		for _, item := range pinnedAlbumsMenuBlock.items {
			m.playlists.InsertItem(-1, item)
		}
	} else {
		log.Print(log.LVL_ERROR, "failed to obtain pinned albums: %s", pinnedAlbumsMenuBlock.err)
		m.tracker.ShowError("pinned albums")
	}

	if userPlaylistsMenuBlock.err == nil {
		for _, item := range userPlaylistsMenuBlock.items {
			m.playlists.InsertItem(-1, item)
		}
	} else {
		log.Print(log.LVL_ERROR, "failed to obtain user playlists: %s", userPlaylistsMenuBlock.err)
		m.tracker.ShowError("playlists")
	}

	m.currentPlaylistIndex = -1
	m.playlists.Select(0)
	m.Send(LOADING_DONE)
}

func (m *Model) waitAndReconnect() {
	if !reconnectActive.CompareAndSwap(false, true) {
		return
	}
	defer reconnectActive.Store(false)

	for i := 0; i < 40; i++ {
		time.Sleep(3 * time.Second)
		if len(config.Current.Token) == 0 {
			return
		}
		c, err := api.NewClient(config.DirName, config.Current.Token)
		if err == nil && c != nil {
			m.Send(RECONNECT_READY)
			return
		}
	}
}

func buildWaveSeeds(extra ...string) []string {
	seeds := []string{api.MyWaveId.String()}
	if config.Current.Wave != nil {
		if m := config.Current.Wave.Mood; m != "" && m != "all" {
			switch m {
			case "energetic":
				m = "active"
			case "happy":
				m = "fun"
			}
			seeds = append(seeds, "settingMoodEnergy:"+m)
		}
		if d := config.Current.Wave.Diversity; d != "" && d != "default" {
			seeds = append(seeds, "settingDiversity:"+d)
		}
		if l := config.Current.Wave.Language; l != "" && l != "any" {
			seeds = append(seeds, "settingLanguage:"+l)
		}
	}
	seeds = append(seeds, extra...)
	return seeds
}

func (m *Model) loadMyWave(wg *sync.WaitGroup, block *menuBlock) {
	defer wg.Done()

	if m.client == nil {
		return
	}

	session, err := m.client.RotorNewSessionSeeds(buildWaveSeeds())
	if err != nil {
		block.err = err
		return
	}

	st := &playlist.Item{Name: "my wave", Kind: playlist.MYWAVE, Active: true, Subitem: false, Rotor: true}
	st.SessionId = session.RadioSessionId
	st.SessionBatch = session.BatchId
	if len(session.AcceptedSeeds) > 0 {
		st.StationId = session.AcceptedSeeds[0]
	} else {
		st.StationId = session.Id
	}
	if len(session.Sequence) > 0 {
		st.Tracks = []api.Track{session.Sequence[0].Track}
	} else {
		block.err = errors.New("unable to get session tracks")
	}

	block.items = append(block.items, st)

	presets := []struct {
		name  string
		seeds []string
	}{
		{"wave: energetic", []string{api.MyWaveId.String(), "settingMoodEnergy:active"}},
		{"wave: happy", []string{api.MyWaveId.String(), "settingMoodEnergy:fun"}},
		{"wave: calm", []string{api.MyWaveId.String(), "settingMoodEnergy:calm"}},
		{"wave: sad", []string{api.MyWaveId.String(), "settingMoodEnergy:sad"}},
		{"wave: discover", []string{api.MyWaveId.String(), "settingDiversity:discover"}},
		{"wave: favorite", []string{api.MyWaveId.String(), "settingDiversity:favorite"}},
		{"wave: popular", []string{api.MyWaveId.String(), "settingDiversity:popular"}},
		{"wave: instrumental", []string{api.MyWaveId.String(), "settingLanguage:without-words"}},
	}

	for _, p := range presets {
		s, perr := m.client.RotorNewSessionSeeds(p.seeds)
		if perr != nil || len(s.Sequence) == 0 {
			continue
		}
		item := &playlist.Item{
			Name:         p.name,
			Kind:         playlist.MYWAVE,
			Active:       true,
			Subitem:      true,
			Rotor:        true,
			SessionId:    s.RadioSessionId,
			SessionBatch: s.BatchId,
			StationId:    s.Id,
			Tracks:       []api.Track{s.Sequence[0].Track},
		}
		if len(s.AcceptedSeeds) > 0 {
			item.StationId = s.AcceptedSeeds[0]
		}
		block.items = append(block.items, item)
	}
}

func (m *Model) loadLocalTracks(wg *sync.WaitGroup, block *menuBlock) {
	defer wg.Done()

	localTracks, err := cache.ListTracks()
	if err != nil {
		block.err = err
		return
	}

	st := &playlist.Item{Name: "local", Kind: playlist.LOCAL, Active: true, Subitem: false, Tracks: localTracks}
	block.items = append(block.items, st)
}

func (m *Model) loadLikedTracks(wg *sync.WaitGroup, block *menuBlock) {
	defer wg.Done()

	if m.client == nil {
		return
	}

	likes, err := m.client.LikedTracks()
	if err != nil {
		block.err = err
		return
	}

	ids := make([]string, len(likes))
	for i, tr := range likes {
		ids[i] = tr.Id
	}

	tracks, err := m.client.Tracks(ids)
	if err != nil {
		block.err = err
		return
	}

	st := &playlist.Item{Name: "tracks", Kind: playlist.LIKES, Active: len(tracks) > 0, Subitem: true, Tracks: tracks}
	block.items = append(block.items, st)
}

func (m *Model) loadLikedAlbums(wg *sync.WaitGroup, block *menuBlock) {
	defer wg.Done()

	if m.client == nil {
		return
	}

	likedAlbums, err := m.client.LikedAlbums()
	if err != nil {
		block.err = err
		return
	}

	albums := make([]api.Album, 0, len(likedAlbums))
	for _, albumInfo := range likedAlbums {
		album, err := m.client.Album(albumInfo.Id, true)
		if err != nil {
			log.Print(log.LVL_ERROR, "failed to obtain album [%d] info: %s", albumInfo.Id, err)
			continue
		}
		albums = append(albums, album)
	}

	st := &playlist.Item{Name: "albums", Kind: playlist.ALBUMS, Active: len(albums) > 0, Subitem: true, Albums: albums, SelectedAlbum: -1}
	block.items = append(block.items, st)
}

func (m *Model) loadPinnedAlbums(wg *sync.WaitGroup, block *menuBlock) {
	defer wg.Done()

	if m.client == nil {
		return
	}

	pinnedAlbums, err := m.client.PinnedAlbums()
	if err != nil {
		block.err = err
		return
	}

	albums := make([]api.Album, 0, len(pinnedAlbums))
	for _, albumInfo := range pinnedAlbums {
		album, err := m.client.Album(albumInfo.Data.Id, true)
		if err != nil {
			log.Print(log.LVL_ERROR, "failed to obtain pinned album [%d] info: %s", albumInfo.Data.Id, err)
			continue
		}
		albums = append(albums, album)
	}

	if len(albums) > 0 {
		block.items = append(block.items, playlist.ItemEmpty())
		block.items = append(block.items, playlist.ItemCategory("pins:"))
		block.items = append(block.items, pinnedAlbumItems(albums)...)
	}
}

// pinnedAlbumItems builds one flat track list item per album. Each item owns
// its own Tracks slice; albums without tracks are skipped.
func pinnedAlbumItems(albums []api.Album) []*playlist.Item {
	items := make([]*playlist.Item, 0, len(albums))
	for _, album := range albums {
		var tracks []api.Track
		for _, volume := range album.Volumes {
			tracks = append(tracks, volume...)
		}
		if len(tracks) == 0 {
			continue
		}
		items = append(items, &playlist.Item{
			Name:    album.Title,
			Kind:    playlist.ALBUMS,
			Active:  true,
			Subitem: true,
			Tracks:  tracks,
		})
	}
	return items
}

func (m *Model) loadUserPlaylists(wg *sync.WaitGroup, block *menuBlock) {
	defer wg.Done()

	if m.client == nil {
		return
	}

	playlists, err := m.client.ListPlaylists()
	if err != nil {
		block.err = err
		return
	}

	playlistTracks := make([][]api.Track, len(playlists))
	playlistErrors := make([]error, len(playlists))
	var innerWg sync.WaitGroup
	for i, pl := range playlists {
		innerWg.Add(1)
		go func(i int, pl api.Playlist) {
			defer innerWg.Done()
			tracks, terr := m.client.PlaylistTracks(pl.Kind, pl.Owner.Uid, false)
			if terr != nil {
				log.Print(log.LVL_ERROR, "failed to obtain user playlist [%s] tracks: %s", pl.Title, terr)
				playlistErrors[i] = terr
				return
			}
			playlistTracks[i] = tracks
		}(i, pl)
	}
	innerWg.Wait()

	if len(playlists) > 0 {
		block.items = append(block.items, playlist.ItemEmpty())
		block.items = append(block.items, playlist.ItemCategory("playlists:"))

		for i, pl := range playlists {
			// Only a failed request is an error. A playlist that returned no
			// tracks is simply empty: list it inactive, like empty likes.
			if playlistErrors[i] != nil {
				m.tracker.ShowError("playlist tracks")
				continue
			}
			tracks := playlistTracks[i]
			block.items = append(block.items, &playlist.Item{
				Name:     pl.Title,
				Kind:     pl.Kind,
				Revision: pl.Revision,
				Active:   len(tracks) > 0,
				Subitem:  true,
				Tracks:   tracks,
			})
		}
	}
}
