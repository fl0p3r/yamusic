package api

import "testing"

func TestGetUncensoredTrackURL(t *testing.T) {
	uncensoredMu.Lock()
	uncensoredTracks = map[string]string{
		"88057589": "https://raw.githubusercontent.com/Hazzz895/FckCensorData/refs/heads/main/tracks/88057589",
	}
	uncensoredMu.Unlock()

	if u, ok := GetUncensoredTrackURL("88057589"); !ok || u == "" {
		t.Fatalf("expected uncensored URL for 88057589, got ok=%v url=%q", ok, u)
	}
	if _, ok := GetUncensoredTrackURL("999999999"); ok {
		t.Fatalf("expected missing track to return ok=false")
	}
	if UncensoredCatalogSize() != 1 {
		t.Fatalf("expected catalog size 1, got %d", UncensoredCatalogSize())
	}
}
