package server

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/asteroid"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/dataset"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/fireball"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/meteorite"
)

// Text output is the default, because it costs an assistant far fewer tokens
// than JSON.

const unknown = "?"

func number[T int | float64](v *T) string {
	if v == nil {
		return unknown
	}
	return strconv.FormatFloat(float64(*v), 'f', -1, 64)
}

func massText(g *float64) string {
	switch {
	case g == nil:
		return unknown
	case *g >= 1e6:
		return strconv.FormatFloat(*g/1e6, 'f', -1, 64) + " t"
	case *g >= 1e3:
		return strconv.FormatFloat(*g/1e3, 'f', -1, 64) + " kg"
	}
	return strconv.FormatFloat(*g, 'f', -1, 64) + " g"
}

func position(lat, lon *float64) string {
	if lat == nil || lon == nil {
		return unknown
	}
	return number(lat) + ", " + number(lon)
}

func line(m *meteorite.Meteorite) string {
	return fmt.Sprintf("%d | %s | %s | %s | %s %s | %s",
		m.ID, m.Name, m.Class, massText(m.MassG), strings.ToLower(string(m.Fall)), number(m.Year), position(m.Lat, m.Lon))
}

func footer(info dataset.Info) string {
	s := "source: " + info.Source
	if info.Stale {
		s += " (cached copy; no source could be reached to refresh it)"
	}
	return s
}

func pageText(p *meteorite.Page, info dataset.Info) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d meteorites match", p.Total)
	if len(p.Hits) > 0 {
		fmt.Fprintf(&b, ", showing %d-%d", p.Offset+1, p.Offset+len(p.Hits))
		b.WriteString("\nid | name | class | mass | fall and year | lat, lon")
	}
	for _, h := range p.Hits {
		b.WriteString("\n" + line(h.Meteorite))
		if h.DistanceKm != nil {
			fmt.Fprintf(&b, " | %.1f km", *h.DistanceKm)
		}
	}
	if p.NextOffset != nil {
		fmt.Fprintf(&b, "\nmore: repeat with offset=%d", *p.NextOffset)
	}
	return b.String() + "\n" + footer(info)
}

func meteoriteText(m *meteorite.Meteorite, info dataset.Info) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (id %d)\nclass: %s\nmass: %s\nfall: %s\nyear: %s\nposition: %s\nname type: %s",
		m.Name, m.ID, m.Class, massText(m.MassG), m.Fall, number(m.Year), position(m.Lat, m.Lon), m.NameType)
	for _, n := range m.Notes {
		b.WriteString("\nnote: " + n)
	}
	return b.String() + "\n" + footer(info)
}

func groupText(g meteorite.Group) string {
	// Whole grams: adding thousands of masses leaves noise behind the comma.
	total := math.Round(g.TotalMassG)
	s := fmt.Sprintf("%s | %d | %s", g.Key, g.Count, massText(&total))
	if g.LargestName != "" {
		s += fmt.Sprintf(" | %s (%s)", g.LargestName, massText(&g.LargestG))
	}
	return s
}

func statsText(s *meteorite.Stats, info dataset.Info) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s | count | total mass | largest\n%s", s.GroupBy, groupText(s.Total))
	for _, g := range s.Groups {
		b.WriteString("\n" + groupText(g))
	}
	if s.OtherGroups > 0 {
		fmt.Fprintf(&b, "\n%d more groups: repeat with a higher limit", s.OtherGroups)
	}
	return b.String() + "\n" + footer(info)
}

func fireballText(list []fireball.Fireball) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d fireballs", len(list))
	if len(list) > 0 {
		b.WriteString("\ndate (UTC) | impact energy kt | lat, lon | altitude km | speed km/s")
	}
	for _, f := range list {
		fmt.Fprintf(&b, "\n%s | %s | %s | %s | %s",
			f.Date, number(f.ImpactKt), position(f.Lat, f.Lon), number(f.AltitudeKm), number(f.VelocityKms))
	}
	b.WriteString("\nsource: NASA/JPL CNEOS Fireball Data API")
	return b.String()
}

func diameter(km *float64) string {
	switch {
	case km == nil:
		return unknown
	case *km < 1:
		return strconv.FormatFloat(math.Round(*km*1000), 'f', -1, 64) + " m"
	}
	return number(km) + " km"
}

func approachText(list []asteroid.Approach, total int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d passages", total)
	if len(list) < total {
		fmt.Fprintf(&b, ", showing %d; raise limit or narrow the dates for the rest", len(list))
	}
	if len(list) > 0 {
		b.WriteString("\nname | closest (TDB) | distance km | distances to the Moon | speed km/s | diameter | magnitude H")
	}
	for _, a := range list {
		fmt.Fprintf(&b, "\n%s | %s | %.0f | %.2f | %.1f | %s | %s",
			a.Name, a.Date, a.DistanceKm, a.DistanceLunar, a.SpeedKms, diameter(a.DiameterKm), number(a.Magnitude))
	}
	b.WriteString("\nsource: NASA/JPL SBDB Close Approach Data API")
	return b.String()
}

func riskText(list []asteroid.Risk, total int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d objects, showing %d with the highest risk", total, len(list))
	if len(list) > 0 {
		b.WriteString("\nname | chance of impact | years | diameter | Palermo scale | Torino scale")
	}
	for _, r := range list {
		fmt.Fprintf(&b, "\n%s | 1 in %.0f | %s | %s | %g | %s",
			r.Name, r.OneIn(), r.Years, diameter(r.DiameterKm), r.Palermo, number(r.Torino))
	}
	b.WriteString("\nPalermo below -2 needs no attention, 0 equals the normal background risk. Torino runs from 0 (no hazard) to 10.")
	b.WriteString("\nsource: NASA/JPL Sentry API")
	return b.String()
}

func jsonText(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}
