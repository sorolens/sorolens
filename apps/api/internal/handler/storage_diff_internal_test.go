package handler

import (
	"testing"

	"github.com/sorolens/sorolens/apps/api/internal/store"
)

// TestDiffStorage_RemovedVersusExpired checks the grouping of keys that are
// live at "from" but gone at "to": a TTL that ran out inside the window means
// expired, anything else (an explicit delete) means removed.
func TestDiffStorage_RemovedVersusExpired(t *testing.T) {
	before := []store.StorageEntry{
		{KeyXDR: "deleted", KeyDecoded: "deleted", ValueXDR: "a", Durability: "persistent"},
		{KeyXDR: "ttl", KeyDecoded: "ttl", ValueXDR: "b", Durability: "temporary", LiveUntilLedger: 150},
		{KeyXDR: "kept", KeyDecoded: "kept", ValueXDR: "c", Durability: "instance"},
	}
	after := []store.StorageEntry{
		{KeyXDR: "kept", KeyDecoded: "kept", ValueXDR: "c", Durability: "instance"},
	}
	got := diffStorage("C1", 100, 200, before, after, storageDiffFilter{})
	if len(got.Removed) != 1 || got.Removed[0].Key != "deleted" {
		t.Errorf("removed = %+v, want [deleted]", got.Removed)
	}
	if len(got.Expired) != 1 || got.Expired[0].Key != "ttl" {
		t.Errorf("expired = %+v, want [ttl]", got.Expired)
	}
	if len(got.Created) != 0 || len(got.Changed) != 0 {
		t.Errorf("unexpected created/changed: %+v", got)
	}
}

// TestDiffStorage_Truncates proves a diff larger than the cap is cut and
// flagged instead of growing without bound.
func TestDiffStorage_Truncates(t *testing.T) {
	after := make([]store.StorageEntry, 0, maxStorageDiffRows+10)
	for i := 0; i < maxStorageDiffRows+10; i++ {
		after = append(after, store.StorageEntry{KeyXDR: string(rune('a'+i%26)) + string(rune(i)), ValueXDR: "v"})
	}
	got := diffStorage("C1", 1, 2, nil, after, storageDiffFilter{})
	if !got.Truncated {
		t.Error("want truncated=true")
	}
	if len(got.Created) != maxStorageDiffRows {
		t.Errorf("created rows = %d, want %d", len(got.Created), maxStorageDiffRows)
	}
}
