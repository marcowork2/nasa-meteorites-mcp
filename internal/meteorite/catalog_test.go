package meteorite

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
)

// Real rows, plus Nowhere and Twin A, chosen so that every filter and sort order has something to get
// wrong: ties, unknown values and different kinds of iron.
const sample = mirrorHeader + `Hoba,11890,Valid,"Iron, IVB",60000000,Found,1920,-19.58333,17.91667,x
Cape York,5262,Valid,"Iron, IIIAB",58200000,Found,1818,76.13333,-64.93333,x
Aachen,1,Valid,L5,21,Fell,1880,50.775,6.08333,x
Aarhus,2,Valid,H6,720,Fell,1951,56.18333,10.23333,x
Utrecht,24135,Valid,L6,9700,Fell,1843,52.11667,5.18333,x
Glanerbrug,10923,Valid,L/LL5,670,Fell,1990,52.2,6.86667,x
Uden,24103,Valid,LL7,710,Fell,1840,51.65,5.61667,x
Ellerslie,10020,Valid,L5,10200,Found,1905,-28.9,146.76667,x
Nowhere,9001,Valid,L5,NA,Found,NA,NA,NA,x
Twin A,9002,Valid,H6,720,Found,1951,0,0,x
`

func sampleCatalog(t *testing.T) *Catalog {
	t.Helper()
	items, err := ParseCSV(strings.NewReader(sample), maxYear)
	if err != nil {
		t.Fatal(err)
	}
	return NewCatalog(items)
}

func ptr[T any](v T) *T { return &v }

func names(p *Page) string {
	var out []string
	for _, h := range p.Hits {
		out = append(out, h.Name)
	}
	return strings.Join(out, ", ")
}

func TestSearch(t *testing.T) {
	c := sampleCatalog(t)
	utrecht := &Near{Lat: 52.09, Lon: 5.12, RadiusKm: 200}
	tests := map[string]struct {
		q    Query
		want string
	}{
		"no filter, sorted by name": {Query{}, "Aachen, Aarhus, Cape York, Ellerslie, Glanerbrug, Hoba, Nowhere, Twin A, Uden, Utrecht"},
		"name, any case":            {Query{Name: "AA"}, "Aachen, Aarhus"},
		"class":                     {Query{Class: "iron"}, "Cape York, Hoba"},
		"fall, any case":            {Query{Fall: "fell", Class: "L5"}, "Aachen, Glanerbrug"},
		"found":                     {Query{Fall: "FOUND", Class: "L5"}, "Ellerslie, Nowhere"},
		"years, both ends included": {Query{YearFrom: ptr(1840), YearTo: ptr(1880), Sort: "year"}, "Uden, Utrecht, Aachen"},
		"mass, both ends included":  {Query{MinMassG: ptr(670.0), MaxMassG: ptr(720.0), Sort: "mass"}, "Glanerbrug, Uden, Aarhus, Twin A"},
		"unknown mass comes last":   {Query{Class: "L5", Sort: "mass", Desc: true}, "Ellerslie, Glanerbrug, Aachen, Nowhere"},
		"also when ascending":       {Query{Class: "L5", Sort: "MASS"}, "Aachen, Glanerbrug, Ellerslie, Nowhere"},
		"near, closest first":       {Query{Near: utrecht}, "Utrecht, Uden, Glanerbrug, Aachen"},
		"near, sorted by mass":      {Query{Near: utrecht, Sort: "mass", Desc: true}, "Utrecht, Uden, Glanerbrug, Aachen"},
		"near and a filter":         {Query{Near: utrecht, YearFrom: ptr(1900)}, "Glanerbrug"},
		"nothing":                   {Query{Name: "Atlantis"}, ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			p, err := c.Search(tt.q)
			if err != nil {
				t.Fatal(err)
			}
			if got := names(p); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
			if p.Total != len(p.Hits) || p.NextOffset != nil {
				t.Errorf("total %d, next %v for %d hits", p.Total, p.NextOffset, len(p.Hits))
			}
		})
	}
}

func TestSearchPagesReachEveryMeteoriteOnce(t *testing.T) {
	c := sampleCatalog(t)
	for _, sort := range []string{"name", "mass", "year"} {
		var ids []int
		q := Query{Sort: sort, Limit: 3}
		for {
			p, err := c.Search(q)
			if err != nil {
				t.Fatal(err)
			}
			if p.Total != c.Len() {
				t.Fatalf("total = %d, want %d", p.Total, c.Len())
			}
			for _, h := range p.Hits {
				ids = append(ids, h.ID)
			}
			if p.NextOffset == nil {
				break
			}
			q.Offset = *p.NextOffset
		}
		slices.Sort(ids)
		if len(ids) != c.Len() || len(slices.Compact(ids)) != c.Len() {
			t.Errorf("sort %s: the pages gave %d ids for %d meteorites", sort, len(ids), c.Len())
		}
	}
}

func TestSearchLimits(t *testing.T) {
	items := make([]Meteorite, MaxLimit+10)
	for i := range items {
		items[i].ID = i
	}
	c := NewCatalog(items)
	for name, tt := range map[string]struct {
		q    Query
		want int
	}{
		"default":         {Query{}, DefaultLimit},
		"capped":          {Query{Limit: math.MaxInt}, MaxLimit},
		"last page":       {Query{Limit: MaxLimit, Offset: MaxLimit}, 10},
		"past the end":    {Query{Offset: len(items)}, 0},
		"enormous offset": {Query{Offset: math.MaxInt}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			p, err := c.Search(tt.q)
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Hits) != tt.want || p.Total != len(items) {
				t.Errorf("%d hits of %d, want %d", len(p.Hits), p.Total, tt.want)
			}
		})
	}
}

