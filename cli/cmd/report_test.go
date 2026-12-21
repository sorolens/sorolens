package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestReportPDFSaveAndErrorHandling(t *testing.T) {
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
