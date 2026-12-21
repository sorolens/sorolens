package client_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sorolens/sorolens/cli/internal/client"
)

// storagePages serves one canned storage response per request cursor. A cursor
// with no page answers 500. It records every cursor requested.
func storagePages(t *testing.T, pages map[string]client.StorageResponse, requested *[]string) *client.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cursor := r.URL.Query().Get("cursor")
		*requested = append(*requested, cursor)
		page, ok := pages[cursor]
		if !ok || len(*requested) > len(pages)+1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(page)
	}))
	t.Cleanup(srv.Close)
	return client.New(srv.URL, 5*time.Second)
}

func storagePage(next string, keys ...string) client.StorageResponse {
	page := client.StorageResponse{NextCursor: next}
	for _, k := range keys {
		page.Storage = append(page.Storage, client.StorageEntry{KeyXDR: k})
	}
	return page
}

func TestGetStorageFollowsCursors(t *testing.T) {
	// The cursor holds characters that must be escaped in a query string.
	const next = "a+b/c=&d"
	var requested []string
	c := storagePages(t, map[string]client.StorageResponse{
		"":   storagePage(next, "k1", "k2"),
		next: storagePage("", "k3"),
	}, &requested)

	entries, err := c.GetStorage(context.Background(), "CTEST")
	if err != nil {
		t.Fatalf("GetStorage: %v", err)
	}
	var keys []string
	for _, e := range entries {
		keys = append(keys, e.KeyXDR)
	}
	if got := strings.Join(keys, ","); got != "k1,k2,k3" {
		t.Errorf("keys = %q, want k1,k2,k3", got)
	}
	if len(requested) != 2 || requested[1] != next {
		t.Errorf("requested cursors = %q", requested)
	}
}

func TestGetStorageSecondPageFailureReturnsNoEntries(t *testing.T) {
	var requested []string
	c := storagePages(t, map[string]client.StorageResponse{
		"": storagePage("missing", "k1"),
	}, &requested)

	entries, err := c.GetStorage(context.Background(), "CTEST")
	var apiErr *client.SorolensError
	if !errors.As(err, &apiErr) || !strings.Contains(err.Error(), "page 2") {
		t.Fatalf("err = %v, want a page 2 API error", err)
	}
	if entries != nil {
		t.Errorf("entries = %v, want none", entries)
	}
}

func TestGetStorageRepeatedCursorStops(t *testing.T) {
	var requested []string
	c := storagePages(t, map[string]client.StorageResponse{
		"":  storagePage("a", "k1"),
		"a": storagePage("b", "k2"),
		"b": storagePage("a", "k3"),
	}, &requested)

	entries, err := c.GetStorage(context.Background(), "CTEST")
	if err == nil || !strings.Contains(err.Error(), "repeated cursor") {
		t.Fatalf("err = %v, want repeated cursor", err)
	}
	if entries != nil {
		t.Errorf("entries = %v, want none", entries)
	}
	if len(requested) != 3 {
		t.Errorf("requests = %d, want 3", len(requested))
	}
}
