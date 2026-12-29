package asteroid

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// The answers have the shape and the values of the real API.
const (
	riskList = `{"signature":{"version":"2.0"},"count":"3","data":[
{"fullname":"(2000 SG344)","ip":"0.002743395186","ps_cum":"-2.76","ts_max":"0","diameter":"0.037","range":"2069-2122","n_imp":300},
{"fullname":"29075 (1950 DA)","ip":"3.307e-04","ps_cum":"-0.99","ts_max":null,"diameter":"1.3","range":"2880-2880","n_imp":1},
{"fullname":"(2014 HN197)","ip":"6.5351e-09","ps_cum":"-5.50","ts_max":"0","diameter":"0.35","range":"2069-2118","n_imp":12}]}`
	oneRisk = `{"signature":{"version":"2.0"},"summary":{"fullname":"29075 (1950 DA)","ip":"3.307e-04","ps_cum":"-0.99","ts_max":null,"diameter":"1.3e+00","n_imp":2},
"data":[{"date":"2880-03-16.99"},{"date":"2870-01-01.5"}]}`
	removed  = `{"signature":{"version":"2.0"},"error":"specified object removed","removed":"2021-02-21 08:22:28"}`
	notFound = `{"signature":{"version":"2.0"},"error":"specified object not found"}`
)

func TestRisksAreSortedAndFiltered(t *testing.T) {
	list, total, err := client(&fake{body: riskList}).Risks(t.Context(), RiskQuery{Limit: 2})
	if err != nil || total != 3 || len(list) != 2 {
		t.Fatalf("got %v, %d, %v", list, total, err)
	}
	if r := list[0]; r.Name != "29075 (1950 DA)" || r.Torino != nil || r.OneIn() != 3024 || r.Dates != 1 {
		t.Errorf("first = %+v", r)
	}
	list, total, err = client(&fake{body: riskList}).Risks(t.Context(), RiskQuery{MinDiameterKm: 0.35})
	if err != nil || total != 2 || list[1].Name != "(2014 HN197)" {
		t.Errorf("large ones = %v, %d, %v", list, total, err)
	}
}

func TestRiskOfOneObject(t *testing.T) {
	f := &fake{body: oneRisk}
	list, _, err := client(f).Risks(t.Context(), RiskQuery{Object: " 29075 "})
	if err != nil || list[0].Years != "2870-2880" || *list[0].DiameterKm != 1.3 || f.got.Get("des") != "29075" {
		t.Errorf("got %+v, %v, asked %v", list, err, f.got)
	}
	for body, want := range map[string]string{removed: "2021-02-21", notFound: "check the number"} {
		if _, _, err := client(&fake{body: body}).Risks(t.Context(), RiskQuery{Object: "99942"}); !errors.Is(err, ErrNotListed) || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
}

func TestRisksReportsFailures(t *testing.T) {
	for _, q := range []RiskQuery{{Limit: -1}, {MinDiameterKm: -1}} {
		if _, _, err := client(&fake{}).Risks(t.Context(), q); !errors.Is(err, ErrQuery) {
			t.Errorf("%+v: %v", q, err)
		}
	}
	for name, f := range map[string]*fake{
		"down":     {err: errors.New("down")},
		"number":   {body: strings.Replace(riskList, `"-2.76"`, `"low"`, 1)},
		"no value": {body: strings.Replace(riskList, `"-2.76"`, `null`, 1)},
	} {
		if _, _, err := client(f).Risks(t.Context(), RiskQuery{}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, _, err := client(&fake{err: errors.New("down")}).Risks(t.Context(), RiskQuery{Object: "1"}); err == nil {
		t.Error("one object, down: no error")
	}
	if !math.IsInf(Risk{}.OneIn(), 1) {
		t.Error("no probability must not divide by zero")
	}
}
