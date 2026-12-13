package main

import (
	"context"
	"encoding/json"
	"os/exec"
	"time"
)

type quota struct {
	Credits      *float64 `json:"credits_used"`
	Count        *float64 `json:"overage_count"`
	TokenBilling *bool    `json:"token_based_billing"`
	Unlimited    bool
}

func (q quota) dollars(credits float64) *float64 {
	// Legacy premium requests only. Require agreement with the CodexBar sample.
	if q.TokenBilling == nil || *q.TokenBilling || q.Unlimited || q.Credits == nil || *q.Credits != credits || q.Count == nil || *q.Count < 0 {
		return nil
	}
	amount := *q.Count * 0.04
	return &amount
}

func fetchExtra(u *Usage) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	for _, section := range u.Details {
		for _, r := range section.Rows {
			if r.ID != "copilot-seat-credits" || r.UsageValue == nil {
				continue
			}
			raw, err := exec.CommandContext(ctx, "gh", "api", "--hostname", "github.com", "/copilot_internal/user", "--jq", ".quota_snapshots.premium_interactions").Output()
			var q quota
			if err == nil && json.Unmarshal(raw, &q) == nil {
				u.ExtraUSD = q.dollars(*r.UsageValue)
			}
			return
		}
	}
}
