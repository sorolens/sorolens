package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sorolens/sorolens/cli/internal/client"
)

func TestSnapshotCommandSuccessWithLedger(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/contracts/"+contractID+"/snapshot" {
			http.NotFound(w, r)
			return
		}
		if got := r.URL.Query().Get("ledger"); got != "12345" {
			t.Errorf("ledger query: got %q, want 12345", got)
		}
		resp := client.ContractSnapshot{
			ContractID:         contractID,
			Network:            "testnet",
			Ledger:             12345,
			FirstTrackedLedger: 1000,
			Storage: []client.StorageEntry{
				{
					ContractID:      contractID,
					KeyXDR:          "AAAAFA==",
					Durability:      "persistent",
					LiveUntilLedger: 20000,
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	rootCmd.SetArgs([]string{"snapshot", contractID, "--ledger", "12345", "--api-url", srv.URL, "--no-color"})
	out, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !strings.Contains(out, "12345") {
		t.Errorf("output missing ledger 12345, got:\n%s", out)
	}
	if !strings.Contains(out, "persistent") {
		t.Errorf("output missing durability, got:\n%s", out)
	}
}

func TestSnapshotCommandSuccessCurrentExport(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/contracts/"+contractID+"/snapshot.json" {
			http.NotFound(w, r)
			return
		}
		resp := client.ContractSnapshotExport{
			SchemaVersion: 1,
			ContractID:    contractID,
			Network:       "testnet",
			Ledger:        54321,
			Storage: []client.StorageEntry{
				{
					ContractID:      contractID,
					KeyXDR:          "BBBBFA==",
					Durability:      "instance",
					LiveUntilLedger: 30000,
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	rootCmd.SetArgs([]string{"snapshot", contractID, "--api-url", srv.URL, "--no-color"})
	out, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !strings.Contains(out, "54321") {
		t.Errorf("output missing ledger 54321, got:\n%s", out)
	}
	if !strings.Contains(out, "instance") {
		t.Errorf("output missing durability, got:\n%s", out)
	}
}

func TestSnapshotCommandJSON(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := client.ContractSnapshot{
			ContractID: contractID,
			Network:    "testnet",
			Ledger:     12345,
			Storage: []client.StorageEntry{
				{ContractID: contractID, KeyXDR: "AAAAFA==", Durability: "persistent", LiveUntilLedger: 20000},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	rootCmd.SetArgs([]string{"snapshot", contractID, "--ledger", "12345", "--api-url", srv.URL, "--json"})
	out, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	var parsed client.ContractSnapshot
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &parsed); err != nil {
		t.Fatalf("invalid json output: %v\nOutput: %s", err, out)
	}
	if parsed.ContractID != contractID || parsed.Ledger != 12345 {
		t.Errorf("unexpected parsed snapshot: %+v", parsed)
	}
}

func TestSnapshotCommandErrorNon2xx(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{
				"code":    "NOT_FOUND",
				"message": "contract not found",
			},
		})
	}))
	defer srv.Close()

	rootCmd.SetArgs([]string{"snapshot", contractID, "--api-url", srv.URL})
	_, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestSnapshotCommandMissingArgument(t *testing.T) {
	rootCmd.SetArgs([]string{"snapshot"})
	_, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err == nil {
		t.Fatal("expected error when contract-id argument is missing, got nil")
	}
}

func TestSnapshotHelp(t *testing.T) {
	rootCmd.SetArgs([]string{"snapshot", "--help"})
	out, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !strings.Contains(out, "snapshot of a contract's storage entries and state") {
		t.Errorf("output missing long description: %s", out)
	}
	if !strings.Contains(out, "--ledger uint32") {
		t.Errorf("output missing --ledger flag description: %s", out)
	}
}

const snapshotSummaryContractID = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// newSnapshotSummaryServer serves a fixed current snapshot export whose rows
// are easy to spot if they leak into summary output.
func newSnapshotSummaryServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/contracts/"+snapshotSummaryContractID+"/snapshot.json" {
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"schema_version": 1,
			"contract_id": "` + snapshotSummaryContractID + `",
			"network": "testnet",
			"ledger": 54321,
			"storage": [
				{"key_xdr": "KEYXDR1=", "durability": "persistent", "live_until_ledger": 30000},
				{"key_xdr": "KEYXDR2=", "durability": "persistent", "live_until_ledger": 30001}
			],
			"events": [{"id": "evt-9", "ledger": 54000}],
			"summary": {
				"storage_count": 2,
				"event_count": 1,
				"first_tracked_ledger": 1000,
				"last_event_id": "evt-9",
				"last_event_ledger": 54000,
				"storage_truncated": true
			}
		}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runSnapshotArgs(t *testing.T, args ...string) (string, error) {
	t.Helper()
	rootCmd.SetArgs(append([]string{"snapshot", snapshotSummaryContractID, "--no-color"}, args...))
	return captureOutput(t, rootCmd.Execute)
}

func TestSnapshotSummaryShowsCountsWithoutRows(t *testing.T) {
	srv := newSnapshotSummaryServer(t)
	out, err := runSnapshotArgs(t, "--summary", "--api-url", srv.URL)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	// Collapse column padding so the assertions pin label and value together.
	got := strings.Join(strings.Fields(out), " ")
	for _, want := range []string{"54321", "Storage Entries 2 (truncated)", "Recent Events 1", "evt-9 (ledger 54000)"} {
		if !strings.Contains(got, want) {
			t.Errorf("summary missing %q, got:\n%s", want, out)
		}
	}
	for _, row := range []string{"KEYXDR", "Key Hash", "persistent"} {
		if strings.Contains(out, row) {
			t.Errorf("summary leaked row data %q, got:\n%s", row, out)
		}
	}
}

func TestSnapshotSummaryJSONOmitsRows(t *testing.T) {
	srv := newSnapshotSummaryServer(t)
	out, err := runSnapshotArgs(t, "--summary", "--json", "--api-url", srv.URL)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("invalid json output: %v\nOutput: %s", err, out)
	}
	summary, ok := doc["summary"].(map[string]any)
	if !ok || summary["storage_count"] != float64(2) || summary["event_count"] != float64(1) {
		t.Errorf("unexpected summary: %v", doc["summary"])
	}
	for _, key := range []string{"storage", "events"} {
		if _, ok := doc[key]; ok {
			t.Errorf("summary JSON must not contain %q", key)
		}
	}
}

func TestSnapshotSummaryRejectsLedger(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s", r.URL)
	}))
	defer srv.Close()
	_, err := runSnapshotArgs(t, "--summary", "--ledger", "123", "--api-url", srv.URL)
	if err == nil || !strings.Contains(err.Error(), "summary") || !strings.Contains(err.Error(), "ledger") {
		t.Fatalf("expected a --summary/--ledger conflict error, got %v", err)
	}
}

func TestSnapshotWithoutSummaryStillPrintsRows(t *testing.T) {
	srv := newSnapshotSummaryServer(t)
	out, err := runSnapshotArgs(t, "--api-url", srv.URL)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !strings.Contains(out, "Key Hash") || strings.Count(out, "persistent") != 2 {
		t.Errorf("full snapshot output lost its storage rows, got:\n%s", out)
	}
}
