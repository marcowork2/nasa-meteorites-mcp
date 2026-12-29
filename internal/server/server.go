// Package server offers the NASA data as tools of an MCP server.
package server

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/asteroid"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/dataset"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/fireball"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/meteorite"
)

// Name identifies the server to clients.
const Name = "nasa-meteorites-mcp"

const instructions = `NASA data about meteorites, fireballs and asteroids.

- meteorite_search: find meteorites by name, class, year, mass, or distance to a place. Follow "more: offset=" to read every result.
- meteorite_get: one meteorite by id or exact name.
- meteorite_stats: counts and masses per class, fall, year, decade or century.
- fireball_search: recent fireballs from the live NASA/JPL API.
- asteroid_approaches: asteroids and comets that pass the Earth, in the past or the future.
- impact_risk: objects for which NASA cannot rule out an impact yet. Always give the probability; the list exists to be complete, not to warn.

"?" means that the value is unknown. A fireball is a meteor in the air; only what reaches the ground is a meteorite. The meteorite list is a snapshot, so mention its source when recency matters.`

// Meteorites gives access to the dataset.
type Meteorites interface {
	Load(ctx context.Context) (*dataset.Dataset, error)
}

// Fireballs gives access to the live fireball list.
type Fireballs interface {
	Search(ctx context.Context, q fireball.Query) ([]fireball.Fireball, error)
}

// Filter holds the filters that search and statistics share.
type Filter struct {
	Name     string   `json:"name,omitempty" jsonschema:"part of the name, for example Hoba"`
	Class    string   `json:"class,omitempty" jsonschema:"part of the class, for example Iron, L5 or Pallasite"`
	Fall     string   `json:"fall,omitempty" jsonschema:"Fell (seen falling) or Found"`
	YearFrom *int     `json:"year_from,omitempty" jsonschema:"first year"`
	YearTo   *int     `json:"year_to,omitempty" jsonschema:"last year"`
	MinMassG *float64 `json:"min_mass_g,omitempty" jsonschema:"smallest mass in grams"`
	MaxMassG *float64 `json:"max_mass_g,omitempty" jsonschema:"largest mass in grams"`
}

func (f Filter) filterQuery() meteorite.Query {
	return meteorite.Query{
		Name: f.Name, Class: f.Class, Fall: meteorite.Fall(f.Fall),
		YearFrom: f.YearFrom, YearTo: f.YearTo, MinMassG: f.MinMassG, MaxMassG: f.MaxMassG,
	}
}

// SearchInput is the input of meteorite_search.
type SearchInput struct {
	Filter
	Lat      *float64 `json:"lat,omitempty" jsonschema:"latitude of the centre in degrees; needs lon"`
	Lon      *float64 `json:"lon,omitempty" jsonschema:"longitude of the centre in degrees, west is negative; needs lat"`
	RadiusKm *float64 `json:"radius_km,omitempty" jsonschema:"distance to lat and lon in km (default 100)"`
	Sort     string   `json:"sort,omitempty" jsonschema:"name, mass, year or distance (default name, or distance with lat and lon)"`
	Desc     bool     `json:"desc,omitempty" jsonschema:"largest or latest first"`
	Limit    int      `json:"limit,omitempty" jsonschema:"results per page (default 25, max 500)"`
	Offset   int      `json:"offset,omitempty" jsonschema:"results to skip, for the next page"`
	Format   string   `json:"format,omitempty" jsonschema:"text (default) or json"`
}

const defaultRadiusKm = 100

func (in SearchInput) query() (meteorite.Query, error) {
	q := in.filterQuery()
	q.Sort, q.Desc, q.Limit, q.Offset = in.Sort, in.Desc, in.Limit, in.Offset
	if (in.Lat == nil) != (in.Lon == nil) {
		return q, errors.New("lat and lon belong together")
	}
	if in.Lat == nil {
		if in.RadiusKm != nil {
			return q, errors.New("radius_km needs lat and lon")
		}
		return q, nil
	}
	q.Near = &meteorite.Near{Lat: *in.Lat, Lon: *in.Lon, RadiusKm: defaultRadiusKm}
	if in.RadiusKm != nil {
		q.Near.RadiusKm = *in.RadiusKm
	}
	return q, nil
}

