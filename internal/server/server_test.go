package server

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/asteroid"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/dataset"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/fireball"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/meteorite"
)

// sample follows the real dataset, except Nowhere, which has every fault, and
// the odd grams of Utrecht, which show that totals are rounded.
const sample = `name,id,name_type,class,mass,fall,year,lat,long,geolocation
Hoba,11890,Valid,"Iron, IVB",60000000,Found,1920,-19.58333,17.91667,x
Utrecht,24135,Valid,L6,9700.4,Fell,1843,52.11667,5.18333,x
Uden,24103,Valid,LL7,710,Fell,1840,51.65,5.61667,x
Nowhere,9001,Valid,L5,NA,Found,2101,0,0,x
`

type fakeMeteorites struct {
	stale bool
	err   error
}

func (f fakeMeteorites) Load(context.Context) (*dataset.Dataset, error) {
	if f.err != nil {
		return nil, f.err
	}
	items, err := meteorite.ParseCSV(strings.NewReader(sample), 2026)
	if err != nil {
		return nil, err
	}
	return &dataset.Dataset{Catalog: meteorite.NewCatalog(items), Info: dataset.Info{Source: "test data", Stale: f.stale}}, nil
}

type fakeFireballs struct {
	got fireball.Query
	err error
}

func (f *fakeFireballs) Search(_ context.Context, q fireball.Query) ([]fireball.Fireball, error) {
	f.got = q
	kt, lat, lon := 441.0, 54.8, 61.1
	return []fireball.Fireball{{Date: "2013-02-15 03:20:26", ImpactKt: &kt, Lat: &lat, Lon: &lon}}, f.err
}

type fakeAsteroids struct{ err error }

func (f fakeAsteroids) Approaches(_ context.Context, q asteroid.ApproachQuery) ([]asteroid.Approach, int, error) {
	size, h := 0.34, 19.09
	return []asteroid.Approach{
		{Name: "99942 Apophis (2004 MN4)", Date: "2029-Apr-13 21:46", DistanceKm: 38011.4, DistanceLunar: 0.0989, SpeedKms: 7.42, Magnitude: &h, DiameterKm: &size},
		{Name: "(2026 YW2)", Date: q.DateFrom, DistanceKm: 6e6, DistanceLunar: 15.6, SpeedKms: 14},
	}, 3, f.err
}

func (f fakeAsteroids) Risks(context.Context, asteroid.RiskQuery) ([]asteroid.Risk, int, error) {
	size := 1.3
	return []asteroid.Risk{{Name: "29075 (1950 DA)", Probability: 3.307e-4, Palermo: -0.99, Years: "2880-2880", Dates: 1, DiameterKm: &size}}, 7, f.err
}

// connect starts the server and a real MCP client in memory.
func connect(t *testing.T, m Meteorites, f Fireballs) *mcp.ClientSession {
	t.Helper()
	return connectAll(t, Sources{Meteorites: m, Fireballs: f, Asteroids: fakeAsteroids{}})
}

func connectAll(t *testing.T, s Sources) *mcp.ClientSession {
	t.Helper()
	clientSide, serverSide := mcp.NewInMemoryTransports()
	ss, err := New("test", s).Connect(t.Context(), serverSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cs.Close()
		_ = ss.Wait()
	})
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) (text string, isError bool) {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Content) != 1 {
		t.Fatalf("got %d content items, want 1", len(res.Content))
	}
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

func TestToolsAreDescribedAndReadOnly(t *testing.T) {
	cs := connect(t, fakeMeteorites{}, &fakeFireballs{})
	res, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tool := range res.Tools {
		got = append(got, tool.Name)
		if tool.Description == "" || tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s needs a description and the read-only hint", tool.Name)
		}
		if !strings.Contains(cs.InitializeResult().Instructions, tool.Name) {
			t.Errorf("the instructions do not mention %s", tool.Name)
		}
	}
	if want := "asteroid_approaches fireball_search impact_risk meteorite_get meteorite_search meteorite_stats"; strings.Join(got, " ") != want {
		t.Errorf("tools = %v, want %s", got, want)
	}
}

