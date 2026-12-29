package fireball

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/fetch"
)

// chelyabinsk is a real answer of the API, with a second event without a
// position.
const chelyabinsk = `{"signature":{"version":"1.2","source":"NASA/JPL Fireball Data API"},"count":"2",
"fields":["date","energy","impact-e","lat","lat-dir","lon","lon-dir","alt","vel"],
"data":[["2013-02-15 03:20:26","37500","441","54.8","N","61.1","E","23.3","18.6"],
["2026-10-04 03:14:45","5.4","0.18","41.8","S","173.1","W",null,null],
["1994-01-01 00:00:00","2.0","0.07",null,null,null,null,null,null]]}`

type fakeAPI struct {
	body string
	err  error
	url  string
}

func (f *fakeAPI) Get(_ context.Context, url string) ([]byte, error) {
	f.url = url
	return []byte(f.body), f.err
}

func TestSearchReadsTheAnswer(t *testing.T) {
	c := Client{Getter: &fakeAPI{body: chelyabinsk}, BaseURL: "https://x.example/api"}
	list, err := c.Search(t.Context(), Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("got %d fireballs, want 3", len(list))
	}
	first := list[0]
	if first.Date != "2013-02-15 03:20:26" || *first.RadiatedE10J != 37500 || *first.ImpactKt != 441 ||
		*first.Lat != 54.8 || *first.Lon != 61.1 || *first.AltitudeKm != 23.3 || *first.VelocityKms != 18.6 {
		t.Errorf("Chelyabinsk = %+v", first)
	}
	if *list[1].Lat != -41.8 || *list[1].Lon != -173.1 {
		t.Errorf("south and west must be negative: %v, %v", *list[1].Lat, *list[1].Lon)
	}
	if list[1].VelocityKms != nil || list[2].Lat != nil || list[2].Lon != nil {
		t.Error("an unknown value became a number")
	}
}

func TestSearchWithoutResults(t *testing.T) {
	// This is what the API sends: no fields and no data.
	c := Client{Getter: &fakeAPI{body: `{"count":"0","signature":{"version":"1.2","source":"x"}}`}}
	list, err := c.Search(t.Context(), Query{})
	if err != nil || list == nil || len(list) != 0 {
		t.Errorf("got %v, %v, want an empty list", list, err)
	}
}

func TestSearchBuildsTheRequest(t *testing.T) {
	for name, tt := range map[string]struct {
		q    Query
		want string
	}{
		"defaults": {Query{}, "limit=20&sort=-date"},
		"all filters": {Query{DateFrom: "2013-01-01", DateTo: "2013-12-31", MinImpactKt: 0.5, RequireLocation: true, Sort: "energy", Limit: 5},
			"date-max=2013-12-31&date-min=2013-01-01&impact-e-min=0.5&limit=5&req-loc=true&sort=-impact-e"},
		"capped": {Query{Limit: 100000, Sort: "date"}, "limit=200&sort=-date"},
	} {
		t.Run(name, func(t *testing.T) {
			api := &fakeAPI{body: chelyabinsk}
			c := Client{Getter: api, BaseURL: "https://x.example/api"}
			if _, err := c.Search(t.Context(), tt.q); err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(api.url)
			if err != nil || u.RawQuery != tt.want {
				t.Errorf("query = %s, want %s", u.RawQuery, tt.want)
			}
		})
	}
}

func TestSearchRejectsImpossibleQueriesWithoutARequest(t *testing.T) {
	for name, q := range map[string]Query{
		"date":           {DateFrom: "15-02-2013"},
		"impossible day": {DateTo: "2013-02-30"},
		"dates reversed": {DateFrom: "2014-01-01", DateTo: "2013-01-01"},
		"energy":         {MinImpactKt: -1},
		"limit":          {Limit: -1},
		"sort":           {Sort: "colour"},
	} {
		t.Run(name, func(t *testing.T) {
			api := &fakeAPI{}
			c := Client{Getter: api}
			if _, err := c.Search(t.Context(), q); !errors.Is(err, ErrQuery) || api.url != "" {
				t.Errorf("err = %v, request %q", err, api.url)
			}
		})
	}
}

func TestSearchReportsBadAnswers(t *testing.T) {
	const ok = `{"signature":{"version":"1.2"},`
	for name, tt := range map[string]struct {
		api  fakeAPI
		want string
	}{
		"message of the API": {fakeAPI{err: &fetch.StatusError{Code: 400, Body: []byte(`{"message":"invalid positive number"}`)}}, "invalid positive number"},
		"status without one": {fakeAPI{err: &fetch.StatusError{Code: 502, Body: []byte("<html>")}}, "502 Bad Gateway"},
		"offline":            {fakeAPI{err: errors.New("no route")}, "no route"},
		"not JSON":           {fakeAPI{body: "<html>"}, "unreadable JSON"},
		"new version":        {fakeAPI{body: `{"signature":{"version":"2.0"}}`}, `version "2.0"`},
		"uneven row":         {fakeAPI{body: ok + `"fields":["date","energy"],"data":[["2013-02-15 03:20:26"]]}`}, "1 values for 2 fields"},
		"no date":            {fakeAPI{body: ok + `"fields":["energy"],"data":[["1"]]}`}, "date is missing"},
		"not a number":       {fakeAPI{body: ok + `"fields":["date","energy"],"data":[["2013","big"]]}`}, "energy"},
	} {
		t.Run(name, func(t *testing.T) {
			c := Client{Getter: &tt.api}
			if _, err := c.Search(t.Context(), Query{}); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}