// GetInput is the input of meteorite_get.
type GetInput struct {
	ID     *int   `json:"id,omitempty" jsonschema:"the id from meteorite_search"`
	Name   string `json:"name,omitempty" jsonschema:"the exact name, when the id is not known"`
	Format string `json:"format,omitempty" jsonschema:"text (default) or json"`
}

// StatsInput is the input of meteorite_stats.
type StatsInput struct {
	Filter
	GroupBy string `json:"group_by,omitempty" jsonschema:"class (default), fall, year, decade or century"`
	Limit   int    `json:"limit,omitempty" jsonschema:"number of groups (default 25, max 500)"`
	Format  string `json:"format,omitempty" jsonschema:"text (default) or json"`
}

// FireballInput is the input of fireball_search.
type FireballInput struct {
	DateFrom        string  `json:"date_from,omitempty" jsonschema:"first day, YYYY-MM-DD"`
	DateTo          string  `json:"date_to,omitempty" jsonschema:"last day, YYYY-MM-DD"`
	MinImpactKt     float64 `json:"min_impact_kt,omitempty" jsonschema:"smallest impact energy in kilotons of TNT"`
	RequireLocation bool    `json:"require_location,omitempty" jsonschema:"only events with a known position"`
	Sort            string  `json:"sort,omitempty" jsonschema:"date (default, newest first) or energy (largest first)"`
	Limit           int     `json:"limit,omitempty" jsonschema:"number of events (default 20, max 200)"`
	Format          string  `json:"format,omitempty" jsonschema:"text (default) or json"`
}

// ApproachInput is the input of asteroid_approaches.
type ApproachInput struct {
	DateFrom string  `json:"date_from,omitempty" jsonschema:"first day, YYYY-MM-DD (default today)"`
	DateTo   string  `json:"date_to,omitempty" jsonschema:"last day, YYYY-MM-DD (default 60 days after the first)"`
	MaxLunar float64 `json:"max_lunar_distances,omitempty" jsonschema:"largest distance; 1 is the distance to the Moon (default 10, max 100)"`
	Sort     string  `json:"sort,omitempty" jsonschema:"date (default, soonest first) or distance (closest first)"`
	Limit    int     `json:"limit,omitempty" jsonschema:"number of passages (default 20, max 200)"`
	Format   string  `json:"format,omitempty" jsonschema:"text (default) or json"`
}

// RiskInput is the input of impact_risk.
type RiskInput struct {
	Object        string  `json:"object,omitempty" jsonschema:"number or designation of one object, for example 29075 or 2000 SG344"`
	MinDiameterKm float64 `json:"min_diameter_km,omitempty" jsonschema:"smallest estimated diameter in km"`
	Limit         int     `json:"limit,omitempty" jsonschema:"number of objects (default 20, max 200)"`
	Format        string  `json:"format,omitempty" jsonschema:"text (default) or json"`
}

// Asteroids gives access to live data about asteroids.
type Asteroids interface {
	Approaches(ctx context.Context, q asteroid.ApproachQuery) (list []asteroid.Approach, total int, err error)
	Risks(ctx context.Context, q asteroid.RiskQuery) (list []asteroid.Risk, total int, err error)
}

// Sources are the places where the tools get their data.
type Sources struct {
	Meteorites Meteorites
	Fireballs  Fireballs
	Asteroids  Asteroids
}

type handlers struct{ Sources }

// New builds the MCP server.
func New(version string, s Sources) *mcp.Server {
	h := &handlers{s}
	srv := mcp.NewServer(&mcp.Implementation{Name: Name, Version: version},
		&mcp.ServerOptions{Instructions: instructions})

	addTool(srv, "meteorite_search", "Search all known meteorite landings by name, class, year, mass or distance to a place.", h.search)
	addTool(srv, "meteorite_get", "Get one meteorite by id or exact name, with notes about values that were unusable.", h.get)
	addTool(srv, "meteorite_stats", "Count meteorites and add up their mass per class, fall, year, decade or century.", h.stats)
	addTool(srv, "fireball_search", "List fireballs that US government sensors detected, from the live NASA/JPL API.", h.fireball)
	addTool(srv, "asteroid_approaches", "List asteroids and comets that pass close to the Earth, from the live NASA/JPL API.", h.approaches)
	addTool(srv, "impact_risk", "List the objects with the highest impact risk, or look up one object, from the live NASA/JPL Sentry list.", h.risks)
	addPrompts(srv)
	return srv
}

