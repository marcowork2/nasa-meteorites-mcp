package jpl

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/fetch"
)

type fake struct {
	body string
	err  error
	url  string
}

func (f *fake) Get(_ context.Context, u string) ([]byte, error) {
	f.url = u
	return []byte(f.body), f.err
}

var api = API{Name: "Test", URL: "https://example.test/api", Version: "1.0"}

func TestGet(t *testing.T) {
	f := &fake{body: `{"signature":{"version":"1.0"},"fields":["a","b"],"data":[["1"," x "],[null,null]]}`}
	var got Table
	if err := api.Get(t.Context(), f, url.Values{"q": {"a b"}}, &got); err != nil {
		t.Fatal(err)
	}
	if f.url != "https://example.test/api?q=a+b" {
		t.Errorf("url = %s", f.url)
	}
	rows, err := got.Rows()
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %v, %v", rows, err)
	}
	if a, err := rows[0].Number("a"); err != nil || *a != 1 || rows[0].Text("b") != "x" {
		t.Errorf("row 0 = %v, %v", a, err)
	}
	if a, err := rows[1].Number("a"); err != nil || a != nil || rows[1].Text("b") != "" {
		t.Errorf("unknown = %v, %v", a, err)
	}
	if _, err := rows[0].Number("b"); err == nil {
		t.Error("x is not a number")
	}
}

func TestGetReportsBadAnswers(t *testing.T) {
	for name, tt := range map[string]struct {
		f    fake
		want string
	}{
		"down":        {fake{err: errors.New("down")}, "down"},
		"refused":     {fake{err: &fetch.StatusError{Code: 400, Body: []byte(`{"message":"invalid number"}`)}}, "invalid number"},
		"no message":  {fake{err: &fetch.StatusError{Code: 500, Body: []byte(`oops`)}}, "500"},
		"not JSON":    {fake{body: "<html>"}, "unreadable"},
		"new version": {fake{body: `{"signature":{"version":"2.0"}}`}, `"2.0"`},
		"other shape": {fake{body: `{"signature":{"version":"1.0"},"data":5}`}, "unreadable"},
	} {
		if err := api.Get(t.Context(), &tt.f, nil, &Table{}); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want %q", name, err, tt.want)
		}
	}
	if _, err := (Table{Fields: []string{"a"}, Data: [][]*string{{}}}).Rows(); err == nil {
		t.Error("a row of another length must be refused")
	}
}
