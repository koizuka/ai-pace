package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type quota struct {
	PercentRemaining *float64 `json:"percent_remaining"`
	Credits          *float64 `json:"credits_used"`
	Count            *float64 `json:"overage_count"`
	TokenBilling     *bool    `json:"token_based_billing"`
	Unlimited        bool
}

func (q quota) dollars(credits float64) *float64 {
	// Legacy premium requests only. Require agreement with the CodexBar sample.
	if q.TokenBilling == nil || *q.TokenBilling || q.Unlimited || q.Credits == nil || *q.Credits != credits || q.Count == nil || *q.Count < 0 {
		return nil
	}
	amount := *q.Count * 0.04
	return &amount
}

type accountInfo struct {
	Login  string
	Reset  time.Time `json:"quota_reset_date_utc"`
	Quotas struct {
		Premium quota `json:"premium_interactions"`
	} `json:"quota_snapshots"`
}

func ghAccount(ctx context.Context) *accountInfo {
	raw, err := exec.CommandContext(ctx, "gh", "api", "--hostname", "github.com", "/copilot_internal/user").Output()
	var a accountInfo
	if err != nil || json.Unmarshal(raw, &a) != nil {
		return nil
	}
	return &a
}
func (a *accountInfo) extra(ctx context.Context, u *Usage, credits float64) {
	u.ExtraUSD = a.Quotas.Premium.dollars(credits)
	if u.ExtraUSD != nil && *u.ExtraUSD > 0 {
		u.ExtraStart = billingStart(ctx, a.Login, time.Now())
	}
}
func directCopilot(ctx context.Context) *Usage {
	a := ghAccount(ctx)
	if a == nil {
		return nil
	}
	q := a.Quotas.Premium
	if q.PercentRemaining == nil || q.Unlimited {
		return nil
	}
	u := &Usage{UpdatedAt: time.Now(), Primary: &Window{UsedPercent: max(0, min(100, 100-*q.PercentRemaining)), ResetsAt: a.Reset}}
	if q.Credits != nil {
		a.extra(ctx, u, *q.Credits)
	}
	return u
}
func fetchExtra(u *Usage) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	for _, section := range u.Details {
		for _, r := range section.Rows {
			if r.ID != "copilot-seat-credits" || r.UsageValue == nil {
				continue
			}
			if a := ghAccount(ctx); a != nil {
				a.extra(ctx, u, *r.UsageValue)
			}
			return
		}
	}
}

// Billing records are aggregated. The first positive record approximates the start.
func firstCharge(raw []byte, now time.Time) time.Time {
	var report struct {
		Items []struct {
			SKU       string
			Date      time.Time
			NetAmount float64
		} `json:"usageItems"`
	}
	if json.Unmarshal(raw, &report) != nil {
		return time.Time{}
	}
	end, _ := month(now)
	start := end.AddDate(0, -1, 0)
	var first time.Time
	for _, r := range report.Items {
		if r.SKU == "Copilot Premium Request" && r.NetAmount > 0 && !r.Date.Before(start) && !r.Date.After(now) && (first.IsZero() || r.Date.Before(first)) {
			first = r.Date
		}
	}
	return first
}
func billingStart(ctx context.Context, login string, now time.Time) time.Time {
	if login == "" || strings.ContainsAny(login, "/?#") {
		return time.Time{}
	}
	endpoint := fmt.Sprintf("users/%s/settings/billing/usage?year=%d&month=%d", login, now.UTC().Year(), now.UTC().Month())
	data, err := exec.CommandContext(ctx, "gh", "api", "--hostname", "github.com", endpoint).Output()
	if err != nil {
		return time.Time{}
	}
	return firstCharge(data, now)
}
