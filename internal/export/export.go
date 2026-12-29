// Package export writes meteorites as JSON lines, GeoJSON or CSV.
package export

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"iter"
	"strconv"
	"strings"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/meteorite"
)

// writers has one function per format.
var writers = map[string]func(io.Writer, iter.Seq[*meteorite.Meteorite]) error{
	"jsonl": jsonLines, "geojson": geoJSON, "csv": commaSeparated,
}

// Formats names the formats, for messages.
const Formats = "jsonl, geojson or csv"

// Write writes all meteorites to w in the given format.
func Write(w io.Writer, format string, all iter.Seq[*meteorite.Meteorite]) error {
	write, ok := writers[format]
	if !ok {
		return fmt.Errorf("format must be %s, not %q", Formats, format)
	}
	return write(w, all)
}

func jsonLines(w io.Writer, all iter.Seq[*meteorite.Meteorite]) error {
	enc := json.NewEncoder(w)
	for m := range all {
		if err := enc.Encode(m); err != nil {
			return err
		}
	}
	return nil
}

type point struct {
	Type        string     `json:"type"`
	Coordinates [2]float64 `json:"coordinates"` // longitude first, see RFC 7946
}

type feature struct {
	Type string `json:"type"`
	ID   int    `json:"id"`
	// Geometry is null for a meteorite without a usable position. RFC 7946
	// calls that an unlocated feature, so no meteorite is left out.
	Geometry   *point               `json:"geometry"`
	Properties *meteorite.Meteorite `json:"properties"`
}

// geoJSON writes one feature per line, so that the file is easy to compare and
// never has to fit in memory.
func geoJSON(w io.Writer, all iter.Seq[*meteorite.Meteorite]) error {
	if _, err := io.WriteString(w, `{"type":"FeatureCollection","features":[`); err != nil {
		return err
	}
	separator := "\n"
	for m := range all {
		f := feature{Type: "Feature", ID: m.ID, Properties: m}
		if m.HasLocation() {
			f.Geometry = &point{Type: "Point", Coordinates: [2]float64{*m.Lon, *m.Lat}}
		}
		data, err := json.Marshal(f)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "%s%s", separator, data); err != nil {
			return err
		}
		separator = ",\n"
	}
	_, err := io.WriteString(w, "\n]}\n")
	return err
}

func commaSeparated(w io.Writer, all iter.Seq[*meteorite.Meteorite]) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{"id", "name", "name_type", "class", "mass_g", "fall", "year", "lat", "lon", "notes"}); err != nil {
		return err
	}
	for m := range all {
		year := ""
		if m.Year != nil {
			year = strconv.Itoa(*m.Year)
		}
		if err := out.Write([]string{
			strconv.Itoa(m.ID), m.Name, m.NameType, m.Class, decimal(m.MassG), string(m.Fall), year,
			decimal(m.Lat), decimal(m.Lon), strings.Join(m.Notes, "; "),
		}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

func decimal(v *float64) string {
	if v == nil {
		return "" // unknown is empty, never zero
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}
