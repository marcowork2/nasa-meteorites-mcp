package meteorite

import (
	"cmp"
	"errors"
	"fmt"
	"iter"
	"math"
	"slices"
	"strings"
)

// Limits of one page of search results.
const (
	DefaultLimit = 25
	MaxLimit     = 500
)

// ErrQuery means that the caller asked for something impossible.
var ErrQuery = errors.New("invalid query")

// Catalog is a read-only set of meteorites. It is safe for concurrent use.
type Catalog struct {
	items []Meteorite
	byID  map[int]*Meteorite
}

// NewCatalog indexes the meteorites. The caller must not change items later.
func NewCatalog(items []Meteorite) *Catalog {
	c := &Catalog{items: items, byID: make(map[int]*Meteorite, len(items))}
	for i := range items {
		c.byID[items[i].ID] = &items[i]
	}
	return c
}

// Len returns the number of meteorites.
func (c *Catalog) Len() int { return len(c.items) }

// All iterates over every meteorite in the order of the dataset.
func (c *Catalog) All() iter.Seq[*Meteorite] {
	return func(yield func(*Meteorite) bool) {
		for i := range c.items {
			if !yield(&c.items[i]) {
				return
			}
		}
	}
}

// ByID returns one meteorite.
func (c *Catalog) ByID(id int) (*Meteorite, bool) {
	m, ok := c.byID[id]
	return m, ok
}

// ByName returns the meteorite with exactly this name, ignoring case.
func (c *Catalog) ByName(name string) (*Meteorite, bool) {
	name = strings.TrimSpace(name)
	for i := range c.items {
		if strings.EqualFold(c.items[i].Name, name) {
			return &c.items[i], true
		}
	}
	return nil, false
}

// Near limits a search to a circle on Earth.
type Near struct {
	Lat, Lon, RadiusKm float64
}

// Query selects, sorts and pages meteorites. Zero values do not filter.
type Query struct {
	Name     string
	Class    string
	Fall     Fall
	YearFrom *int
	YearTo   *int
	MinMassG *float64
	MaxMassG *float64
	Near     *Near
	// Sort is one of name, mass, year or distance. Empty means name, or
	// distance when Near is set.
	Sort   string
	Desc   bool
	Limit  int
	Offset int
}

// Hit is a meteorite in a search result.
type Hit struct {
	*Meteorite
	DistanceKm *float64 `json:"distance_km,omitempty"`
}

// Page is one page of a search result.
type Page struct {
	Total      int   `json:"total"`
	Offset     int   `json:"offset"`
	NextOffset *int  `json:"next_offset,omitempty"`
	Hits       []Hit `json:"hits"`
}

// normalise checks the query and fills in the defaults.
func (q *Query) normalise() error {
	if err := q.checkFilters(); err != nil {
		return err
	}
	if q.Near != nil {
		if err := q.Near.check(); err != nil {
			return err
		}
	}
	if err := q.normaliseSort(); err != nil {
		return err
	}
	if q.Limit < 0 || q.Offset < 0 {
		return fmt.Errorf("%w: limit and offset cannot be negative", ErrQuery)
	}
	if q.Limit == 0 {
		q.Limit = DefaultLimit
	}
	q.Limit = min(q.Limit, MaxLimit)
	return nil
}

func (q *Query) checkFilters() error {
	switch strings.ToLower(string(q.Fall)) {
	case "":
	case "fell":
		q.Fall = Fell
	case "found":
		q.Fall = Found
	default:
		return fmt.Errorf("%w: fall must be Fell or Found, not %q", ErrQuery, q.Fall)
	}
	if q.YearFrom != nil && q.YearTo != nil && *q.YearFrom > *q.YearTo {
		return fmt.Errorf("%w: year_from is after year_to", ErrQuery)
	}
	if q.MinMassG != nil && q.MaxMassG != nil && *q.MinMassG > *q.MaxMassG {
		return fmt.Errorf("%w: min_mass_g is larger than max_mass_g", ErrQuery)
	}
	return nil
}

