package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Sources []string `toml:"sources,omitempty"`
	Display struct {
		Width     int      `toml:"width"`
		Providers []string `toml:"providers"`
	} `toml:"display"`
	Copilot struct {
		Limit *float64 `toml:"monthly_budget_usd,omitempty"`
	} `toml:"copilot"`
	LiteLLM LiteLLMConfig `toml:"litellm"`
}

func settings(dir string, now time.Time, limit, spent float64) (Config, Budget) {
	var cfg Config
	cfg.Display.Width = 22
	cfg.Display.Providers = []string{}
	file := filepath.Join(dir, "config.toml")
	manual := filepath.Join(dir, "manual.json")
	var b Budget
	_, err := os.Stat(file)
	migrate := os.IsNotExist(err)
	read := manual
	if migrate {
		read = filepath.Join(dir, "copilot.json")
	} else {
		check(err)
		meta, e := toml.DecodeFile(file, &cfg)
		check(e)
		if unknown := meta.Undecoded(); len(unknown) > 0 {
			check(fmt.Errorf("unknown config keys: %v", unknown))
		}
	}
	raw, e := os.ReadFile(read)
	if e == nil {
		check(json.Unmarshal(raw, &b))
	} else if !os.IsNotExist(e) {
		check(e)
	}
	if migrate {
		cfg.Copilot.Limit = b.Limit
		if raw, err := os.ReadFile(manual); err == nil {
			b = Budget{}
			check(json.Unmarshal(raw, &b))
		} else if !os.IsNotExist(err) {
			check(err)
		}
	}
	key := now.UTC().Format("2006-01")
	if b.Month != key {
		b.Spent = nil
		b.Month = key
	}
	if spent >= 0 {
		b.Spent = &spent
	}
	if limit >= 0 {
		cfg.Copilot.Limit = &limit
	}
	if v := cfg.Copilot.Limit; v != nil && (*v < 0 || math.IsNaN(*v) || math.IsInf(*v, 0)) {
		check(fmt.Errorf("invalid monthly_budget_usd"))
	}
	if v := cfg.LiteLLM.PeriodBudget; v != nil && (*v <= 0 || math.IsNaN(*v) || math.IsInf(*v, 0)) {
		check(fmt.Errorf("invalid litellm.period_budget_usd"))
	}
	if cfg.LiteLLM.PeriodHours < 0 {
		check(fmt.Errorf("invalid litellm.period_hours"))
	}
	if cfg.Display.Width < 5 || cfg.Display.Width > 80 {
		check(fmt.Errorf("display.width must be 5-80"))
	}
	b.Limit = nil
	if spent >= 0 || migrate && limit >= 0 && b.Spent != nil {
		save(manual, b)
	}
	if limit >= 0 {
		var buf bytes.Buffer
		if len(cfg.Sources) == 0 {
			buf.WriteString(sourceTemplate)
		}
		check(toml.NewEncoder(&buf).Encode(cfg))
		writeFile(file, buf.Bytes())
	}
	b.Limit = cfg.Copilot.Limit
	return cfg, b
}
