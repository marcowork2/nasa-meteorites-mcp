// Package meteorite holds the meteorite model, the CSV parser and the
// in-memory queries. It does no input or output of its own.
package meteorite

// Fall tells whether a meteorite was seen falling or was found later.
type Fall string

// The two values that the dataset uses.
const (
	Fell  Fall = "Fell"
	Found Fall = "Found"
)

// Meteorite is one row of the dataset. A nil pointer means that the value is
// unknown; it is never replaced by a zero.
type Meteorite struct {
	ID       int      `json:"id"`
	Name     string   `json:"name"`
	NameType string   `json:"name_type"`
	Class    string   `json:"class"`
	MassG    *float64 `json:"mass_g"`
	Fall     Fall     `json:"fall"`
	Year     *int     `json:"year"`
	Lat      *float64 `json:"lat"`
	Lon      *float64 `json:"lon"`
	// Notes lists values that were dropped because they cannot be right.
	Notes []string `json:"notes,omitempty"`
}

// HasLocation reports whether the meteorite has a usable position on Earth.
func (m *Meteorite) HasLocation() bool { return m.Lat != nil && m.Lon != nil }