func (n *Near) check() error {
	// The conditions say what is right, so that NaN is refused as well.
	onEarth := n.Lat >= -90 && n.Lat <= 90 && n.Lon >= -180 && n.Lon <= 180
	if !onEarth {
		return fmt.Errorf("%w: position (%g, %g) is not on Earth", ErrQuery, n.Lat, n.Lon)
	}
	if positive := n.RadiusKm > 0; !positive {
		return fmt.Errorf("%w: radius_km must be larger than 0", ErrQuery)
	}
	return nil
}

func (q *Query) normaliseSort() error {
	q.Sort = strings.ToLower(q.Sort)
	switch q.Sort {
	case "":
		q.Sort = "name"
		if q.Near != nil {
			q.Sort = "distance"
		}
	case "name", "mass", "year":
	case "distance":
		if q.Near == nil {
			return fmt.Errorf("%w: sorting by distance needs a position", ErrQuery)
		}
	default:
		return fmt.Errorf("%w: sort must be name, mass, year or distance, not %q", ErrQuery, q.Sort)
	}
	return nil
}

func (q *Query) matches(m *Meteorite) bool {
	switch {
	case q.Name != "" && !containsFold(m.Name, q.Name),
		q.Class != "" && !containsFold(m.Class, q.Class),
		q.Fall != "" && m.Fall != q.Fall,
		q.YearFrom != nil && (m.Year == nil || *m.Year < *q.YearFrom),
		q.YearTo != nil && (m.Year == nil || *m.Year > *q.YearTo),
		q.MinMassG != nil && (m.MassG == nil || *m.MassG < *q.MinMassG),
		q.MaxMassG != nil && (m.MassG == nil || *m.MassG > *q.MaxMassG):
		return false
	}
	return true
}

// Search returns one page of the meteorites that match q.
func (c *Catalog) Search(q Query) (*Page, error) {
	if err := q.normalise(); err != nil {
		return nil, err
	}
	var hits []Hit
	for i := range c.items {
		m := &c.items[i]
		if !q.matches(m) {
			continue
		}
		h := Hit{Meteorite: m}
		if q.Near != nil {
			if !m.HasLocation() {
				continue
			}
			d := DistanceKm(q.Near.Lat, q.Near.Lon, *m.Lat, *m.Lon)
			if d > q.Near.RadiusKm {
				continue
			}
			h.DistanceKm = &d
		}
		hits = append(hits, h)
	}
	slices.SortFunc(hits, q.compare)

	page := &Page{Total: len(hits), Offset: q.Offset, Hits: []Hit{}}
	if q.Offset >= len(hits) {
		return page, nil
	}
	// Compare by subtraction: offset + limit could overflow.
	end := len(hits)
	if q.Limit < len(hits)-q.Offset {
		end = q.Offset + q.Limit
		page.NextOffset = &end
	}
	page.Hits = hits[q.Offset:end]
	return page, nil
}

// compare orders two hits. Unknown values come last in both directions, and
// the id breaks ties, so paging is stable.
func (q *Query) compare(a, b Hit) int {
	var r int
	switch q.Sort {
	case "mass":
		r = compareOptional(a.MassG, b.MassG, q.Desc)
	case "year":
		r = compareOptional(a.Year, b.Year, q.Desc)
	case "distance":
		r = compareOptional(a.DistanceKm, b.DistanceKm, q.Desc)
	default:
		an, bn := strings.ToLower(a.Name), strings.ToLower(b.Name)
		r = compareOptional(&an, &bn, q.Desc)
	}
	return cmp.Or(r, cmp.Compare(a.ID, b.ID))
}

func compareOptional[T cmp.Ordered](a, b *T, desc bool) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	case desc:
		return cmp.Compare(*b, *a)
	}
	return cmp.Compare(*a, *b)
}

const earthRadiusKm = 6371.0088

// DistanceKm returns the great-circle distance between two positions in
// degrees.
func DistanceKm(lat1, lon1, lat2, lon2 float64) float64 {
	const rad = math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLon := (lon2 - lon1) * rad
	a := math.Pow(math.Sin(dLat/2), 2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Pow(math.Sin(dLon/2), 2)
	return 2 * earthRadiusKm * math.Asin(math.Min(1, math.Sqrt(a)))
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}
