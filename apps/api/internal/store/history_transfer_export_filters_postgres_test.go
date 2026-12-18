package store_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sorolens/sorolens/apps/api/internal/store"
)

func TestHistoryTransferExportFiltersPostgres(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	s := store.NewFullStore(pool)
	const contract = "FILTER-HISTORY-TRANSFERS"
	if err := s.UpsertContract(ctx, store.Contract{ID: contract, Network: "testnet", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"ttl_history", "token_transfers", "events"} {
		if _, err := pool.Exec(ctx, "DELETE FROM "+table+" WHERE contract_id = $1", contract); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := pool.Exec(ctx, "DELETE FROM "+table+" WHERE contract_id = $1", contract); err != nil {
				t.Error(err)
			}
		})
	}
	base := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	hash := strings.Repeat("a", 64)
	const amount = "170141183460469231731687303715884105727"
	for i := 1; i <= 6; i++ {
		key, tx := "key-a", hash
		if i%2 != 0 {
			key, tx = "key-b", strings.Repeat("b", 64)
		}
		if err := s.RecordTTLOperation(ctx, store.TTLOperation{
			ContractID: contract, Network: "testnet", TxHash: fmt.Sprintf("filter-tx-%d", i),
			Ledger: uint32(i), LedgerClosedAt: base, OpType: store.TTLOpExtend, KeyXDR: key,
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.UpsertTokenTransfer(ctx, store.TokenTransfer{
			ContractID: contract, Network: "testnet", TxHash: tx, Ledger: uint32(i), LedgerClosedAt: base,
			EventID: fmt.Sprintf("filter-transfer-%d", i), TransferType: "transfer", Amount: amount,
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.BatchInsertEvents(ctx, []store.Event{{
			ID: fmt.Sprintf("filter-event-%d", i), ContractID: contract, Network: "testnet", TxHash: tx,
			Ledger: uint32(i), LedgerClosedAt: base, Type: "contract", InSuccessfulCall: i%2 == 0,
		}}); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("TTL key before cursor", func(t *testing.T) {
		for _, key := range []string{"", "key-a", "key-b"} {
			seen := map[string]bool{}
			cursor := ""
			for page := 0; ; page++ {
				if page > 6 {
					t.Fatal("pagination did not terminate")
				}
				rows, next, err := s.ListTTLHistory(ctx, contract, cursor, 2, key)
				if err != nil {
					t.Fatal(err)
				}
				for _, row := range rows {
					if seen[row.ID] || (key != "" && row.KeyXDR != key) {
						t.Fatalf("unexpected row %+v", row)
					}
					seen[row.ID] = true
				}
				if next == "" {
					break
				}
				cursor = next
			}
			want := 3
			if key == "" {
				want = 6
			}
			if len(seen) != want {
				t.Fatalf("key %q: got %d rows, want %d", key, len(seen), want)
			}
		}
	})
	t.Run("transaction and existing filters before cursor", func(t *testing.T) {
		seen := map[int64]bool{}
		cursor := ""
		for page := 0; ; page++ {
			if page > 3 {
				t.Fatal("pagination did not terminate")
			}
			rows, next, err := s.ListTokenTransfers(ctx, contract, cursor, 2, store.TokenTransferFilters{
				TxHash: hash, Network: "testnet", TransferType: "transfer", From: 2, To: 6,
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				if seen[row.ID] || row.TxHash != hash || row.Amount != amount || row.Ledger%2 != 0 {
					t.Fatalf("unexpected transfer %+v", row)
				}
				seen[row.ID] = true
			}
			if next == "" {
				break
			}
			cursor = next
		}
		if len(seen) != 3 {
			t.Fatalf("got %d transfers", len(seen))
		}
	})
	t.Run("CSV true false and absent", func(t *testing.T) {
		for _, status := range []*bool{nil, boolPointer(true), boolPointer(false)} {
			var out bytes.Buffer
			if err := s.StreamEventsCSV(ctx, contract, store.EventFilters{InSuccessfulCall: status}, &out); err != nil {
				t.Fatal(err)
			}
			rows, err := csv.NewReader(&out).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			want := 4
			if status == nil {
				want = 7
			}
			if len(rows) != want {
				t.Fatalf("got %d CSV rows, want %d", len(rows), want)
			}
			for _, row := range rows[1:] {
				if status != nil && row[len(row)-1] != fmt.Sprint(*status) {
					t.Fatalf("wrong status: %v", row)
				}
			}
		}
	})
}

func boolPointer(value bool) *bool { return &value }