// addTool registers a read-only tool. A handler error becomes a tool error,
// so the assistant can read it and correct its call.
func addTool[In any](srv *mcp.Server, name, description string, run func(context.Context, In) (string, error)) {
	tool := &mcp.Tool{
		Name:        name,
		Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}
	mcp.AddTool(srv, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		text, err := run(ctx, in)
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
	})
}

// render returns v as JSON, or the plain text form.
func render(format string, v any, text func() string) (string, error) {
	switch strings.ToLower(format) {
	case "", "text":
		return text(), nil
	case "json":
		return jsonText(v)
	}
	return "", fmt.Errorf("format must be text or json, not %q", format)
}

func (h *handlers) search(ctx context.Context, in SearchInput) (string, error) {
	q, err := in.query()
	if err != nil {
		return "", err
	}
	ds, err := h.Meteorites.Load(ctx)
	if err != nil {
		return "", err
	}
	page, err := ds.Search(q)
	if err != nil {
		return "", err
	}
	out := struct {
		*meteorite.Page
		Dataset dataset.Info `json:"dataset"`
	}{page, ds.Info}
	return render(in.Format, out, func() string { return pageText(page, ds.Info) })
}

func (h *handlers) get(ctx context.Context, in GetInput) (string, error) {
	if (in.ID == nil) == (in.Name == "") {
		return "", errors.New("give either id or name")
	}
	ds, err := h.Meteorites.Load(ctx)
	if err != nil {
		return "", err
	}
	var m *meteorite.Meteorite
	var ok bool
	if in.ID != nil {
		m, ok = ds.ByID(*in.ID)
	} else {
		m, ok = ds.ByName(in.Name)
	}
	if !ok {
		return "", errors.New("no such meteorite; use meteorite_search to find the id")
	}
	out := struct {
		*meteorite.Meteorite
		Dataset dataset.Info `json:"dataset"`
	}{m, ds.Info}
	return render(in.Format, out, func() string { return meteoriteText(m, ds.Info) })
}

func (h *handlers) stats(ctx context.Context, in StatsInput) (string, error) {
	ds, err := h.Meteorites.Load(ctx)
	if err != nil {
		return "", err
	}
	q := in.filterQuery()
	q.Limit = in.Limit
	s, err := ds.Stats(q, in.GroupBy)
	if err != nil {
		return "", err
	}
	out := struct {
		*meteorite.Stats
		Dataset dataset.Info `json:"dataset"`
	}{s, ds.Info}
	return render(in.Format, out, func() string { return statsText(s, ds.Info) })
}

func (h *handlers) fireball(ctx context.Context, in FireballInput) (string, error) {
	list, err := h.Fireballs.Search(ctx, fireball.Query{
		DateFrom: in.DateFrom, DateTo: in.DateTo, MinImpactKt: in.MinImpactKt,
		RequireLocation: in.RequireLocation, Sort: strings.ToLower(in.Sort), Limit: in.Limit,
	})
	if err != nil {
		return "", err
	}
	out := struct {
		Fireballs []fireball.Fireball `json:"fireballs"`
	}{list}
	return render(in.Format, out, func() string { return fireballText(list) })
}

func (h *handlers) approaches(ctx context.Context, in ApproachInput) (string, error) {
	list, total, err := h.Asteroids.Approaches(ctx, asteroid.ApproachQuery{
		DateFrom: in.DateFrom, DateTo: in.DateTo, MaxLunar: in.MaxLunar, Sort: strings.ToLower(in.Sort), Limit: in.Limit,
	})
	if err != nil {
		return "", err
	}
	out := struct {
		Total      int                 `json:"total"`
		Approaches []asteroid.Approach `json:"approaches"`
	}{total, list}
	return render(in.Format, out, func() string { return approachText(list, total) })
}

func (h *handlers) risks(ctx context.Context, in RiskInput) (string, error) {
	list, total, err := h.Asteroids.Risks(ctx, asteroid.RiskQuery{
		Object: in.Object, MinDiameterKm: in.MinDiameterKm, Limit: in.Limit,
	})
	if err != nil {
		return "", err
	}
	out := struct {
		Total int             `json:"total"`
		Risks []asteroid.Risk `json:"risks"`
	}{total, list}
	return render(in.Format, out, func() string { return riskText(list, total) })
}
