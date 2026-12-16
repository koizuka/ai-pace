package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFetchLiteLLMKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/key/info" || r.Header.Get("Authorization") != "Bearer sk-test" {
			http.Error(w, "denied", http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"info":{"spend":1.25,"max_budget":51.25}}`))
	}))
	defer srv.Close()
	key, err := fetchLiteLLMKey(context.Background(), srv.URL, "sk-test")
	if err != nil || key.Spend != 1.25 || key.MaxBudget == nil || *key.MaxBudget != 51.25 {
		t.Fatalf("got %+v, %v", key, err)
	}
	if _, err := fetchLiteLLMKey(context.Background(), srv.URL, "wrong"); err == nil {
		t.Fatal("expected an error for a rejected key")
	}
}

func TestFetchLiteLLMKeyDoesNotFollowRedirects(t *testing.T) {
	leaked := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("Authorization") != ""
		w.Write([]byte(`{"info":{"spend":1,"max_budget":2}}`))
	}))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/key/info", http.StatusFound)
	}))
	defer srv.Close()
	if _, err := fetchLiteLLMKey(context.Background(), srv.URL, "sk-test"); err == nil {
		t.Fatal("expected an error for a redirect")
	}
	if leaked {
		t.Fatal("the key was sent to the redirect target")
	}
}

func TestLiteLLMEndpointKeepsQueryAndDropsFragment(t *testing.T) {
	for base, want := range map[string]string{
		"https://gateway.example.com":                   "https://gateway.example.com/key/info",
		"https://gateway.example.com/proxy/":            "https://gateway.example.com/proxy/key/info",
		"https://gateway.example.com?tenant=1":          "https://gateway.example.com/key/info?tenant=1",
		"https://gateway.example.com/proxy?tenant=1#ui": "https://gateway.example.com/proxy/key/info?tenant=1",
		"https://gateway.example.com/a%2Fb":             "https://gateway.example.com/a%2Fb/key/info",
	} {
		if got, err := liteLLMEndpoint(base); err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", base, got, err, want)
		}
	}
}

func TestLiteLLMEndpointRequiresHTTPS(t *testing.T) {
	for base, ok := range map[string]bool{
		"https://gateway.example.com":  true,
		"https://gateway.example.com/": true,
		"http://127.0.0.1:4000":        true,
		"http://localhost:4000":        true,
		"http://gateway.example.com":   false,
		"gateway.example.com":          false,
	} {
		if _, err := liteLLMEndpoint(base); (err == nil) != ok {
			t.Errorf("%s: err=%v, want ok=%v", base, err, ok)
		}
	}
}

func TestLiteLLMUsagePeriod(t *testing.T) {
	budget := 50.0
	c := LiteLLMConfig{PeriodBudget: &budget}
	limit := func(v float64) *float64 { return &v }
	t0 := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	var st liteLLMState

	// First sight: usage is known from the remaining budget, but the period start is not.
	u := liteLLMUsage(c, liteLLMKey{196.9, limit(245.65)}, &st, t0)
	if got := u.Primary.UsedPercent; got < 2.4 || got > 2.6 {
		t.Fatalf("used %.2f%%, want about 2.5%%", got)
	}
	if !u.Primary.ResetsAt.IsZero() || u.Primary.WindowMinutes != 0 {
		t.Fatalf("expected no pace data before a period start is observed: %+v", u.Primary)
	}

	// A max_budget top-up marks a new period.
	t1 := t0.Add(9 * time.Hour)
	u = liteLLMUsage(c, liteLLMKey{210, limit(260)}, &st, t1)
	if !st.PeriodStart.Equal(t1) || !u.Primary.ResetsAt.Equal(t1.Add(24*time.Hour)) || u.Primary.WindowMinutes != 1440 {
		t.Fatalf("state %+v window %+v", st, u.Primary)
	}
	if u.Primary.UsedPercent != 0 {
		t.Fatalf("used %.2f%%, want 0", u.Primary.UsedPercent)
	}

	// Without another top-up, periods are assumed to repeat.
	t2 := t1.Add(50 * time.Hour)
	u = liteLLMUsage(c, liteLLMKey{215, limit(260)}, &st, t2)
	if want := t1.Add(72 * time.Hour); !u.Primary.ResetsAt.Equal(want) {
		t.Fatalf("resets at %v, want %v", u.Primary.ResetsAt, want)
	}
	if u.Primary.UsedPercent != 10 {
		t.Fatalf("used %.2f%%, want 10", u.Primary.UsedPercent)
	}
}

func TestLiteLLMUsageWithoutPeriodBudget(t *testing.T) {
	var st liteLLMState
	max := 200.0
	u := liteLLMUsage(LiteLLMConfig{}, liteLLMKey{50, &max}, &st, time.Now())
	if u.Primary.UsedPercent != 25 || !u.Primary.ResetsAt.IsZero() {
		t.Fatalf("got %+v", u.Primary)
	}
	if liteLLMUsage(LiteLLMConfig{}, liteLLMKey{50, nil}, &st, time.Now()) != nil {
		t.Fatal("a key without max_budget has nothing to show")
	}
}