func TestToolsAnswerInText(t *testing.T) {
	cs := connect(t, fakeMeteorites{}, &fakeFireballs{})
	for name, tt := range map[string]struct {
		tool string
		args map[string]any
		want string
	}{
		"search": {"meteorite_search", map[string]any{"sort": "mass", "desc": true, "limit": 2},
			`4 meteorites match, showing 1-2
id | name | class | mass | fall and year | lat, lon
11890 | Hoba | Iron, IVB | 60 t | found 1920 | -19.58333, 17.91667
24135 | Utrecht | L6 | 9.7004 kg | fell 1843 | 52.11667, 5.18333
more: repeat with offset=2
source: test data`},
		"search, unknown values": {"meteorite_search", map[string]any{"name": "nowhere"},
			`1 meteorites match, showing 1-1
id | name | class | mass | fall and year | lat, lon
9001 | Nowhere | L5 | ? | found ? | ?
source: test data`},
		"search, no match": {"meteorite_search", map[string]any{"name": "atlantis"},
			"0 meteorites match\nsource: test data"},
		"search near a place": {"meteorite_search", map[string]any{"lat": 52.09, "lon": 5.12},
			`2 meteorites match, showing 1-2
id | name | class | mass | fall and year | lat, lon
24135 | Utrecht | L6 | 9.7004 kg | fell 1843 | 52.11667, 5.18333 | 5.2 km
24103 | Uden | LL7 | 710 g | fell 1840 | 51.65, 5.61667 | 59.6 km
source: test data`},
		"get by id": {"meteorite_get", map[string]any{"id": 24103},
			`Uden (id 24103)
class: LL7
mass: 710 g
fall: Fell
year: 1840
position: 51.65, 5.61667
name type: Valid
source: test data`},
		"get by name, with notes": {"meteorite_get", map[string]any{"name": "nowhere"},
			`Nowhere (id 9001)
class: L5
mass: ?
fall: Found
year: ?
position: ?
name type: Valid
note: year 2101 is in the future, treated as unknown
note: position (0, 0) is a placeholder, treated as unknown
source: test data`},
		"stats": {"meteorite_stats", map[string]any{"group_by": "century", "limit": 1},
			`century | count | total mass | largest
total | 4 | 60.01041 t | Hoba (60 t)
1800s | 2 | 10.41 kg | Utrecht (9.7004 kg)
2 more groups: repeat with a higher limit
source: test data`},
		"fireballs": {"fireball_search", map[string]any{},
			`1 fireballs
date (UTC) | impact energy kt | lat, lon | altitude km | speed km/s
2013-02-15 03:20:26 | 441 | 54.8, 61.1 | ? | ?
source: NASA/JPL CNEOS Fireball Data API`},
		"approaches": {"asteroid_approaches", map[string]any{"date_from": "2026-12-29"},
			`3 passages, showing 2; raise limit or narrow the dates for the rest
name | closest (TDB) | distance km | distances to the Moon | speed km/s | diameter | magnitude H
99942 Apophis (2004 MN4) | 2029-Apr-13 21:46 | 38011 | 0.10 | 7.4 | 340 m | 19.09
(2026 YW2) | 2026-12-29 | 6000000 | 15.60 | 14.0 | ? | ?
source: NASA/JPL SBDB Close Approach Data API`},
		"risk": {"impact_risk", map[string]any{},
			`7 objects, showing 1 with the highest risk
name | chance of impact | years | diameter | Palermo scale | Torino scale
29075 (1950 DA) | 1 in 3024 | 2880-2880 | 1.3 km | -0.99 | ?
Palermo below -2 needs no attention, 0 equals the normal background risk. Torino runs from 0 (no hazard) to 10.
source: NASA/JPL Sentry API`},
	} {
		t.Run(name, func(t *testing.T) {
			got, isError := call(t, cs, tt.tool, tt.args)
			if isError || got != tt.want {
				t.Errorf("error %v, got:\n%s\nwant:\n%s", isError, got, tt.want)
			}
		})
	}
}

