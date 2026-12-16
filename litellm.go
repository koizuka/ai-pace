package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

// LiteLLMConfig describes a LiteLLM proxy whose virtual key carries a shared spend budget.
type LiteLLMConfig struct {
	BaseURL  string `toml:"base_url,omitempty"`
	TokenEnv string `toml:"token_env,omitempty"`
	// PeriodBudget is the allowance granted per period. When set, usage is derived from the
	// remaining budget (max_budget - spend), which suits proxies that top up max_budget each period.
	PeriodBudget *float64 `toml:"period_budget_usd,omitempty"`
	PeriodHours  int      `toml:"period_hours,omitempty"`
}

// liteLLMState remembers when max_budget last increased, which marks the start of a period.
type liteLLMState struct {
	MaxBudget   float64
	PeriodStart time.Time
}

type liteLLMKey struct {
	Spend     float64
	MaxBudget *float64
}

func liteLLMEndpoint(base string) (string, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return "", errors.New("invalid litellm base_url")
	}
	if u.Scheme != "https" {
		ip := net.ParseIP(u.Hostname())
		if u.Scheme != "http" || (u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback())) {
			return "", errors.New("litellm base_url must use https")
		}
	}
	// Extend the parsed path so a query on the base URL stays a query. A fragment is never sent.
	// JoinPath keeps escaped segments such as %2F intact.
	u = u.JoinPath("key", "info")
	u.Fragment = ""
	return u.String(), nil
}

func fetchLiteLLMKey(ctx context.Context, base, token string) (liteLLMKey, error) {
	endpoint, err := liteLLMEndpoint(base)
	if err != nil {
		return liteLLMKey{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return liteLLMKey{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	// Never follow redirects: the target would bypass the https check and receive the key.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return liteLLMKey{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return liteLLMKey{}, fmt.Errorf("litellm: HTTP %d", resp.StatusCode)
	}
	var body struct {
		Info struct {
			Spend     float64  `json:"spend"`
			MaxBudget *float64 `json:"max_budget"`
		} `json:"info"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return liteLLMKey{}, err
	}
	return liteLLMKey{body.Info.Spend, body.Info.MaxBudget}, nil
}

// liteLLMUsage converts a key's spend into a window. It updates st when a new period is detected.
func liteLLMUsage(c LiteLLMConfig, key liteLLMKey, st *liteLLMState, now time.Time) *Usage {
	if key.MaxBudget == nil {
		return nil
	}
	hours := c.PeriodHours
	if hours <= 0 {
		hours = 24
	}
	period := time.Duration(hours) * time.Hour
	if *key.MaxBudget > st.MaxBudget+0.005 && st.MaxBudget > 0 {
		st.PeriodStart = now.UTC()
	}
	st.MaxBudget = *key.MaxBudget

	used, limit := key.Spend, *key.MaxBudget
	var end time.Time
	if c.PeriodBudget != nil {
		limit = *c.PeriodBudget
		used = max(0, limit-(*key.MaxBudget-key.Spend))
		if start := st.PeriodStart; !start.IsZero() {
			// Without a newly observed top-up, assume periods keep repeating.
			end = start.Add(period)
			if !end.After(now) {
				end = start.Add(period * (now.Sub(start)/period + 1))
			}
		}
	}
	if limit <= 0 {
		return nil
	}
	w := &Window{UsedPercent: 100 * used / limit, ResetsAt: end}
	if !end.IsZero() {
		w.WindowMinutes = hours * 60
	}
	u := &Usage{Primary: w, UpdatedAt: now}
	u.ProviderCost = &struct {
		Used, Limit  float64
		CurrencyCode string
		ResetsAt     time.Time
	}{used, limit, "USD", end}
	return u
}

func directLiteLLM(ctx context.Context, dir string) *Usage {
	var cfg Config
	if _, err := toml.DecodeFile(filepath.Join(dir, "config.toml"), &cfg); err != nil {
		return nil
	}
	c := cfg.LiteLLM
	if c.TokenEnv == "" || c.BaseURL == "" {
		return nil
	}
	token := os.Getenv(c.TokenEnv)
	if token == "" {
		return nil
	}
	key, err := fetchLiteLLMKey(ctx, c.BaseURL, token)
	if err != nil {
		return nil
	}
	file := filepath.Join(dir, "litellm.json")
	var st liteLLMState
	if raw, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(raw, &st)
	}
	before := st
	u := liteLLMUsage(c, key, &st, time.Now())
	if st != before {
		save(file, st)
	}
	return u
}
