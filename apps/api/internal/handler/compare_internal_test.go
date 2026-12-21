package handler

import "testing"

// TestComputeFreshnessGaps covers issue #994's acceptance criteria directly
// against the unexported gap calculation, independent of the HTTP layer.
func TestComputeFreshnessGaps(t *testing.T) {
	t.Run("synced ledgers 120 and 117 give gaps 0 and 3", func(t *testing.T) {
		entries := []compareContractEntry{
			{ID: "a", Network: "testnet", Tracked: true, LastSyncedLedger: 120},
			{ID: "b", Network: "testnet", Tracked: true, LastSyncedLedger: 117},
		}
		computeFreshnessGaps(entries)

		if entries[0].LedgerGap == nil || *entries[0].LedgerGap != 0 {
			t.Errorf("a: gap = %v, want 0", entries[0].LedgerGap)
		}
		if entries[1].LedgerGap == nil || *entries[1].LedgerGap != 3 {
			t.Errorf("b: gap = %v, want 3", entries[1].LedgerGap)
		}
	})

	t.Run("absent sync point is excluded, never given a false gap of 0", func(t *testing.T) {
		entries := []compareContractEntry{
			{ID: "synced", Network: "testnet", Tracked: true, LastSyncedLedger: 200},
			{ID: "never-synced", Network: "testnet", Tracked: true, LastSyncedLedger: 0},
			{ID: "untracked", Network: "testnet", Tracked: false},
			{ID: "lookup-failed", Network: "testnet", Tracked: true, LastSyncedLedger: 150, Error: "failed to load stats"},
		}
		computeFreshnessGaps(entries)

		if entries[0].LedgerGap == nil || *entries[0].LedgerGap != 0 {
			t.Errorf("synced: gap = %v, want 0", entries[0].LedgerGap)
		}
		for _, e := range entries[1:] {
			if e.LedgerGap != nil {
				t.Errorf("%s: gap = %v, want nil (no known sync point)", e.ID, *e.LedgerGap)
			}
		}
	})

	t.Run("never compares across networks", func(t *testing.T) {
		entries := []compareContractEntry{
			{ID: "testnet-contract", Network: "testnet", Tracked: true, LastSyncedLedger: 100},
			{ID: "mainnet-contract", Network: "mainnet", Tracked: true, LastSyncedLedger: 100000},
		}
		computeFreshnessGaps(entries)

		// Each is the freshest (only) entry on its own network, so both must
		// read 0 — if networks were compared together, testnet-contract
		// would show a huge gap behind the mainnet ledger number instead.
		for _, e := range entries {
			if e.LedgerGap == nil || *e.LedgerGap != 0 {
				t.Errorf("%s: gap = %v, want 0 (own network's freshest)", e.ID, e.LedgerGap)
			}
		}
	})

	t.Run("hasSyncPoint", func(t *testing.T) {
		cases := []struct {
			name string
			e    compareContractEntry
			want bool
		}{
			{"tracked, synced, no error", compareContractEntry{Tracked: true, LastSyncedLedger: 10}, true},
			{"untracked", compareContractEntry{Tracked: false, LastSyncedLedger: 10}, false},
			{"never synced", compareContractEntry{Tracked: true, LastSyncedLedger: 0}, false},
			{"lookup failed", compareContractEntry{Tracked: true, LastSyncedLedger: 10, Error: "boom"}, false},
		}
		for _, tc := range cases {
			if got := hasSyncPoint(tc.e); got != tc.want {
				t.Errorf("%s: hasSyncPoint = %v, want %v", tc.name, got, tc.want)
			}
		}
	})
}
