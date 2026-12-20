package store_test

import (
	"context"
	"fmt"
	"github.com/sorolens/sorolens/apps/api/internal/store"
	"testing"
	"time"
)

func TestLedgerStorageFiltersPostgres(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	s := store.NewFullStore(pool)
	const id = "LEDGER-STORAGE-FILTER"
	if err := s.UpsertContract(ctx, store.Contract{ID: id, Network: "testnet", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"storage_entries", "contract_alerts", "sync_state"} {
		if _, err := pool.Exec(ctx, "DELETE FROM "+table+" WHERE contract_id=$1", id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := pool.Exec(ctx, "DELETE FROM "+table+" WHERE contract_id=$1", id); err != nil {
				t.Error(err)
			}
		})
	}
	base := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	if err := s.UpsertMonitoredContract(ctx, store.MonitoredContract{ContractID: id, Network: "testnet", Name: "fixture", Status: "Healthy", RegisteredAt: base}); err != nil {
		t.Fatal(err)
	}
	for i, ledger := range []int64{9, 10, 11, 12, 13} {
		if err := s.InsertContractAlert(ctx, store.ContractAlert{ContractID: id, Severity: "Critical", Ledger: ledger, TxHash: fmt.Sprintf("ledger-filter-%d", i), Timestamp: base.Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	cursor := ""
	count := 0
	for page := 0; ; page++ {
		if page > 3 {
			t.Fatal("alerts pagination did not terminate")
		}
		rows, next, err := s.ListAlertsWithState(ctx, id, "Critical", "testnet", "", cursor, 2, store.AlertLedgerRange{From: 10, To: 12})
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.Ledger < 10 || row.Ledger > 12 {
				t.Fatalf("outside range %+v", row)
			}
			count++
		}
		if next == "" {
			break
		}
		cursor = next
	}
	if count != 3 {
		t.Fatalf("got %d alerts", count)
	}
	for i, ledger := range []int64{1000, 100, 110, 111, 99} {
		if err := s.UpsertStorageEntries(ctx, []store.StorageEntry{{ContractID: id, Network: "testnet", KeyXDR: fmt.Sprintf("key-%d", i), ValueXDR: "", Durability: "persistent", Status: "live", LiveUntilLedger: ledger, LastSeenAt: base}}); err != nil {
			t.Fatal(err)
		}
	}
	horizon := uint32(10)
	rows, _, err := s.ListStorageEntries(ctx, id, "", 1, store.StorageFilters{ExpiringWithin: &horizon})
	if err != nil || len(rows) != 0 {
		t.Fatalf("missing sync: %+v %v", rows, err)
	}
	if err := s.UpsertSyncState(ctx, store.SyncState{ContractID: id, LastLedger: 100}); err != nil {
		t.Fatal(err)
	}
	cursor = ""
	keys := []string{}
	for page := 0; ; page++ {
		if page > 3 {
			t.Fatal("storage pagination did not terminate")
		}
		rows, next, err := s.ListStorageEntries(ctx, id, cursor, 1, store.StorageFilters{ExpiringWithin: &horizon})
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			keys = append(keys, row.KeyXDR)
		}
		if next == "" {
			break
		}
		cursor = next
	}
	if fmt.Sprint(keys) != "[key-1 key-2]" {
		t.Fatalf("keys %v", keys)
	}
	horizon = 0
	rows, _, err = s.ListStorageEntries(ctx, id, "", 1, store.StorageFilters{ExpiringWithin: &horizon})
	if err != nil || len(rows) != 1 || rows[0].KeyXDR != "key-1" {
		t.Fatalf("zero horizon: %+v %v", rows, err)
	}
}
