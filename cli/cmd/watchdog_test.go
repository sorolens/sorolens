package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sorolens/sorolens/cli/internal/client"
)

func TestWatchdogStatusLastCheckAge(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	recent := now.Add(-10 * time.Minute)
	future := now.Add(5 * time.Minute)
	zero := time.Time{}

	tests := []struct {
		name          string
		lastCheck     *time.Time
		wantAge       string
		wantLastCheck string
	}{
		{
			name:          "recent check",
			lastCheck:     &recent,
			wantAge:       "10m ago",
			wantLastCheck: recent.Format(time.RFC3339),
		},
		{
			name:          "missing check",
			lastCheck:     nil,
			wantAge:       "unknown",
			wantLastCheck: "never",
		},
		{
			name:          "zero check",
			lastCheck:     &zero,
			wantAge:       "unknown",
			wantLastCheck: zero.Format(time.RFC3339),
		},
		{
			name:          "future check",
			lastCheck:     &future,
			wantAge:       "just now",
			wantLastCheck: future.Format(time.RFC3339),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pairs := watchdogStatusPairs(client.MonitoredContract{LastCheck: tc.lastCheck}, now)

			age, ok := pairValue(pairs, "Last Check Age")
			if !ok {
				t.Fatalf("Last Check Age row missing from %v", pairs)
			}
			if age != tc.wantAge {
				t.Errorf("Last Check Age = %q, want %q", age, tc.wantAge)
			}

			lastCheck, ok := pairValue(pairs, "Last Check")
			if !ok {
				t.Fatalf("Last Check row missing from %v", pairs)
			}
			if lastCheck != tc.wantLastCheck {
				t.Errorf("Last Check = %q, want %q", lastCheck, tc.wantLastCheck)
			}
		})
	}
}

func TestFormatLastCheckAgeBoundaries(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		elapsed time.Duration
		want    string
	}{
		{name: "seconds", elapsed: 30 * time.Second, want: "just now"},
		{name: "one minute", elapsed: time.Minute, want: "1m ago"},
		{name: "minutes", elapsed: 59 * time.Minute, want: "59m ago"},
		{name: "one hour", elapsed: time.Hour, want: "1h ago"},
		{name: "hours", elapsed: 23 * time.Hour, want: "23h ago"},
		{name: "one day", elapsed: 24 * time.Hour, want: "1d ago"},
		{name: "days", elapsed: 49 * time.Hour, want: "2d ago"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lastCheck := now.Add(-tc.elapsed)
			if got := formatLastCheckAge(&lastCheck, now); got != tc.want {
				t.Errorf("formatLastCheckAge() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWatchdogStatusJSONFieldsUnchanged(t *testing.T) {
	lastCheck := time.Date(2026, 12, 20, 11, 55, 0, 0, time.UTC)
	mc := client.MonitoredContract{
		ContractID:    "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		Network:       "testnet",
		Name:          "vault",
		Owner:         "GAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAWHF",
		Status:        "Healthy",
		LastCheck:     &lastCheck,
		CheckInterval: 60,
		RegisteredAt:  time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2026, 12, 20, 11, 55, 0, 0, time.UTC),
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/watchdog/contracts/"+mc.ContractID {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(mc)
	}))
	defer srv.Close()

	rootCmd.SetArgs([]string{"watchdog", "status", mc.ContractID, "--api-url", srv.URL, "--json"})
	out, err := captureOutput(t, rootCmd.Execute)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not a JSON object: %v\n%s", err, out)
	}

	wantKeys := []string{
		"contract_id",
		"network",
		"name",
		"owner",
		"status",
		"last_check",
		"check_interval",
		"registered_at",
		"updated_at",
	}
	if len(got) != len(wantKeys) {
		t.Errorf("JSON has %d fields, want %d: %v", len(got), len(wantKeys), got)
	}
	for _, key := range wantKeys {
		if _, ok := got[key]; !ok {
			t.Errorf("JSON is missing %q: %v", key, got)
		}
	}
	if _, ok := got["last_check_age"]; ok {
		t.Error("JSON should not include the human-readable last_check_age field")
	}

	var gotLastCheck time.Time
	if err := json.Unmarshal(got["last_check"], &gotLastCheck); err != nil {
		t.Fatalf("last_check is not an RFC3339 timestamp: %v", err)
	}
	if !gotLastCheck.Equal(lastCheck) {
		t.Errorf("last_check = %s, want %s", gotLastCheck, lastCheck)
	}
}

func pairValue(pairs [][]string, key string) (string, bool) {
	for _, pair := range pairs {
		if len(pair) > 1 && pair[0] == key {
			return pair[1], true
		}
	}
	return "", false
}
