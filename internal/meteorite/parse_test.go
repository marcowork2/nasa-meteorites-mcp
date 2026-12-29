package meteorite

import (
	"errors"
	"strings"
	"testing"
)

const (
	mirrorHeader = "name,id,name_type,class,mass,fall,year,lat,long,geolocation\n"
	nasaHeader   = "name,id,nametype,recclass,mass (g),fall,year,reclat,reclong,GeoLocation\n"
	maxYear      = 2026
)

func parseOne(t *testing.T, csv string) Meteorite {
	t.Helper()
	items, err := ParseCSV(strings.NewReader(csv), maxYear)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d meteorites, want 1", len(items))
	}
	return items[0]
}

func TestParseCSVReadsBothPublishedLayouts(t *testing.T) {
	const tail = `,Fell,%s,50.775,6.08333,"(50.775, 6.08333)"`
	for name, csv := range map[string]string{
		"mirror":            mirrorHeader + "Aachen,1,Valid,L5,21" + strings.Replace(tail, "%s", "1880", 1),
		"NASA":              nasaHeader + "Aachen,1,Valid,L5,21" + strings.Replace(tail, "%s", "1880", 1),
		"NASA, US date":     nasaHeader + "Aachen,1,Valid,L5,21" + strings.Replace(tail, "%s", "01/01/1880 12:00:00 AM", 1),
		"NASA, ISO date":    nasaHeader + "Aachen,1,Valid,L5,21" + strings.Replace(tail, "%s", "1880-01-01T00:00:00.000", 1),
		"byte order mark":   "\ufeff" + mirrorHeader + "Aachen,1,Valid,L5,21" + strings.Replace(tail, "%s", "1880", 1),
		"spaces around it":  mirrorHeader + " Aachen , 1 ,Valid, L5 , 21 " + strings.Replace(tail, "%s", " 1880 ", 1),
		"Windows line ends": strings.ReplaceAll(mirrorHeader+"Aachen,1,Valid,L5,21"+strings.Replace(tail, "%s", "1880", 1)+"\n", "\n", "\r\n"),
	} {
		t.Run(name, func(t *testing.T) {
			m := parseOne(t, csv)
			if m.ID != 1 || m.Name != "Aachen" || m.Class != "L5" || m.Fall != Fell || m.NameType != "Valid" {
				t.Errorf("wrong text fields: %+v", m)
			}
			if m.MassG == nil || *m.MassG != 21 || m.Year == nil || *m.Year != 1880 {
				t.Errorf("wrong mass or year: %+v", m)
			}
			if !m.HasLocation() || *m.Lat != 50.775 || *m.Lon != 6.08333 {
				t.Errorf("wrong position: %+v", m)
			}
			if len(m.Notes) != 0 {
				t.Errorf("unexpected notes: %v", m.Notes)
			}
		})
	}
}

func TestParseCSVTurnsBadValuesIntoUnknown(t *testing.T) {
	tests := map[string]struct {
		row      string
		wantNote string
		dropped  func(Meteorite) bool
	}{
		"missing values": {"X,1,Valid,L5,NA,Found,NA,NA,NA,NA", "",
			func(m Meteorite) bool { return m.MassG == nil && m.Year == nil && !m.HasLocation() }},
		"empty values": {"X,1,Valid,L5,,Found,,,,", "",
			func(m Meteorite) bool { return m.MassG == nil && m.Year == nil && !m.HasLocation() }},
		"zero mass": {"X,1,Valid,L5,0,Found,1990,1,1,x", "mass of 0 g",
			func(m Meteorite) bool { return m.MassG == nil && m.HasLocation() }},
		"future year": {"Northwest Africa 7701,57150,Valid,CK6,55,Found,2101,1,1,x", "year 2101",
			func(m Meteorite) bool { return m.Year == nil && m.MassG != nil }},
		"placeholder position": {"X,1,Valid,L5,5,Found,1990,0,0,x", "placeholder",
			func(m Meteorite) bool { return !m.HasLocation() }},
		"position on Mars": {"Meridiani Planum,32789,Valid,\"Iron, IAB complex\",NA,Found,2005,-1.94617,354.47333,x", "not on Earth",
			func(m Meteorite) bool { return !m.HasLocation() }},
		"half a position": {"X,1,Valid,L5,5,Found,1990,12.5,NA,x", "",
			func(m Meteorite) bool { return m.Lat == nil && m.Lon == nil }},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			m := parseOne(t, mirrorHeader+tt.row)
			if !tt.dropped(m) {
				t.Errorf("wrong values: %+v", m)
			}
			notes := strings.Join(m.Notes, "; ")
			if tt.wantNote == "" && notes != "" || !strings.Contains(notes, tt.wantNote) {
				t.Errorf("notes = %q, want %q", notes, tt.wantNote)
			}
		})
	}
}

