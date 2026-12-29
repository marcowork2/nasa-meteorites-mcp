package asteroid

import (
	"context"
	"errors"
	"math"
	"net/url"
	"strings"
	"testing"
	"time"
)

type fake struct {
	body string
	err  error
	got  url.Values
}

func (f *fake) Get(_ context.Context, u string) ([]byte, error) {
	parsed, err := url.Parse(u)
	if err != nil {
		return nil, err
	}
	f.got = parsed.Query()
	return []byte(f.body), f.err
}

func client(f *fake) *Client {
	return &Client{Getter: f, Now: func() time.Time { return time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC) }}
}

const noApproaches = `{"count":0,"signature":{"version":"1.5"}}`

// apophis is a real answer of the API.
const apophis = `{"signature":{"version":"1.5"},"count":1,"total":3,
"fields":["des","cd","dist","v_rel","h","diameter","fullname"],
"data":[["99942","2029-Apr-13 21:46","0.000254090910419299","7.42253895678452","19.09","0.34"," 99942 Apophis (2004 MN4)"]]}`

func TestApproaches(t *testing.T) {
	list, total, err := client(&fake{body: apophis}).Approaches(t.Context(), ApproachQuery{})
	if err != nil || total != 3 || len(list) != 1 {
		t.Fatalf("got %v, %d, %v", list, total, err)
	}
	a := list[0]
	if a.Name != "99942 Apophis (2004 MN4)" || math.Round(a.DistanceKm) != 38011 || math.Abs(a.DistanceLunar-0.0989) > 0.0001 || *a.DiameterKm != 0.34 {
		t.Errorf("Apophis = %+v", a)
	}
	if list, total, err := client(&fake{body: noApproaches}).Approaches(t.Context(), ApproachQuery{}); err != nil || total != 0 || list == nil {
		t.Errorf("none: %v, %d, %v", list, total, err)
	}
}

func TestApproachesBuildsTheRequest(t *testing.T) {
	for name, tt := range map[string]struct {
		q    ApproachQuery
		want map[string]string
	}{
		"defaults": {ApproachQuery{}, map[string]string{
			"date-min": "2026-12-29", "date-max": "2027-02-28", "dist-max": "0.02569555", "sort": "date", "limit": "20", "body": "Earth"}},
		"all": {ApproachQuery{DateFrom: "2029-04-13", DateTo: "2029-04-13", MaxLunar: 1, Sort: "distance", Limit: 999}, map[string]string{
			"date-min": "2029-04-13", "date-max": "2029-04-14", "dist-max": "0.00256956", "sort": "dist", "limit": "200"}},
	} {
		f := &fake{body: noApproaches}
		if _, _, err := client(f).Approaches(t.Context(), tt.q); err != nil {
			t.Fatal(err)
		}
		for k, want := range tt.want {
			if got := f.got.Get(k); got != want {
				t.Errorf("%s: %s = %q, want %q", name, k, got, want)
			}
		}
	}
}

func TestApproachesRejectsImpossibleQueries(t *testing.T) {
	for _, q := range []ApproachQuery{
		{DateFrom: "tomorrow"}, {DateTo: "2026-02-30"}, {DateFrom: "2027-01-02", DateTo: "2027-01-01"},
		{MaxLunar: -1}, {MaxLunar: 101}, {Limit: -1}, {Sort: "size"},
	} {
		f := &fake{}
		if _, _, err := client(f).Approaches(t.Context(), q); !errors.Is(err, ErrQuery) || f.got != nil {
			t.Errorf("%+v: err = %v, asked %v", q, err, f.got)
		}
	}
}

func TestApproachesReportsBadAnswers(t *testing.T) {
	for name, f := range map[string]*fake{
		"down":         {err: errors.New("down")},
		"row length":   {body: `{"signature":{"version":"1.5"},"fields":["cd"],"data":[[]]}`},
		"not a number": {body: strings.Replace(apophis, `"19.09"`, `"big"`, 1)},
		"no distance":  {body: strings.Replace(apophis, `"0.000254090910419299"`, `null`, 1)},
	} {
		if _, _, err := client(f).Approaches(t.Context(), ApproachQuery{}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
