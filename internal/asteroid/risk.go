package asteroid

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strings"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/jpl"
)

// RiskURL is the public address of the Sentry API.
const RiskURL = "https://ssd-api.jpl.nasa.gov/sentry.api"

// Risk is one object for which NASA cannot rule out every impact in the next
// century or later. A nil pointer means unknown.
type Risk struct {
	Name string `json:"name"`
	// Probability is the chance of an impact, for all dates together.
	Probability float64 `json:"impact_probability"`
	// Palermo compares the risk with the normal background: 0 is equal to it,
	// -2 is a hundred times smaller.
	Palermo float64 `json:"palermo_scale"`
	// Torino is the public scale from 0 to 10.
	Torino     *float64 `json:"torino_scale"`
	Years      string   `json:"years"`
	Dates      int      `json:"possible_impacts"`
	DiameterKm *float64 `json:"diameter_km"`
}

// RiskQuery selects objects. Zero values do not filter.
type RiskQuery struct {
	// Object is a number or designation, such as 29075 or 2000 SG344.
	Object        string
	MinDiameterKm float64
	Limit         int
}

// ErrNotListed means that NASA sees no risk for an object.
var ErrNotListed = errors.New("not on the risk list")

type sentryObject struct {
	Name     string  `json:"fullname"`
	Prob     *string `json:"ip"`
	Palermo  *string `json:"ps_cum"`
	Torino   *string `json:"ts_max"`
	Diameter *string `json:"diameter"`
	Range    string  `json:"range"`
	Dates    int     `json:"n_imp"`
}

// Risks lists the objects with the highest Palermo value first, and the number
// that match in total.
func (c *Client) Risks(ctx context.Context, q RiskQuery) ([]Risk, int, error) {
	if q.Limit < 0 || q.MinDiameterKm < 0 {
		return nil, 0, fmt.Errorf("%w: limit and min_diameter_km cannot be negative", ErrQuery)
	}
	if q.Object = strings.TrimSpace(q.Object); q.Object != "" {
		r, err := c.risk(ctx, q.Object)
		if err != nil {
			return nil, 0, err
		}
		return []Risk{r}, 1, nil
	}
	var answer struct {
		Data []sentryObject `json:"data"`
	}
	if err := c.sentry(ctx, nil, &answer); err != nil {
		return nil, 0, err
	}
	out := []Risk{}
	for _, o := range answer.Data {
		r, err := o.risk()
		if err != nil {
			return nil, 0, err
		}
		if q.MinDiameterKm == 0 || r.DiameterKm != nil && *r.DiameterKm >= q.MinDiameterKm {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b Risk) int {
		return cmp.Or(cmp.Compare(b.Palermo, a.Palermo), cmp.Compare(a.Name, b.Name))
	})
	total, n := len(out), q.Limit
	if n == 0 {
		n = DefaultLimit
	}
	return out[:min(n, MaxLimit, total)], total, nil
}

func (c *Client) sentry(ctx context.Context, v url.Values, out any) error {
	return jpl.API{Name: "Sentry", URL: c.RiskURL, Version: "2.0"}.Get(ctx, c.Getter, v, out)
}

// risk asks for one object. The answer has the same facts in another shape.
func (c *Client) risk(ctx context.Context, object string) (Risk, error) {
	var answer struct {
		Error   string       `json:"error"`
		Removed string       `json:"removed"`
		Summary sentryObject `json:"summary"`
		Data    []struct {
			Date string `json:"date"`
		} `json:"data"`
	}
	if err := c.sentry(ctx, url.Values{"des": {object}}, &answer); err != nil {
		return Risk{}, err
	}
	switch {
	case answer.Removed != "":
		return Risk{}, fmt.Errorf("%q is %w: NASA removed it on %s UTC, because new observations ruled out an impact", object, ErrNotListed, answer.Removed)
	case answer.Error != "":
		return Risk{}, fmt.Errorf("%q is %w; check the number or designation", object, ErrNotListed)
	}
	first, last := "", ""
	for _, d := range answer.Data {
		year, _, _ := strings.Cut(d.Date, "-")
		if first == "" || year < first {
			first = year
		}
		last = max(last, year)
	}
	answer.Summary.Range = first + "-" + last
	return answer.Summary.risk()
}

func (o sentryObject) risk() (Risk, error) {
	r := Risk{Name: strings.TrimSpace(o.Name), Years: o.Range, Dates: o.Dates}
	var probability, palermo *float64
	for _, f := range []struct {
		name string
		in   *string
		out  **float64
	}{
		{"ip", o.Prob, &probability}, {"ps_cum", o.Palermo, &palermo},
		{"ts_max", o.Torino, &r.Torino}, {"diameter", o.Diameter, &r.DiameterKm},
	} {
		v, err := jpl.Number(f.name, f.in)
		if err != nil {
			return r, fmt.Errorf("the Sentry API, %s: %w", r.Name, err)
		}
		*f.out = v
	}
	if r.Name == "" || probability == nil || palermo == nil {
		return r, fmt.Errorf("the Sentry API: the name or the risk of %q is missing", r.Name)
	}
	r.Probability, r.Palermo = *probability, *palermo
	return r, nil
}

// OneIn returns the probability as the n of "1 in n".
func (r Risk) OneIn() float64 {
	if r.Probability <= 0 {
		return math.Inf(1)
	}
	return math.Round(1 / r.Probability)
}
