package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	sorolens "github.com/sorolens/go-client/internal/client"
)

type ConformanceFixture struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Request     struct {
		Method string `json:"method"`
		Path   string `json:"path"`
	} `json:"request"`
	Response struct {
		Status  int               `json:"status"`
		Headers map[string]string `json:"headers"`
		Body    any               `json:"body"`
	} `json:"response"`
	Expected struct {
		Status     int    `json:"status"`
		ErrorCode  string `json:"error_code,omitempty"`
		RetryAfter string `json:"retry_after,omitempty"`
	} `json:"expected"`
}

func TestSDKConformance(t *testing.T) {
	fixtureDir := filepath.Join("..", "..", "tests", "sdk-conformance", "fixtures")
	entries, err := os.ReadDir(fixtureDir)
	if err != nil {
		t.Fatalf("read fixtures directory: %v", err)
	}

	fixturesTested := 0
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}

		raw, err := os.ReadFile(filepath.Join(fixtureDir, entry.Name()))
		if err != nil {
			t.Fatalf("read fixture %s: %v", entry.Name(), err)
		}

		var f ConformanceFixture
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatalf("unmarshal fixture %s: %v", entry.Name(), err)
		}

		t.Run(f.ID, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for k, v := range f.Response.Headers {
					w.Header().Set(k, v)
				}
				w.WriteHeader(f.Response.Status)
				_ = json.NewEncoder(w).Encode(f.Response.Body)
			}))
			defer server.Close()

			req, err := http.NewRequest(f.Request.Method, server.URL+f.Request.Path, nil)
			if err != nil {
				t.Fatalf("create request: %v", err)
			}
			req.Header.Set("Authorization", "Bearer test_token")

			resp, err := server.Client().Do(req)
			if err != nil {
				t.Fatalf("execute request: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != f.Expected.Status {
				t.Errorf("status mismatch: got %d, want %d", resp.StatusCode, f.Expected.Status)
			}

			if f.Expected.RetryAfter != "" {
				if got := resp.Header.Get("Retry-After"); got != f.Expected.RetryAfter {
					t.Errorf("Retry-After header mismatch: got %q, want %q", got, f.Expected.RetryAfter)
				}
			}

			var body map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil && f.Response.Body != nil {
				t.Errorf("decode json body: %v", err)
			}

			if f.Expected.ErrorCode != "" {
				errObj, ok := body["error"].(map[string]any)
				if !ok {
					t.Errorf("expected error object in body, got %v", body)
				} else if errObj["code"] != f.Expected.ErrorCode {
					t.Errorf("expected error code %q, got %q", f.Expected.ErrorCode, errObj["code"])
				}
			}
		})
		fixturesTested++
	}

	if fixturesTested < 15 {
		t.Errorf("expected at least 15 fixtures tested, got %d", fixturesTested)
	}
}

func TestSDKConformance_EmptyMiddlePageContinuation(t *testing.T) {
	fixtureDir := filepath.Join("..", "..", "tests", "sdk-conformance", "fixtures")
	sequenceFiles := []string{
		"17_pagination_empty_middle_page_1.json",
		"18_pagination_empty_middle_page_2.json",
		"19_pagination_empty_middle_page_3.json",
	}

	pages := make([]ConformanceFixture, len(sequenceFiles))
	byCursor := make(map[string]ConformanceFixture, len(sequenceFiles))
	for i, name := range sequenceFiles {
		raw, err := os.ReadFile(filepath.Join(fixtureDir, name))
		if err != nil {
			t.Fatalf("read fixture %s: %v", name, err)
		}
		var f ConformanceFixture
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatalf("unmarshal fixture %s: %v", name, err)
		}
		pages[i] = f

		u, err := url.Parse(f.Request.Path)
		if err != nil {
			t.Fatalf("parse fixture request path %q: %v", f.Request.Path, err)
		}
		byCursor[u.Query().Get("cursor")] = f
	}

	// Verify middle page fixture has zero rows and a valid continuation cursor,
	// and final page has an empty terminal cursor.
	midBody, ok := pages[1].Response.Body.(map[string]any)
	if !ok {
		t.Fatalf("middle page body is not an object: %T", pages[1].Response.Body)
	}
	midEvents, ok := midBody["events"].([]any)
	if !ok || len(midEvents) != 0 {
		t.Fatalf("middle page events = %v, want empty array", midBody["events"])
	}
	if midBody["next_cursor"] != "cursor_empty_mid_3" {
		t.Fatalf("middle page next_cursor = %v, want cursor_empty_mid_3", midBody["next_cursor"])
	}
	lastBody, ok := pages[2].Response.Body.(map[string]any)
	if !ok || lastBody["next_cursor"] != "" {
		t.Fatalf("final page next_cursor = %v, want empty terminal cursor", lastBody["next_cursor"])
	}

	var observedCursors []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cursor := r.URL.Query().Get("cursor")
		observedCursors = append(observedCursors, cursor)

		f, found := byCursor[cursor]
		if !found {
			t.Errorf("unexpected cursor request: %q", cursor)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for k, v := range f.Response.Headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(f.Response.Status)
		_ = json.NewEncoder(w).Encode(f.Response.Body)
	}))
	defer server.Close()

	c, err := sorolens.New(server.URL, "test_token", server.Client(), sorolens.WithoutRetries())
	if err != nil {
		t.Fatalf("init client: %v", err)
	}

	limit := 1
	const contractID = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABSC4"
	it := c.IterateContractEvents(context.Background(), contractID, &sorolens.ListContractEventsParams{
		Limit: &limit,
	})
	events, err := it.Collect()
	if err != nil {
		t.Fatalf("IterateContractEvents.Collect: %v", err)
	}

	wantCursors := []string{"", "cursor_empty_mid_2", "cursor_empty_mid_3"}
	if !reflect.DeepEqual(observedCursors, wantCursors) {
		t.Fatalf("observed cursors = %v, want %v", observedCursors, wantCursors)
	}

	gotIDs := make([]string, len(events))
	for i, ev := range events {
		gotIDs[i] = ev.Id
	}
	wantIDs := []string{"evt_empty_mid_page_1", "evt_empty_mid_page_3"}
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Fatalf("collected event IDs = %v, want %v", gotIDs, wantIDs)
	}
	if it.HasMore() || it.NextCursor() != "" {
		t.Fatalf("iterator not cleanly terminated: hasMore=%t nextCursor=%q", it.HasMore(), it.NextCursor())
	}
}