func TestToolsAnswerInJSON(t *testing.T) {
	cs := connect(t, fakeMeteorites{}, &fakeFireballs{})
	for tool, tt := range map[string]struct {
		args map[string]any
		keys []string
	}{
		"meteorite_search":    {map[string]any{"limit": 1}, []string{"total", "offset", "next_offset", "hits", "dataset"}},
		"meteorite_get":       {map[string]any{"id": 9001}, []string{"id", "name", "mass_g", "notes", "dataset"}},
		"meteorite_stats":     {map[string]any{}, []string{"group_by", "total", "groups", "other_groups", "dataset"}},
		"fireball_search":     {map[string]any{}, []string{"fireballs"}},
		"asteroid_approaches": {map[string]any{}, []string{"total", "approaches"}},
		"impact_risk":         {map[string]any{}, []string{"total", "risks"}},
	} {
		t.Run(tool, func(t *testing.T) {
			tt.args["format"] = "JSON"
			text, isError := call(t, cs, tool, tt.args)
			var got map[string]any
			if err := json.Unmarshal([]byte(text), &got); err != nil || isError {
				t.Fatalf("error %v, %v in %s", isError, err, text)
			}
			for _, k := range tt.keys {
				if _, ok := got[k]; !ok {
					t.Errorf("key %s is missing in %s", k, text)
				}
			}
		})
	}
}

func TestToolsExplainBadInput(t *testing.T) {
	cs := connect(t, fakeMeteorites{}, &fakeFireballs{})
	for name, tt := range map[string]struct {
		tool string
		args map[string]any
		want string
	}{
		"lat without lon":    {"meteorite_search", map[string]any{"lat": 1}, "belong together"},
		"radius without lat": {"meteorite_search", map[string]any{"radius_km": 5}, "needs lat and lon"},
		"zero radius":        {"meteorite_search", map[string]any{"lat": 1, "lon": 1, "radius_km": 0}, "larger than 0"},
		"sort":               {"meteorite_search", map[string]any{"sort": "colour"}, "sort must be"},
		"format":             {"meteorite_search", map[string]any{"format": "xml"}, "format must be"},
		"no id and no name":  {"meteorite_get", map[string]any{}, "either id or name"},
		"id and name":        {"meteorite_get", map[string]any{"id": 1, "name": "x"}, "either id or name"},
		"unknown id":         {"meteorite_get", map[string]any{"id": 5}, "no such meteorite"},
		"group":              {"meteorite_stats", map[string]any{"group_by": "colour"}, "group_by must be"},
		"unknown argument":   {"meteorite_search", map[string]any{"colour": "red"}, "colour"},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tt.tool, Arguments: tt.args})
			var got string
			switch {
			case err != nil:
				got = err.Error()
			case res.IsError:
				got = res.Content[0].(*mcp.TextContent).Text
			}
			if !strings.Contains(got, tt.want) {
				t.Errorf("error = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestToolsReportUnavailableSources(t *testing.T) {
	down := errors.New("the source is down")
	cs := connectAll(t, Sources{fakeMeteorites{err: down}, &fakeFireballs{err: down}, fakeAsteroids{err: down}})
	for tool, args := range map[string]map[string]any{
		"meteorite_search": {}, "meteorite_get": {"id": 1}, "meteorite_stats": {}, "fireball_search": {},
		"asteroid_approaches": {}, "impact_risk": {},
	} {
		if text, isError := call(t, cs, tool, args); !isError || !strings.Contains(text, down.Error()) {
			t.Errorf("%s: error %v, %q", tool, isError, text)
		}
	}
}

func TestStaleDataIsMentioned(t *testing.T) {
	cs := connect(t, fakeMeteorites{stale: true}, &fakeFireballs{})
	if text, _ := call(t, cs, "meteorite_get", map[string]any{"name": "Hoba"}); !strings.Contains(text, "cached copy") {
		t.Errorf("no warning in %q", text)
	}
}

func TestFireballFiltersArePassedOn(t *testing.T) {
	f := &fakeFireballs{}
	cs := connect(t, fakeMeteorites{}, f)
	call(t, cs, "fireball_search", map[string]any{
		"date_from": "2013-01-01", "date_to": "2013-12-31", "min_impact_kt": 1.5, "require_location": true, "sort": "Energy", "limit": 3,
	})
	want := fireball.Query{DateFrom: "2013-01-01", DateTo: "2013-12-31", MinImpactKt: 1.5, RequireLocation: true, Sort: "energy", Limit: 3}
	if f.got != want {
		t.Errorf("got %+v, want %+v", f.got, want)
	}
}
