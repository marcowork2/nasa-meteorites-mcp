// Package fireball reads the NASA/JPL Fireball Data API: bright meteors that
// US government sensors have seen since 1988.
package fireball

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/fetch"
)

// DefaultURL is the public address of the API.
const DefaultURL = "https://ssd-api.jpl.nasa.gov/fireball.api"

// apiVersion is the version that this client was written for.
const apiVersion = "1.2"

// Limits of one answer.
const (
	DefaultLimit = 20
	MaxLimit     = 200
)

// ErrQuery means that the caller asked for something impossible.
var ErrQuery = errors.New("invalid query")

// Fireball is one event. A nil pointer means that NASA did not report the
// value.
type Fireball struct {
	Date string `json:"date_utc"`
	// RadiatedE10J is the radiated energy in units of 10^10 joules.
	RadiatedE10J *float64 `json:"radiated_energy_e10_j"`
	ImpactKt     *float64 `json:"impact_energy_kt"`
	Lat          *float64 `json:"lat"`
	Lon          *float64 `json:"lon"`
	AltitudeKm   *float64 `json:"altitude_km"`
	VelocityKms  *float64 `json:"velocity_km_s"`
}

// Query selects fireballs. Zero values do not filter.
type Query struct {
	DateFrom        string
	DateTo          string
	MinImpactKt     float64
	RequireLocation bool
	// Sort is date (newest first) or energy (largest first).
	Sort  string
	Limit int
}

// Client calls the API.
type Client struct {
	Getter interface {
		Get(ctx context.Context, url string) ([]byte, error)
	}
	BaseURL string
}

func (q Query) values() (url.Values, error) {
	v := url.Values{}
	for _, d := range []struct{ param, value string }{
		{"date-min", q.DateFrom}, {"date-max", q.DateTo},
	} {
		if d.value == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, d.value); err != nil {
			return nil, fmt.Errorf("%w: date %q is not YYYY-MM-DD", ErrQuery, d.value)
		}
		v.Set(d.param, d.value)
	}
	if q.DateFrom != "" && q.DateTo != "" && q.DateFrom > q.DateTo {
		return nil, fmt.Errorf("%w: date_from is after date_to", ErrQuery)
	}
	if q.MinImpactKt < 0 || q.Limit < 0 {
		return nil, fmt.Errorf("%w: min_impact_kt and limit cannot be negative", ErrQuery)
	}
	if q.MinImpactKt > 0 {
		v.Set("impact-e-min", strconv.FormatFloat(q.MinImpactKt, 'f', -1, 64))
	}
	if q.RequireLocation {
		v.Set("req-loc", "true")
	}
	switch q.Sort {
	case "", "date":
		v.Set("sort", "-date")
	case "energy":
		v.Set("sort", "-impact-e")
	default:
		return nil, fmt.Errorf("%w: sort must be date or energy, not %q", ErrQuery, q.Sort)
	}
	limit := q.Limit
	if limit == 0 {
		limit = DefaultLimit
	}
	v.Set("limit", strconv.Itoa(min(limit, MaxLimit)))
	return v, nil
}

// Search returns the fireballs that match q.
func (c *Client) Search(ctx context.Context, q Query) ([]Fireball, error) {
	v, err := q.values()
	if err != nil {
		return nil, err
	}
	body, err := c.Getter.Get(ctx, c.BaseURL+"?"+v.Encode())
	if err != nil {
		return nil, fmt.Errorf("NASA/JPL Fireball API: %w", explain(err))
	}
	return parse(body)
}

// explain adds the message that the API sends with a refused request.
func explain(err error) error {
	var status *fetch.StatusError
	if !errors.As(err, &status) {
		return err
	}
	var body struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(status.Body, &body) != nil || body.Message == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, body.Message)
}

func parse(body []byte) ([]Fireball, error) {
	var resp struct {
		Signature struct {
			Version string `json:"version"`
		} `json:"signature"`
		Fields []string    `json:"fields"`
		Data   [][]*string `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("the Fireball API sent unreadable JSON: %w", err)
	}
	if resp.Signature.Version != apiVersion {
		return nil, fmt.Errorf("the Fireball API has version %q, this client knows %q", resp.Signature.Version, apiVersion)
	}
	out := make([]Fireball, 0, len(resp.Data))
	for i, values := range resp.Data {
		if len(values) != len(resp.Fields) {
			return nil, fmt.Errorf("fireball %d has %d values for %d fields", i, len(values), len(resp.Fields))
		}
		row := make(map[string]*string, len(values))
		for j, name := range resp.Fields {
			row[name] = values[j]
		}
		f, err := fromRow(row)
		if err != nil {
			return nil, fmt.Errorf("fireball %d: %w", i, err)
		}
		out = append(out, f)
	}
	return out, nil
}

func fromRow(row map[string]*string) (Fireball, error) {
	var f Fireball
	if row["date"] == nil {
		return f, errors.New("the date is missing")
	}
	f.Date = *row["date"]
	for name, dst := range map[string]**float64{
		"energy": &f.RadiatedE10J, "impact-e": &f.ImpactKt,
		"lat": &f.Lat, "lon": &f.Lon, "alt": &f.AltitudeKm, "vel": &f.VelocityKms,
	} {
		if row[name] == nil {
			continue
		}
		v, err := strconv.ParseFloat(*row[name], 64)
		if err != nil {
			return f, fmt.Errorf("%s: %w", name, err)
		}
		*dst = &v
	}
	// The API gives positive numbers with a compass direction next to them.
	negate(f.Lat, row["lat-dir"], "S")
	negate(f.Lon, row["lon-dir"], "W")
	return f, nil
}

func negate(v *float64, dir *string, negative string) {
	if v != nil && dir != nil && *dir == negative {
		*v = -*v
	}
}
