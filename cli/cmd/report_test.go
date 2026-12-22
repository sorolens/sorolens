package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sorolens/sorolens/cli/internal/client"
)

func TestReportCommandSuccess(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/reports/"+contractID {
			http.NotFound(w, r)
			return
		}
		if got := r.URL.Query().Get("month"); got != "2026-02" {
			t.Errorf("month query: got %q, want 2026-02", got)
		}
		resp := client.ContractReport{
			ContractID:    contractID,
			Month:         "2026-02",
			UptimePct:     99.98,
			TotalChecks:   5000,
			HealthyChecks: 4999,
			Incidents:     1,
			MTTRSeconds:   45.5,
			Signed:        true,
			Signature:     "123456",
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	rootCmd.SetArgs([]string{"report", contractID, "--month", "2026-02", "--api-url", srv.URL, "--no-color"})
	out, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !strings.Contains(out, "99.98%") {
		t.Errorf("output missing uptime, got:\n%s", out)
	}
	if !strings.Contains(out, "Met (>=99.9%)") {
		t.Errorf("output missing SLA status, got:\n%s", out)
	}
	if !strings.Contains(out, "2026-02") {
		t.Errorf("output missing month, got:\n%s", out)
	}
}

func TestReportCommandJSON(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := client.ContractReport{
			ContractID:    contractID,
			Month:         "2026-02",
			UptimePct:     99.90,
			TotalChecks:   1000,
			HealthyChecks: 999,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	rootCmd.SetArgs([]string{"report", contractID, "--month", "2026-02", "--api-url", srv.URL, "--json"})
	out, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	var parsed client.ContractReport
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &parsed); err != nil {
		t.Fatalf("invalid json output: %v\nOutput: %s", err, out)
	}
	if parsed.ContractID != contractID || parsed.Month != "2026-02" {
		t.Errorf("unexpected parsed report: %+v", parsed)
	}
}

func TestReportCommandInvalidMonthFormat(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	rootCmd.SetArgs([]string{"report", contractID, "--month", "invalid-month", "--api-url", "http://localhost:1"})
	_, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err == nil {
		t.Fatal("expected error for invalid month format, got nil")
	}
	if !strings.Contains(err.Error(), "must be YYYY-MM") {
		t.Errorf("expected error message to mention YYYY-MM, got: %v", err)
	}
}

func TestReportCommandErrorNon2xx(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotImplemented)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{
				"code":    "NOT_IMPLEMENTED",
				"message": "sla reporting not supported by this deployment",
			},
		})
	}))
	defer srv.Close()

	rootCmd.SetArgs([]string{"report", contractID, "--month", "2026-02", "--api-url", srv.URL})
	_, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestReportPDFSaveAndErrorHandling(t *testing.T) {
	t.Cleanup(func() { reportOut = "" })
	fixturePDF := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/reports/CABC" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("format") == "pdf" {
			if r.URL.Query().Get("month") == "2026-01" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"BAD_REQUEST","message":"invalid month"}`))
				return
			}
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(fixturePDF)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"contract_id":"CABC","month":"2026-02","total_checks":10,"healthy_checks":10,"uptime_pct":100}`))
	}))
	defer srv.Close()

	prevURL := globalConfig.APIURL
	globalConfig.APIURL = srv.URL
	defer func() { globalConfig.APIURL = prevURL }()

	// 1. Fixture PDF is saved byte-for-byte.
	outFile := filepath.Join(t.TempDir(), "report.pdf")
	rootCmd.SetArgs([]string{"report", "CABC", "--api-url", srv.URL, "--month", "2026-02", "--out", outFile})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("expected PDF save to succeed, got: %v", err)
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read saved PDF: %v", err)
	}
	if !bytes.Equal(got, fixturePDF) {
		t.Fatalf("saved PDF mismatch: got %q, want %q", got, fixturePDF)
	}

	// 2. Existing file is not overwritten silently.
	rootCmd.SetArgs([]string{"report", "CABC", "--api-url", srv.URL, "--month", "2026-02", "--out", outFile})
	if err := rootCmd.Execute(); err == nil {
		t.Fatal("expected error when output file already exists")
	}

	// 3. JSON error leaves no partial PDF.
	errFile := filepath.Join(t.TempDir(), "err.pdf")
	rootCmd.SetArgs([]string{"report", "CABC", "--api-url", srv.URL, "--month", "2026-01", "--out", errFile})
	if err := rootCmd.Execute(); err == nil {
		t.Fatal("expected error on JSON error response")
	}
	if _, err := os.Stat(errFile); !os.IsNotExist(err) {
		t.Fatalf("expected no partial PDF on error, stat err: %v", err)
	}

	// 4. Existing terminal mode still works.
	rootCmd.SetArgs([]string{"report", "CABC", "--api-url", srv.URL, "--month", "2026-02", "--out", ""})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("expected terminal mode to succeed, got: %v", err)
	}
}

func TestReportHelp(t *testing.T) {
	rootCmd.SetArgs([]string{"report", "--help"})
	out, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !strings.Contains(out, "monthly service-level agreement") {
		t.Errorf("output missing long description: %s", out)
	}
	if !strings.Contains(out, "--month string") {
		t.Errorf("output missing --month flag description: %s", out)
	}
}
