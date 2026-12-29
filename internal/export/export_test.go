package export

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/meteorite"
)

func sample() []*meteorite.Meteorite {
	mass, year, lat, lon := 9700.5, 1843, 52.1, 5.2
	return []*meteorite.Meteorite{
		{ID: 1, Name: "Utrecht", NameType: "Valid", Class: "L6", MassG: &mass, Fall: meteorite.Fell, Year: &year, Lat: &lat, Lon: &lon},
		{ID: 2, Name: "No, where", Class: "L5", Fall: meteorite.Found, Notes: []string{"a", "b"}},
	}
}

func TestWrite(t *testing.T) {
	for format, want := range map[string]string{
		"jsonl": `{"id":1,"name":"Utrecht","name_type":"Valid","class":"L6","mass_g":9700.5,"fall":"Fell","year":1843,"lat":52.1,"lon":5.2}
{"id":2,"name":"No, where","name_type":"","class":"L5","mass_g":null,"fall":"Found","year":null,"lat":null,"lon":null,"notes":["a","b"]}
`,
		"csv": `id,name,name_type,class,mass_g,fall,year,lat,lon,notes
1,Utrecht,Valid,L6,9700.5,Fell,1843,52.1,5.2,
2,"No, where",,L5,,Found,,,,a; b
`,
	} {
		var out bytes.Buffer
		if err := Write(&out, format, slices.Values(sample())); err != nil || out.String() != want {
			t.Errorf("%s: %v, got\n%s", format, err, out.String())
		}
	}
}

func TestGeoJSON(t *testing.T) {
	for _, items := range [][]*meteorite.Meteorite{nil, sample()} {
		var out bytes.Buffer
		if err := Write(&out, "geojson", slices.Values(items)); err != nil {
			t.Fatal(err)
		}
		var got struct {
			Type     string
			Features []struct {
				ID       int
				Geometry *struct {
					Type        string
					Coordinates []float64
				}
				Properties struct{ Name string }
			}
		}
		if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Type != "FeatureCollection" || len(got.Features) != len(items) {
			t.Fatalf("%v in %s", err, out.String())
		}
		if len(items) == 0 {
			continue
		}
		if g := got.Features[0].Geometry; g == nil || g.Type != "Point" || !slices.Equal(g.Coordinates, []float64{5.2, 52.1}) {
			t.Errorf("geometry = %+v, want longitude before latitude", g)
		}
		if f := got.Features[1]; f.Geometry != nil || f.Properties.Name != "No, where" {
			t.Errorf("a meteorite without a position = %+v", f)
		}
	}
}

// failing breaks after n bytes.
type failing struct{ n int }

func (f *failing) Write(p []byte) (int, error) {
	if f.n -= len(p); f.n < 0 {
		return 0, errors.New("disk full")
	}
	return len(p), nil
}

func TestWriteReportsFailures(t *testing.T) {
	for format := range writers {
		for _, n := range []int{0, 60} {
			if err := Write(&failing{n}, format, slices.Values(sample())); err == nil {
				t.Errorf("%s after %d bytes: no error", format, n)
			}
		}
	}
	if err := Write(&bytes.Buffer{}, "xml", slices.Values(sample())); err == nil || !strings.Contains(err.Error(), Formats) {
		t.Errorf("xml: %v", err)
	}
}
