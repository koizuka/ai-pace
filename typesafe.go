package main

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
)

var creditPattern = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?) of ([0-9]+(?:\.[0-9]+)?), expires ([A-Z][a-z]{2} [0-9]{1,2})$`)

// CodexBar's used field covers the calendar month, not the grant period.
// Only infer a grant limit when one credit accounts for the entire balance.
func typeSafeUsage(u *Usage) *Usage {
	if u == nil || u.ProviderCost == nil {
		return nil
	}
	c := u.ProviderCost
	if c.Balance == nil || c.CurrencyCode != "USD" {
		return nil
	}
	if len(u.Details) == 0 {
		return u
	}
	defer func() { u.Details = nil }()
	c.Limit, c.CreditExpiry = 0, ""
	var credit string
	count := 0
	for _, section := range u.Details {
		for _, row := range section.Rows {
			if row.Label == "Credit" {
				count++
				_ = json.Unmarshal(row.Value, &credit)
			}
		}
	}
	m := creditPattern.FindStringSubmatch(credit)
	if count == 1 && m != nil {
		left, e1 := strconv.ParseFloat(m[1], 64)
		limit, e2 := strconv.ParseFloat(m[2], 64)
		if e1 == nil && e2 == nil && left == *c.Balance && limit > 0 && left <= limit {
			c.Limit, c.CreditExpiry = limit, m[3]
		}
	}
	return u
}

func typeSafeRow(entry int, u *Usage) quotaRow {
	r := quotaRow{Entry: entry, Provider: "typesafe", Name: displayName("typesafe"), Title: "Credits", Pace: -1}
	if typeSafeUsage(u) == nil {
		return r
	}
	c := u.ProviderCost
	r.Balance = c.Balance
	r.Note = fmt.Sprintf("$%.2f left", *c.Balance)
	r.Money = &money{Currency: c.CurrencyCode}
	if c.Limit > 0 && c.CreditExpiry != "" {
		spent := math.Round((c.Limit-*c.Balance)*1e6) / 1e6
		r.Money.Spent, r.Money.Limit = &spent, &c.Limit
		r.Window = &Window{UsedPercent: 100 * spent / c.Limit}
		r.CreditExpiry = c.CreditExpiry
		r.Note += "  expires " + c.CreditExpiry
	}
	return r
}