func TestParseCSVKeepsTheEquatorAndTheCurrentYear(t *testing.T) {
	m := parseOne(t, mirrorHeader+"X,1,Valid,L5,5,Found,2026,0,32.5,x")
	if !m.HasLocation() || m.Year == nil {
		t.Errorf("a valid value was dropped: %+v", m)
	}
}

func TestParseCSVRejectsOtherInput(t *testing.T) {
	for name, csv := range map[string]string{
		"nothing":         "",
		"an error page":   "<!DOCTYPE html>\n<html></html>",
		"no rows":         mirrorHeader,
		"missing column":  "name,id\nX,1",
		"bad id":          mirrorHeader + "X,one,Valid,L5,5,Found,1990,1,1,x",
		"bad mass":        mirrorHeader + "X,1,Valid,L5,heavy,Found,1990,1,1,x",
		"infinite mass":   mirrorHeader + "X,1,Valid,L5,Inf,Found,1990,1,1,x",
		"bad year":        mirrorHeader + "X,1,Valid,L5,5,Found,long ago,1,1,x",
		"bad latitude":    mirrorHeader + "X,1,Valid,L5,5,Found,1990,north,1,x",
		"bad longitude":   mirrorHeader + "X,1,Valid,L5,5,Found,1990,1,west,x",
		"bad fall":        mirrorHeader + "X,1,Valid,L5,5,Bought,1990,1,1,x",
		"short row":       mirrorHeader + "X,1,Valid",
		"duplicate id":    mirrorHeader + "X,1,Valid,L5,5,Found,1990,1,1,x\nY,1,Valid,L5,5,Found,1990,1,1,x",
		"half a download": mirrorHeader + "X,1,Valid,L5,5,Found,1990,1,1,\"(1.0",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseCSV(strings.NewReader(csv), maxYear); !errors.Is(err, ErrFormat) {
				t.Errorf("err = %v, want ErrFormat", err)
			}
		})
	}
}

// FuzzParseCSV checks that no input can crash the parser or pass a value that
// the rest of the program relies on being absent.
func FuzzParseCSV(f *testing.F) {
	f.Add(mirrorHeader + "Aachen,1,Valid,L5,21,Fell,1880,50.775,6.08333,x")
	f.Add(nasaHeader + "X,2,Relict,Iron,0,Found,01/01/2101 12:00:00 AM,0,0,x")
	f.Add(mirrorHeader + "X,3,Valid,L5,NaN,Found,-5,91,-181,x")
	f.Fuzz(func(t *testing.T, csv string) {
		items, err := ParseCSV(strings.NewReader(csv), maxYear)
		if err != nil {
			if !errors.Is(err, ErrFormat) {
				t.Fatalf("unexpected kind of error: %v", err)
			}
			return
		}
		for _, m := range items {
			if m.MassG != nil && !(*m.MassG > 0) {
				t.Errorf("mass %v", *m.MassG)
			}
			if m.Year != nil && *m.Year > maxYear {
				t.Errorf("year %d", *m.Year)
			}
			if (m.Lat == nil) != (m.Lon == nil) {
				t.Error("half a position")
			}
			if m.HasLocation() && (*m.Lat < -90 || *m.Lat > 90 || *m.Lon < -180 || *m.Lon > 180) {
				t.Errorf("position %v, %v", *m.Lat, *m.Lon)
			}
		}
	})
}
