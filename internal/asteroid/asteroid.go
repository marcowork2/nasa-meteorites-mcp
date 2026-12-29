// Package asteroid reads what NASA/JPL knows about asteroids and comets that
// come close to the Earth.
package asteroid

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/jpl"
)

// ErrQuery means that the caller asked for something impossible.
var ErrQuery = errors.New("invalid query")

// ApproachURL is the public address of the close-approach API.
const ApproachURL = "https://ssd-api.jpl.nasa.gov/cad.api"

const (
	kmPerAU = 149_597_870.7
	// kmPerLunarDistance is the mean distance between the Earth and the Moon.
	kmPerLunarDistance = 384_400
)

// Limits of one answer.
const (
	DefaultLimit = 20
	MaxLimit     = 200
)

// Client calls the APIs.
type Client struct {
	Getter      jpl.Getter
	ApproachURL string
	RiskURL     string
	Now         func() time.Time
}

// Approach is one passage of the Earth. A nil pointer means unknown.
type Approach struct {
	Name          string  `json:"name"`
	Date          string  `json:"date_tdb"`
	DistanceKm    float64 `json:"distance_km"`
	DistanceLunar float64 `json:"distance_lunar"`
	SpeedKms      float64 `json:"speed_km_s"`
	// Magnitude is the absolute magnitude H: lower is brighter, so larger.
	Magnitude  *float64 `json:"absolute_magnitude"`
	DiameterKm *float64 `json:"diameter_km"`
}

// ApproachQuery selects passages. Zero values take the default.
type ApproachQuery struct {
	// DateFrom and DateTo are days. The default is the next 60 days.
	DateFrom, DateTo string
	// MaxLunar is the largest distance, in distances to the Moon.
	MaxLunar float64
	// Sort is date (soonest first) or distance (closest first).
	Sort  string
	Limit int
}

const (
	defaultDays     = 60
	defaultMaxLunar = 10
	largestMaxLunar = 100
)

func (q ApproachQuery) values(now time.Time) (url.Values, error) {
	from, to := now.UTC().Truncate(24*time.Hour), time.Time{}
	for _, d := range []struct {
		in  string
		out *time.Time
	}{{q.DateFrom, &from}, {q.DateTo, &to}} {
		if d.in == "" {
			continue
		}
		day, err := time.Parse(time.DateOnly, d.in)
		if err != nil {
			return nil, fmt.Errorf("%w: date %q is not YYYY-MM-DD", ErrQuery, d.in)
		}
		*d.out = day
	}
	if to.IsZero() {
		to = from.AddDate(0, 0, defaultDays)
	}
	if to.Before(from) {
		return nil, fmt.Errorf("%w: date_from is after date_to", ErrQuery)
	}
	distance := q.MaxLunar
	if distance == 0 {
		distance = defaultMaxLunar
	}
	if distance < 0 || distance > largestMaxLunar || q.Limit < 0 {
		return nil, fmt.Errorf("%w: max_lunar_distances must be between 0 and %d, and limit cannot be negative", ErrQuery, largestMaxLunar)
	}
	sort := map[string]string{"": "date", "date": "date", "distance": "dist"}[q.Sort]
	if sort == "" {
		return nil, fmt.Errorf("%w: sort must be date or distance, not %q", ErrQuery, q.Sort)
	}
	return url.Values{
		"date-min": {from.Format(time.DateOnly)},
		// The API reads a day as its first moment, so ask until the next one.
		"date-max": {to.AddDate(0, 0, 1).Format(time.DateOnly)},
		"dist-max": {strconv.FormatFloat(distance*kmPerLunarDistance/kmPerAU, 'f', 8, 64)},
		"sort":     {sort}, "limit": {limit(q.Limit)},
		"body": {"Earth"}, "fullname": {"true"}, "diameter": {"true"},
	}, nil
}

func limit(n int) string {
	if n == 0 {
		n = DefaultLimit
	}
	return strconv.Itoa(min(n, MaxLimit))
}

// Approaches lists passages of the Earth, and the number that match in total.
func (c *Client) Approaches(ctx context.Context, q ApproachQuery) ([]Approach, int, error) {
	v, err := q.values(c.Now())
	if err != nil {
		return nil, 0, err
	}
	var answer struct {
		jpl.Table
		Total int `json:"total"`
	}
	api := jpl.API{Name: "close-approach", URL: c.ApproachURL, Version: "1.5"}
	if err := api.Get(ctx, c.Getter, v, &answer); err != nil {
		return nil, 0, err
	}
	rows, err := answer.Rows()
	if err != nil {
		return nil, 0, fmt.Errorf("the close-approach API: %w", err)
	}
	out := make([]Approach, 0, len(rows))
	for i, row := range rows {
		a, err := approach(row)
		if err != nil {
			return nil, 0, fmt.Errorf("approach %d: %w", i, err)
		}
		out = append(out, a)
	}
	return out, max(answer.Total, len(out)), nil // the total is only sent when it is larger
}

func approach(row jpl.Row) (Approach, error) {
	a := Approach{Name: row.Text("fullname"), Date: row.Text("cd")}
	var distance, speed *float64
	for name, dst := range map[string]**float64{
		"dist": &distance, "v_rel": &speed, "h": &a.Magnitude, "diameter": &a.DiameterKm,
	} {
		v, err := row.Number(name)
		if err != nil {
			return a, err
		}
		*dst = v
	}
	if a.Name == "" || a.Date == "" || distance == nil || speed == nil {
		return a, errors.New("the name, date, distance or speed is missing")
	}
	a.DistanceKm = *distance * kmPerAU
	a.DistanceLunar = a.DistanceKm / kmPerLunarDistance
	a.SpeedKms = *speed
	return a, nil
}