func TestSearchRejectsImpossibleQueries(t *testing.T) {
	c := sampleCatalog(t)
	for name, q := range map[string]Query{
		"fall":                {Fall: "bought"},
		"years reversed":      {YearFrom: ptr(2000), YearTo: ptr(1900)},
		"masses reversed":     {MinMassG: ptr(2.0), MaxMassG: ptr(1.0)},
		"latitude":            {Near: &Near{Lat: 91, RadiusKm: 1}},
		"longitude":           {Near: &Near{Lon: -181, RadiusKm: 1}},
		"latitude is NaN":     {Near: &Near{Lat: math.NaN(), RadiusKm: 1}},
		"radius":              {Near: &Near{RadiusKm: 0}},
		"sort":                {Sort: "colour"},
		"distance from where": {Sort: "distance"},
		"limit":               {Limit: -1},
		"offset":              {Offset: -1},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := c.Search(q); !errors.Is(err, ErrQuery) {
				t.Errorf("err = %v, want ErrQuery", err)
			}
		})
	}
}

func TestLookup(t *testing.T) {
	c := sampleCatalog(t)
	if m, ok := c.ByID(11890); !ok || m.Name != "Hoba" {
		t.Errorf("ByID gave %v, %v", m, ok)
	}
	if _, ok := c.ByID(-1); ok {
		t.Error("ByID found an unknown id")
	}
	if m, ok := c.ByName(" cape york "); !ok || m.ID != 5262 {
		t.Errorf("ByName gave %v, %v", m, ok)
	}
	if _, ok := c.ByName("Cape"); ok {
		t.Error("ByName matched a part of a name")
	}
}

func TestAll(t *testing.T) {
	c := sampleCatalog(t)
	n := 0
	for range c.All() {
		n++
	}
	if n != c.Len() {
		t.Errorf("All gave %d, want %d", n, c.Len())
	}
	for m := range c.All() {
		if m.Name != "Hoba" {
			t.Errorf("first is %s, want the order of the dataset", m.Name)
		}
		break
	}
}

func TestDistanceKm(t *testing.T) {
	for name, tt := range map[string]struct {
		lat1, lon1, lat2, lon2, want float64
	}{
		"same place":           {52, 5, 52, 5, 0},
		"Amsterdam to Paris":   {52.3676, 4.9041, 48.8566, 2.3522, 430},
		"across the date line": {0, 179.5, 0, -179.5, 111.2},
		"pole to pole":         {90, 0, -90, 0, 20015},
	} {
		t.Run(name, func(t *testing.T) {
			got := DistanceKm(tt.lat1, tt.lon1, tt.lat2, tt.lon2)
			if math.Abs(got-tt.want) > 1 {
				t.Errorf("got %.1f km, want %.1f", got, tt.want)
			}
		})
	}
}

func TestStats(t *testing.T) {
	c := sampleCatalog(t)

	s, err := c.Stats(Query{}, "Fall")
	if err != nil {
		t.Fatal(err)
	}
	if s.Total.Count != 10 || s.Total.LargestName != "Hoba" {
		t.Errorf("total = %+v", s.Total)
	}
	fell := Group{Key: "Fell", Count: 5, TotalMassG: 21 + 720 + 9700 + 670 + 710, LargestName: "Utrecht", LargestG: 9700}
	if len(s.Groups) != 2 || s.Groups[0] != fell {
		t.Errorf("groups = %+v, want %+v first", s.Groups, fell)
	}

	for by, want := range map[string]string{
		"":        "L5 H6",
		"class":   "L5 H6",
		"year":    "1951 1818",
		"decade":  "1840s 1950s",
		"century": "1900s 1800s",
	} {
		s, err := c.Stats(Query{Limit: 2}, by)
		if err != nil {
			t.Fatal(err)
		}
		got := s.Groups[0].Key + " " + s.Groups[1].Key
		if got != want {
			t.Errorf("by %q: got %s, want %s", by, got, want)
		}
	}
}

func TestStatsCountsWhatItLeavesOut(t *testing.T) {
	c := sampleCatalog(t)
	s, err := c.Stats(Query{Name: "nowhere"}, "decade")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Groups) != 1 || s.Groups[0].Key != "unknown" || s.Groups[0].TotalMassG != 0 {
		t.Errorf("groups = %+v, want one group of unknown years", s.Groups)
	}
	s, err = c.Stats(Query{Limit: 1}, "class")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Groups) != 1 || s.OtherGroups != 6 {
		t.Errorf("%d groups and %d others, want 1 and 6", len(s.Groups), s.OtherGroups)
	}
}

func TestStatsRejectsImpossibleQueries(t *testing.T) {
	c := sampleCatalog(t)
	if _, err := c.Stats(Query{}, "colour"); !errors.Is(err, ErrQuery) {
		t.Errorf("group: err = %v", err)
	}
	if _, err := c.Stats(Query{Fall: "bought"}, "class"); !errors.Is(err, ErrQuery) {
		t.Errorf("filter: err = %v", err)
	}
}

func BenchmarkSearchNear(b *testing.B) {
	items := make([]Meteorite, 45_000)
	for i := range items {
		items[i] = Meteorite{ID: i, Name: "X", Lat: ptr(float64(i%180 - 90)), Lon: ptr(float64(i%360 - 180))}
	}
	c := NewCatalog(items)
	for b.Loop() {
		if _, err := c.Search(Query{Near: &Near{RadiusKm: 1000}}); err != nil {
			b.Fatal(err)
		}
	}
}
