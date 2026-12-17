package main

import (
	"encoding/json"
	"testing"
)

func TestTypeSafeCredit(t *testing.T) {
	var u Usage
	if err := json.Unmarshal([]byte(`{"providerCost":{"balance":4.94,"currencyCode":"USD","used":0.05},"details":[{"rows":[{"label":"Credit","value":"4.94 of 5, expires Dec 19"}]}]}`), &u); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(typeSafeUsage(&u))
	if err != nil || u.Details != nil {
		t.Fatalf("cache: %s %v", raw, err)
	}
	var cached Usage
	if err := json.Unmarshal(raw, &cached); err != nil {
		t.Fatal(err)
	}
	r := typeSafeRow(0, &cached)
	j := windowJSON(r, cached.UpdatedAt)
	if *j.Spent != 0.06 || *j.Limit != 5 || *j.UsedPercent != 1.2 || j.CreditExpiry != "Dec 19" || j.ResetsAt != nil || j.ElapsedPercent != nil || r.Pace != -1 {
		t.Fatalf("%+v", j)
	}
}

func TestTypeSafeBalanceOnly(t *testing.T) {
	for _, rows := range []string{``, `{"label":"Credit","value":"unknown"}`, `{"label":"Credit","value":"1 of 5, expires Dec 19"}`, `{"label":"Credit","value":"0 of 5, expires Dec 19"},{"label":"Credit","value":"0 of 5, expires Dec 20"}`} {
		var u Usage
		if err := json.Unmarshal([]byte(`{"providerCost":{"balance":0,"currencyCode":"USD"},"details":[{"rows":[`+rows+`]}]}`), &u); err != nil {
			t.Fatal(err)
		}
		r := typeSafeRow(0, &u)
		if r.Window != nil || r.Balance == nil || *r.Balance != 0 || r.Note != "$0.00 left" {
			t.Fatalf("%+v", r)
		}
	}
}
