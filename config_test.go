package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMigration(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	if err := os.WriteFile(filepath.Join(dir, "copilot.json"), []byte(`{"Month":"2026-12","Spent":3,"Limit":10}`), 0600); err != nil {
		t.Fatal(err)
	}
	_, b := settings(dir, now, -1, -1)
	if *b.Limit != 10 || *b.Spent != 3 {
		t.Fatal(b)
	}
	settings(dir, now, 20, -1)
	_, b = settings(dir, now.AddDate(0, 1, 0), -1, -1)
	if *b.Limit != 20 || b.Spent != nil {
		t.Fatal(b)
	}
}
func TestFirstCharge(t *testing.T) {
	data := []byte(`{"usageItems":[{"sku":"Copilot Premium Request","date":"2026-12-11T00:00:00Z","netAmount":1},{"sku":"Copilot Premium Request","date":"2026-12-10T07:16:18Z","netAmount":2},{"sku":"Copilot Premium Request","date":"2026-12-01T00:00:00Z","netAmount":0},{"sku":"Other","date":"2026-12-02T00:00:00Z","netAmount":1}]}`)
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	if firstCharge(data, now).Day() != 10 || !firstCharge(data, now.AddDate(0, 1, 0)).IsZero() {
		t.Fatal("wrong period")
	}
}
