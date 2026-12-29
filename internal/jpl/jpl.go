// Package jpl reads what the public NASA/JPL solar system APIs have in common:
// a signed envelope, tables of text values, and refusals with a message.
package jpl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/fetch"
)

// Getter downloads a document.
type Getter interface {
	Get(ctx context.Context, url string) ([]byte, error)
}

// API is one of the services, and the version that its client was written for.
type API struct {
	Name    string
	URL     string
	Version string
}

// Get asks the API and stores the answer in out.
func (a API) Get(ctx context.Context, g Getter, v url.Values, out any) error {
	body, err := g.Get(ctx, a.URL+"?"+v.Encode())
	if err != nil {
		return fmt.Errorf("NASA/JPL %s API: %w", a.Name, explain(err))
	}
	var envelope struct {
		Signature struct {
			Version string `json:"version"`
		} `json:"signature"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("the %s API sent unreadable JSON: %w", a.Name, err)
	}
	if envelope.Signature.Version != a.Version {
		return fmt.Errorf("the %s API has version %q, this client knows %q", a.Name, envelope.Signature.Version, a.Version)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("the %s API sent unreadable JSON: %w", a.Name, err)
	}
	return nil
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

// Table is the way in which some of the APIs send their data.
type Table struct {
	Fields []string    `json:"fields"`
	Data   [][]*string `json:"data"`
}

// Row is one row of a table. A missing value means that it is unknown.
type Row map[string]*string

// Rows pairs the values with the names of the fields.
func (t Table) Rows() ([]Row, error) {
	rows := make([]Row, 0, len(t.Data))
	for i, values := range t.Data {
		if len(values) != len(t.Fields) {
			return nil, fmt.Errorf("row %d has %d values for %d fields", i, len(values), len(t.Fields))
		}
		row := make(Row, len(values))
		for j, name := range t.Fields {
			row[name] = values[j]
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// Text returns a value without the spaces that the APIs use to align it. It is
// empty when the value is unknown.
func (r Row) Text(name string) string {
	if r[name] == nil {
		return ""
	}
	return strings.TrimSpace(*r[name])
}

// Number returns a value, or nil when it is unknown.
func (r Row) Number(name string) (*float64, error) { return Number(name, r[name]) }

// Number reads a number that was sent as text.
func Number(name string, s *string) (*float64, error) {
	if s == nil {
		return nil, nil // unknown is not an error
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(*s), 64)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return &v, nil
}
