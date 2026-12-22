package handler

import (
	"testing"
)

func TestApplyCompareFreshness(t *testing.T) {
	entries := []compareContractEntry{
		{ID: "CA", Network: "testnet", LastSyncedLedger: 120},
		{ID: "CB", Network: "testnet", LastSyncedLedger: 117},
		{ID: "CC", Network: "mainnet", LastSyncedLedger: 500},
		{ID: "CD", Network: "testnet", LastSyncedLedger: 0},
	}

	applyCompareFreshness(entries)

	if entries[0].LedgerLag == nil || *entries[0].LedgerLag != 0 {
		t.Fatalf("expected CA lag 0, got %v", entries[0].LedgerLag)
	}
	if entries[1].LedgerLag == nil || *entries[1].LedgerLag != 3 {
		t.Fatalf("expected CB lag 3, got %v", entries[1].LedgerLag)
	}
	// Mainnet contract must not be compared against testnet.
	if entries[2].LedgerLag == nil || *entries[2].LedgerLag != 0 {
		t.Fatalf("expected CC (mainnet) lag 0, got %v", entries[2].LedgerLag)
	}
	// Absent sync point stays nil.
	if entries[3].LedgerLag != nil {
		t.Fatalf("expected CD (absent sync point) lag nil, got %v", *entries[3].LedgerLag)
	}
}
