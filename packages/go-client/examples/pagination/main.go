// Cursor pagination over GET /api/v1/contracts using the SDK's page iterator,
// including how to checkpoint a walk and resume it later.
//
// Run against a live server:
//
//	SOROLENS_API_URL=https://api.sorolens.xyz go run ./examples/pagination
//
// Without SOROLENS_API_URL the example serves canned pages through
// httptest.Server and asserts both walks offline (that is what CI runs).
//
// Checkpointing: save a cursor only at a page boundary. NextCursor() points
// past the whole page that was just fetched, so saving it while items from
// that page are still unprocessed would skip them on resume. Reading whole
// pages with NextPage() and saving NextCursor() after each one gives a token
// that resumes with neither gaps nor duplicates.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"

	"github.com/sorolens/go-client/internal/client"
)

func page(w http.ResponseWriter, contracts []client.Contract, nextCursor string) {
	writeJSON(w, http.StatusOK, map[string]any{
		"contracts":   contracts,
		"next_cursor": nextCursor,
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write response: %v", err)
	}
}

func contract(id, network, label, status string) client.Contract {
	return client.Contract{
		Id:              id,
		Network:         network,
		Label:           label,
		WasmHash:        "9d3f2a1b4c5d6e7f8091a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d5e6f7",
		CreatedAtLedger: 51234,
		Status:          client.ContractStatus(status),
		Tags:            []string{"prod"},
	}
}

// offlinePages is the canned listing: five contracts in pages of two.
var offlinePages = map[string]struct {
	contracts  []client.Contract
	nextCursor string
}{
	"": {[]client.Contract{
		contract("CDLZFC3SYJYDZT7K67VZ75HPJVIEUVNIXF47ZG2FB2RMQQVU2HHGCYSC", "testnet", "counter", "active"),
		contract("CBECJ5JYFLYQZQWZMFIIWOJHTBLXEWQOGXFVN5BPOVQTQFSXJPWBBV6", "mainnet", "watchdog", "backfilling"),
	}, "page-2"},
	"page-2": {[]client.Contract{
		contract("CAQYAADZS2Y4XG4FWKF6MUNQCVKJXHVQEBDGV2Y4XG4FWKF6MUNQCWEB", "futurenet", "vault", "active"),
		contract("CCJZ5DGASBWQXR5MPFCJXMBI333XE5U3FSJTNQU7RIKE3P5GN2K2WYD5", "testnet", "oracle", "active"),
	}, "page-3"},
	"page-3": {[]client.Contract{
		contract("CDOFW7HNKLUZRLFZST4EW7V3AV4JI5IHMT6BPXXSY2IEFZ4NE5TWU2P4", "mainnet", "escrow", "active"),
	}, ""},
}

func offlineServer() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/contracts", func(w http.ResponseWriter, r *http.Request) {
		p, ok := offlinePages[r.URL.Query().Get("cursor")]
		if !ok {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error": map[string]string{"code": "INVALID_INPUT", "message": "unknown cursor"},
			})
			return
		}
		page(w, p.contracts, p.nextCursor)
	})
	return httptest.NewServer(mux)
}

// walkAll lists every contract with one iterator.
func walkAll(ctx context.Context, c *client.ApiClient, limit int) ([]string, error) {
	l := client.Limit(limit)
	it := c.IterateContracts(ctx, &client.ListContractsParams{Limit: &l})
	var ids []string
	for it.Next() {
		ids = append(ids, it.Item().Id)
	}
	return ids, it.Err()
}

// walkUntilCheckpoint reads up to pages whole pages and returns their IDs plus
// the cursor to resume from. The cursor is taken only after a full page has
// been processed; it is "" when the listing ended first.
func walkUntilCheckpoint(ctx context.Context, c *client.ApiClient, limit, pages int) (ids []string, checkpoint string, err error) {
	l := client.Limit(limit)
	it := c.IterateContracts(ctx, &client.ListContractsParams{Limit: &l})
	for n := 0; n < pages && it.HasMore(); n++ {
		items, err := it.NextPage()
		if err != nil {
			return nil, "", err
		}
		for _, item := range items {
			ids = append(ids, item.Id) // process the page before checkpointing
		}
		checkpoint = it.NextCursor()
	}
	return ids, checkpoint, nil
}

// resumeFrom lists the rest of the contracts with a fresh iterator that starts
// at a saved checkpoint, as a restarted process would.
func resumeFrom(ctx context.Context, c *client.ApiClient, limit int, checkpoint string) ([]string, error) {
	if checkpoint == "" {
		return nil, nil // the first walk already reached the end
	}
	l := client.Limit(limit)
	it := c.IterateContracts(ctx, &client.ListContractsParams{Limit: &l, Cursor: &checkpoint})
	var ids []string
	for it.Next() {
		ids = append(ids, it.Item().Id)
	}
	return ids, it.Err()
}

// checkResume reports a gap or duplicate between before+after and the full walk.
func checkResume(all, before, after []string) error {
	seen := map[string]bool{}
	resumed := append(append([]string{}, before...), after...)
	for _, id := range resumed {
		if seen[id] {
			return fmt.Errorf("duplicate after resume: %s", id)
		}
		seen[id] = true
	}
	if len(resumed) != len(all) {
		return fmt.Errorf("resume saw %d contracts, full walk saw %d", len(resumed), len(all))
	}
	for i := range all {
		if resumed[i] != all[i] {
			return fmt.Errorf("position %d: resume saw %s, full walk saw %s", i, resumed[i], all[i])
		}
	}
	return nil
}

func main() {
	ctx := context.Background()
	live := os.Getenv("SOROLENS_API_URL")

	baseURL := live
	if baseURL == "" {
		srv := offlineServer()
		defer srv.Close()
		baseURL = srv.URL
	}

	c, err := client.New(baseURL, os.Getenv("SOROLENS_API_KEY"), nil)
	if err != nil {
		log.Fatalf("create client: %v", err)
	}

	const limit = 2

	// 1. Walk every page with one iterator.
	all, err := walkAll(ctx, c, limit)
	if err != nil {
		log.Fatalf("iterate contracts: %v", err)
	}
	for _, id := range all {
		fmt.Println(id)
	}
	fmt.Printf("paginated through %d contracts\n", len(all))

	// 2. Stop after the first full page, save its cursor, then resume with a
	// fresh iterator from that checkpoint.
	before, checkpoint, err := walkUntilCheckpoint(ctx, c, limit, 1)
	if err != nil {
		log.Fatalf("walk to checkpoint: %v", err)
	}
	fmt.Printf("before checkpoint (%d): %v\n", len(before), before)
	fmt.Printf("checkpoint cursor: %q\n", checkpoint)

	after, err := resumeFrom(ctx, c, limit, checkpoint)
	if err != nil {
		log.Fatalf("resume from checkpoint: %v", err)
	}
	fmt.Printf("after checkpoint (%d): %v\n", len(after), after)

	if err := checkResume(all, before, after); err != nil {
		log.Fatal(err)
	}
	fmt.Println("resumed with no gaps or duplicates")

	if live == "" {
		if len(all) != 5 {
			log.Fatalf("expected 5 contracts across 3 pages, got %d", len(all))
		}
		if len(before) != limit || checkpoint != "page-2" {
			log.Fatalf("expected a checkpoint after one full page, got %d items and cursor %q", len(before), checkpoint)
		}
	}
}
