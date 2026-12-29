//go:build live

package server

import (
	"strings"
	"testing"
	"time"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/asteroid"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/dataset"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/fetch"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/fireball"
)

// TestLive runs the tools against the real sources. It is not part of the
// normal tests: run it with "make test-live".
func TestLive(t *testing.T) {
	client := fetch.New("nasa-meteorites-mcp/live-test")
	store := &dataset.Store{Sources: dataset.DefaultSources, Getter: client, Now: time.Now}
	cs := connectAll(t, Sources{
		Meteorites: store,
		Fireballs:  &fireball.Client{Getter: client, BaseURL: fireball.DefaultURL},
		Asteroids:  &asteroid.Client{Getter: client, ApproachURL: asteroid.ApproachURL, RiskURL: asteroid.RiskURL, Now: time.Now},
	})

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
		{"asteroid_approaches", map[string]any{"date_from": "2029-04-13", "date_to": "2029-04-13", "max_lunar_distances": 1}, "Apophis"},
		{"impact_risk", map[string]any{"limit": 5}, "1 in "},
		{"impact_risk", map[string]any{"object": "29075"}, "1950 DA"},
	} {
		if text, isError := call(t, cs, tt.tool, tt.args); isError || !strings.Contains(text, tt.want) {
			t.Errorf("%s %v: error %v, want %q in:\n%s", tt.tool, tt.args, isError, tt.want, text)
		}
	}
}
