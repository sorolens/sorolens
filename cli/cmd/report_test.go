package cmd

import (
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

// TestReportCommandPDFSavesFixtureByteForByte covers issue #1018's primary
// acceptance criterion: the fixture PDF body is written to disk unchanged.
func TestReportCommandPDFSavesFixtureByteForByte(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	fixture := []byte("%PDF-1.4\n%fixture-pdf-body\n%%EOF")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("format"); got != "pdf" {
			t.Errorf("format query: got %q, want pdf", got)
		}
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "report.pdf")
	rootCmd.SetArgs([]string{"report", contractID, "--month", "2026-02", "--api-url", srv.URL, "--pdf", dest})
	_, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read saved pdf: %v", err)
	}
	if string(got) != string(fixture) {
		t.Fatalf("saved pdf: got %q, want %q (byte-for-byte)", got, fixture)
	}
}

// TestReportCommandPDFRefusesToOverwriteWithoutForce covers the
// non-destructive requirement: an existing destination is left untouched
// unless --force is passed.
func TestReportCommandPDFRefusesToOverwriteWithoutForce(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF-1.4\nnew-body\n%%EOF"))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "report.pdf")
	existing := []byte("pre-existing file, must survive")
	if err := os.WriteFile(dest, existing, 0o600); err != nil {
		t.Fatalf("seed existing file: %v", err)
	}

	rootCmd.SetArgs([]string{"report", contractID, "--month", "2026-02", "--api-url", srv.URL, "--pdf", dest})
	_, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err == nil {
		t.Fatal("expected error when destination already exists, got nil")
	}
	if !strings.Contains(err.Error(), "--force") {
		t.Errorf("error should mention --force, got: %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read dest: %v", err)
	}
	if string(got) != string(existing) {
		t.Fatalf("existing file was modified: got %q, want %q", got, existing)
	}
}

// TestReportCommandPDFForceOverwrites covers the --force escape hatch.
func TestReportCommandPDFForceOverwrites(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	fixture := []byte("%PDF-1.4\nreplacement-body\n%%EOF")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "report.pdf")
	if err := os.WriteFile(dest, []byte("old"), 0o600); err != nil {
		t.Fatalf("seed existing file: %v", err)
	}

	rootCmd.SetArgs([]string{"report", contractID, "--month", "2026-02", "--api-url", srv.URL, "--pdf", dest, "--force"})
	_, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read dest: %v", err)
	}
	if string(got) != string(fixture) {
		t.Fatalf("got %q, want %q", got, fixture)
	}
}

// TestReportCommandPDFErrorLeavesNoPartialFile covers the "a JSON error
// leaves no partial PDF" acceptance criterion: when the API returns a JSON
// error envelope instead of a PDF, no file is created at the destination.
func TestReportCommandPDFErrorLeavesNoPartialFile(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{"code": "INTERNAL", "message": "failed to render PDF"},
		})
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "report.pdf")
	rootCmd.SetArgs([]string{"report", contractID, "--month", "2026-02", "--api-url", srv.URL, "--pdf", dest})
	_, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("expected no file at %s, stat error: %v", dest, statErr)
	}
}

// TestReportCommandTerminalModeStillWorks is a guard against a regression in
// the existing non-PDF (stdout) path while adding --pdf.
func TestReportCommandTerminalModeStillWorks(t *testing.T) {
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("format"); got != "json" {
			t.Errorf("format query: got %q, want json", got)
		}
		resp := client.ContractReport{ContractID: contractID, Month: "2026-02", UptimePct: 99.99, TotalChecks: 100, HealthyChecks: 99}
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
	if !strings.Contains(out, "99.99%") {
		t.Errorf("output missing uptime, got:\n%s", out)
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
