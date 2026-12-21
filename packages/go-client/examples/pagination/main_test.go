package main

import (
	"context"
	"slices"
	"testing"

	"github.com/sorolens/go-client/internal/client"
)

func offlineClient(t *testing.T) *client.ApiClient {
	t.Helper()
	srv := offlineServer()
	t.Cleanup(srv.Close)
	c, err := client.New(srv.URL, "", nil)
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	return c
}

// TestResumeFromPageBoundary covers #1063: a cursor saved after a full page
// resumes with a fresh iterator with neither gaps nor duplicates.
func TestResumeFromPageBoundary(t *testing.T) {
	ctx := context.Background()
	c := offlineClient(t)

	all, err := walkAll(ctx, c, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 5 {
		t.Fatalf("full walk: got %d contracts, want 5", len(all))
	}

	for pages, wantCursor := range map[int]string{1: "page-2", 2: "page-3", 3: "", 9: ""} {
		before, checkpoint, err := walkUntilCheckpoint(ctx, c, 2, pages)
		if err != nil {
			t.Fatalf("pages=%d: %v", pages, err)
		}
		if checkpoint != wantCursor {
			t.Errorf("pages=%d: checkpoint %q, want %q", pages, checkpoint, wantCursor)
		}
		after, err := resumeFrom(ctx, c, 2, checkpoint)
		if err != nil {
			t.Fatalf("pages=%d resume: %v", pages, err)
		}
		if err := checkResume(all, before, after); err != nil {
			t.Errorf("pages=%d: %v (before=%v after=%v)", pages, err, before, after)
		}
	}
}

// TestMidPageCursorSkipsItems documents why the example checkpoints only at a
// page boundary: NextCursor taken mid-page skips the unread rest of the page.
func TestMidPageCursorSkipsItems(t *testing.T) {
	ctx := context.Background()
	c := offlineClient(t)
	all, err := walkAll(ctx, c, 2)
	if err != nil {
		t.Fatal(err)
	}

	limit := client.Limit(2)
	it := c.IterateContracts(ctx, &client.ListContractsParams{Limit: &limit})
	if !it.Next() {
		t.Fatalf("first item: %v", it.Err())
	}
	before := []string{it.Item().Id} // one item read, one still buffered
	after, err := resumeFrom(ctx, c, 2, it.NextCursor())
	if err != nil {
		t.Fatal(err)
	}
	if err := checkResume(all, before, after); err == nil {
		t.Fatal("expected a gap when checkpointing mid-page")
	}
	if slices.Contains(after, all[1]) {
		t.Fatalf("mid-page resume unexpectedly re-read %s", all[1])
	}
}

func TestCheckResumeDetectsDuplicates(t *testing.T) {
	if err := checkResume([]string{"a", "b"}, []string{"a"}, []string{"a", "b"}); err == nil {
		t.Fatal("duplicate not reported")
	}
	if err := checkResume([]string{"a", "b", "c"}, []string{"a"}, []string{"c"}); err == nil {
		t.Fatal("gap not reported")
	}
}
