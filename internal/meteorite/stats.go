package meteorite

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Group is one row of the statistics.
type Group struct {
	Key         string  `json:"key"`
	Count       int     `json:"count"`
	TotalMassG  float64 `json:"total_mass_g"`
	LargestName string  `json:"largest_name,omitempty"`
	LargestG    float64 `json:"largest_g,omitempty"`
}

// Stats summarises a selection of the catalog.
type Stats struct {
	GroupBy string  `json:"group_by"`
	Total   Group   `json:"total"`
	Groups  []Group `json:"groups"`
	// OtherGroups counts the groups that did not fit in the limit.
	OtherGroups int `json:"other_groups"`
}

const unknownKey = "unknown"

func groupKey(by string) (func(*Meteorite) string, error) {
	period := func(size int, suffix string) func(*Meteorite) string {
		return func(m *Meteorite) string {
			if m.Year == nil {
				return unknownKey
			}
			return strconv.Itoa(*m.Year/size*size) + suffix
		}
	}
	switch by {
	case "class":
		return func(m *Meteorite) string { return m.Class }, nil
	case "fall":
		return func(m *Meteorite) string { return string(m.Fall) }, nil
	case "year":
		return period(1, ""), nil
	case "decade":
		return period(10, "s"), nil
	case "century":
		return period(100, "s"), nil
	}
	return nil, fmt.Errorf("%w: group_by must be class, fall, year, decade or century, not %q", ErrQuery, by)
}

func (g *Group) add(m *Meteorite) {
	g.Count++
	if m.MassG == nil {
		return
	}
	g.TotalMassG += *m.MassG
	if *m.MassG > g.LargestG {
		g.LargestG, g.LargestName = *m.MassG, m.Name
	}
}

// Stats groups the meteorites that match q, the largest group first. It uses
// the filters and the limit of q, not its sort order or offset.
func (c *Catalog) Stats(q Query, by string) (*Stats, error) {
	by = strings.ToLower(cmp.Or(by, "class"))
	key, err := groupKey(by)
	if err != nil {
		return nil, err
	}
	if err := q.normalise(); err != nil {
		return nil, err
	}

	s := &Stats{GroupBy: by, Total: Group{Key: "total"}, Groups: []Group{}}
	index := make(map[string]int)
	for i := range c.items {
		m := &c.items[i]
		if !q.matches(m) {
			continue
		}
		s.Total.add(m)
		k := key(m)
		pos, ok := index[k]
		if !ok {
			pos = len(s.Groups)
			index[k] = pos
			s.Groups = append(s.Groups, Group{Key: k})
		}
		s.Groups[pos].add(m)
	}
	slices.SortFunc(s.Groups, func(a, b Group) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Key, b.Key))
	})
	if len(s.Groups) > q.Limit {
		s.OtherGroups = len(s.Groups) - q.Limit
		s.Groups = s.Groups[:q.Limit]
	}
	return s, nil
}
