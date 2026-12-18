package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sorolens/sorolens/cli/internal/client"
)

func allPagesContract(id, label string) client.Contract {
	return client.Contract{
		ID: id, Network: "mainnet", Label: label, Status: "active",
		AddedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}
}

func TestContractsListAllPagesCombinesAndOrdersPages(t *testing.T) {
	t.Cleanup(func() { contractsAllPages = false })
	page1 := allPagesContract("CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "first")
	page2 := allPagesContract("CBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB", "second")

	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("cursor") {
		case "":
			requests.Add(1)
			_ = json.NewEncoder(w).Encode(client.ContractsResponse{
				Contracts: []client.Contract{page1}, NextCursor: "page-2",
			})
		case "page-2":
			requests.Add(1)
			_ = json.NewEncoder(w).Encode(client.ContractsResponse{
				Contracts: []client.Contract{page2},
			})
		default:
			t.Errorf("unexpected cursor %q", r.URL.Query().Get("cursor"))
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	rootCmd.SetArgs([]string{"contracts", "list", "--network", "mainnet", "--limit", "1", "--all-pages", "--json", "--api-url", srv.URL})
	out, err := captureOutput(t, rootCmd.Execute)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2", got)
	}
	var got []client.Contract
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if len(got) != 2 || got[0].ID != page1.ID || got[1].ID != page2.ID {
		t.Fatalf("contracts = %+v, want first then second", got)
	}
}

func TestContractsListAllPagesRepeatedCursorFails(t *testing.T) {
	t.Cleanup(func() { contractsAllPages = false })
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_ = json.NewEncoder(w).Encode(client.ContractsResponse{
			Contracts:  []client.Contract{allPagesContract("CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "loop")},
			NextCursor: "same-page",
		})
	}))
	defer srv.Close()

	rootCmd.SetArgs([]string{"contracts", "list", "--network", "mainnet", "--all-pages", "--json", "--api-url", srv.URL})
	_, err := captureOutput(t, rootCmd.Execute)
	if err == nil {
		t.Fatal("expected repeated cursor to fail")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "cursor") || !strings.Contains(strings.ToLower(err.Error()), "repeat") {
		t.Fatalf("error should explain the repeated cursor, got %v", err)
	}
	if got := requests.Load(); got > 2 {
		t.Fatalf("repeated cursor fetched %d pages, want at most 2", got)
	}
}

func TestContractsListDefaultStaysBounded(t *testing.T) {
	t.Cleanup(func() { contractsAllPages = false })
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Query().Get("cursor") != "" {
			t.Errorf("default command followed cursor %q", r.URL.Query().Get("cursor"))
		}
		_ = json.NewEncoder(w).Encode(client.ContractsResponse{
			Contracts: []client.Contract{
				allPagesContract("CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "one"),
				allPagesContract("CBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB", "two"),
			},
			NextCursor: "more",
		})
	}))
	defer srv.Close()

	rootCmd.SetArgs([]string{"contracts", "list", "--network", "mainnet", "--limit", "1", "--json", "--api-url", srv.URL})
	out, err := captureOutput(t, rootCmd.Execute)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("default command made %d requests, want 1", got)
	}
	var got []client.Contract
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("default command returned %d contracts, want 1", len(got))
	}
}
