package meteorite

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// ErrFormat means that the input is not the meteorite dataset.
var ErrFormat = errors.New("not a meteorite landings CSV")

// columnNames maps each field to the header names that are in use. NASA and
// the public mirror publish the same table under different names.
var columnNames = map[string][]string{
	"id":        {"id"},
	"name":      {"name"},
	"name_type": {"name_type", "nametype"},
	"class":     {"class", "recclass"},
	"mass":      {"mass", "mass (g)"},
	"fall":      {"fall"},
	"year":      {"year"},
	"lat":       {"lat", "reclat"},
	"lon":       {"long", "reclong"},
}

// ParseCSV reads the dataset. Rows after maxYear keep their data, but their
// year is dropped, because a find cannot lie in the future.
func ParseCSV(r io.Reader, maxYear int) ([]Meteorite, error) {
	cr := csv.NewReader(r)
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFormat, err)
	}
	cols, err := findColumns(header)
	if err != nil {
		return nil, err
	}

	var out []Meteorite
	seen := make(map[int]bool)
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrFormat, err)
		}
		line, _ := cr.FieldPos(0)
		m, err := parseRow(func(field string) string {
			return strings.TrimSpace(rec[cols[field]])
		}, maxYear)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		if seen[m.ID] {
			return nil, fmt.Errorf("line %d: %w: duplicate id %d", line, ErrFormat, m.ID)
		}
		seen[m.ID] = true
		out = append(out, m)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no rows", ErrFormat)
	}
	return out, nil
}

func findColumns(header []string) (map[string]int, error) {
	pos := make(map[string]int, len(header))
	for i, h := range header {
		h = strings.TrimPrefix(h, "\ufeff")
		pos[strings.ToLower(strings.TrimSpace(h))] = i
	}
	cols := make(map[string]int, len(columnNames))
	for field, names := range columnNames {
		found := false
		for _, n := range names {
			if i, ok := pos[n]; ok {
				cols[field], found = i, true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("%w: column %q is missing", ErrFormat, field)
		}
	}
	return cols, nil
}

func parseRow(get func(string) string, maxYear int) (Meteorite, error) {
	id, err := strconv.Atoi(get("id"))
	if err != nil {
		return Meteorite{}, fmt.Errorf("%w: id %q", ErrFormat, get("id"))
	}
	m := Meteorite{
		ID:       id,
		Name:     get("name"),
		NameType: get("name_type"),
		Class:    get("class"),
		Fall:     Fall(get("fall")),
	}
	if m.Fall != Fell && m.Fall != Found {
		return Meteorite{}, fmt.Errorf("%w: fall %q", ErrFormat, m.Fall)
	}

	mass, err := optionalFloat(get("mass"))
	if err != nil {
		return Meteorite{}, err
	}
	m.setMass(mass)

	year, err := parseYear(get("year"))
	if err != nil {
		return Meteorite{}, err
	}
	m.setYear(year, maxYear)

	lat, err := optionalFloat(get("lat"))
	if err != nil {
		return Meteorite{}, err
	}
	lon, err := optionalFloat(get("lon"))
	if err != nil {
		return Meteorite{}, err
	}
	m.setLocation(lat, lon)
	return m, nil
}

func (m *Meteorite) setMass(mass *float64) {
	if mass != nil && *mass <= 0 {
		m.Notes = append(m.Notes, "mass of 0 g treated as unknown")
		return
	}
	m.MassG = mass
}

func (m *Meteorite) setYear(year *int, maxYear int) {
	if year != nil && *year > maxYear {
		m.Notes = append(m.Notes, fmt.Sprintf("year %d is in the future, treated as unknown", *year))
		return
	}
	m.Year = year
}

func (m *Meteorite) setLocation(lat, lon *float64) {
	switch {
	case lat == nil || lon == nil:
	case *lat == 0 && *lon == 0:
		// Thousands of finds, mostly from Antarctica, carry this placeholder.
		m.Notes = append(m.Notes, "position (0, 0) is a placeholder, treated as unknown")
	case math.Abs(*lat) > 90 || math.Abs(*lon) > 180:
		// Meridiani Planum was found on Mars and uses Martian coordinates.
		m.Notes = append(m.Notes, fmt.Sprintf("position (%g, %g) is not on Earth, treated as unknown", *lat, *lon))
	default:
		m.Lat, m.Lon = lat, lon
	}
}

func isMissing(s string) bool { return s == "" || strings.EqualFold(s, "NA") }

func optionalFloat(s string) (*float64, error) {
	if isMissing(s) {
		return nil, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, fmt.Errorf("%w: number %q", ErrFormat, s)
	}
	return &v, nil
}

// parseYear reads "1880" as well as the timestamps "01/01/1880 12:00:00 AM"
// and "1880-01-01T00:00:00.000" of older NASA exports.
func parseYear(s string) (*int, error) {
	if isMissing(s) {
		return nil, nil
	}
	text, _, _ := strings.Cut(s, " ")
	if i := strings.LastIndex(text, "/"); i >= 0 {
		text = text[i+1:]
	}
	text, _, _ = strings.Cut(text, "-")
	y, err := strconv.Atoi(text)
	if err != nil {
		return nil, fmt.Errorf("%w: year %q", ErrFormat, s)
	}
	return &y, nil
}
