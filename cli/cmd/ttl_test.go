package cmd

import (
	"testing"

	"github.com/sorolens/sorolens/cli/internal/client"
)

func TestBuildTTLRowsRemainingLifetime(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	entries := []client.StorageEntry{
		{KeyXDR: "AAAA", Durability: "persistent", LiveUntilLedger: 1012},
		{KeyXDR: "BBBB", Durability: "temporary", LiveUntilLedger: 990},
		{KeyXDR: "CCCC", Durability: "persistent", LiveUntilLedger: 1000},
	}

	rows := buildTTLRows(entries, 1000, true)
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(rows))
	}

	if rows[0][2] != "1012" || rows[0][3] != "12" {
		t.Errorf("row 0: got liveUntil=%q remaining=%q, want liveUntil=\"1012\" remaining=\"12\"", rows[0][2], rows[0][3])
	}
	if rows[1][2] != "990" || rows[1][3] != "-10 (expired)" {
		t.Errorf("row 1: got liveUntil=%q remaining=%q, want liveUntil=\"990\" remaining=\"-10 (expired)\"", rows[1][2], rows[1][3])
	}
	if rows[2][2] != "1000" || rows[2][3] != "0 (expired)" {
		t.Errorf("row 2: got liveUntil=%q remaining=%q, want liveUntil=\"1000\" remaining=\"0 (expired)\"", rows[2][2], rows[2][3])
	}
}

func TestBuildTTLRowsUnavailableReference(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	entries := []client.StorageEntry{
		{KeyXDR: "AAAA", Durability: "persistent", LiveUntilLedger: 50000},
	}

	rows := buildTTLRows(entries, 0, false)
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	if rows[0][2] != "50000" || rows[0][3] != "unknown" {
		t.Errorf("got liveUntil=%q remaining=%q, want liveUntil=\"50000\" remaining=\"unknown\"", rows[0][2], rows[0][3])
	}
}
