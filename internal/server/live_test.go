//go:build live

package server

import (
	"strings"
	"testing"
	"time"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/dataset"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/fetch"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/fireball"
)

// TestLive runs the tools against the real sources. It is not part of the
// normal tests: run it with "make test-live".
func TestLive(t *testing.T) {
	client := fetch.New("nasa-meteorites-mcp/live-test")
	store := &dataset.Store{Sources: dataset.DefaultSources, Getter: client, Now: time.Now}
	cs := connect(t, store, &fireball.Client{Getter: client, BaseURL: fireball.DefaultURL})

	ds, err := store.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if ds.Len() < 45_000 {
		t.Errorf("only %d meteorites", ds.Len())
	}
	t.Logf("%d meteorites from %s", ds.Len(), ds.Info.Source)

	for _, tt := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"meteorite_search", map[string]any{"sort": "mass", "desc": true, "limit": 1}, "Hoba"},
		{"meteorite_search", map[string]any{"lat": 52.09, "lon": 5.12, "radius_km": 25}, "Utrecht"},
		{"meteorite_get", map[string]any{"name": "Meridiani Planum"}, "not on Earth"},
		{"meteorite_stats", map[string]any{"group_by": "fall"}, "Fell | 1"},
		{"fireball_search", map[string]any{"date_from": "2013-02-15", "date_to": "2013-02-16"}, "54.8, 61.1"},
		{"fireball_search", map[string]any{"sort": "energy", "limit": 1}, "2013-02-15"},
	} {
		if text, isError := call(t, cs, tt.tool, tt.args); isError || !strings.Contains(text, tt.want) {
			t.Errorf("%s %v: error %v, want %q in:\n%s", tt.tool, tt.args, isError, tt.want, text)
		}
	}
}
