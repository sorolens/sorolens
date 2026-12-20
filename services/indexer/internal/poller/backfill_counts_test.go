package poller

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"testing"
)

func TestBackfillProgress_CountsBalanceWithoutUnderflow(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name                        string
		progress                    BackfillProgress
		total, completed, remaining uint64
	}{
		{"one-ledger job not started", BackfillProgress{OldestLedger: 1, NewestLedger: 1, NextLedger: 1}, 1, 0, 1},
		{"one-ledger job done", BackfillProgress{OldestLedger: 1, NewestLedger: 1, NextLedger: 0}, 1, 1, 0},
		{"one-ledger job mid-range", BackfillProgress{OldestLedger: 700, NewestLedger: 700, NextLedger: 699}, 1, 1, 0},
		{"fresh range", BackfillProgress{OldestLedger: 1, NewestLedger: 2_500, NextLedger: 2_500}, 2_500, 0, 2_500},
		{"partially resumed range", BackfillProgress{OldestLedger: 1, NewestLedger: 2_500, NextLedger: 1_500}, 2_500, 1_000, 1_500},
		{"completed range", BackfillProgress{OldestLedger: 501, NewestLedger: 2_500, NextLedger: 500}, 2_000, 2_000, 0},
		{"retention floor moved past the cursor", BackfillProgress{OldestLedger: 1_800, NewestLedger: 2_500, NextLedger: 1_500}, 701, 701, 0},
		{"cursor above the newest ledger", BackfillProgress{OldestLedger: 10, NewestLedger: 20, NextLedger: 25}, 11, 0, 11},
		{"empty range", BackfillProgress{OldestLedger: 20, NewestLedger: 10, NextLedger: 10}, 0, 0, 0},
		{"full uint32 range", BackfillProgress{OldestLedger: 0, NewestLedger: math.MaxUint32, NextLedger: math.MaxUint32}, math.MaxUint32 + 1, 0, math.MaxUint32 + 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			total, completed, remaining := tc.progress.Counts()
			if total != tc.total || completed != tc.completed || remaining != tc.remaining {
				t.Fatalf("Counts() = (%d, %d, %d), want (%d, %d, %d)",
					total, completed, remaining, tc.total, tc.completed, tc.remaining)
			}
			if completed+remaining != total {
				t.Fatalf("completed %d + remaining %d != total %d", completed, remaining, total)
			}
		})
	}
}

// A resumed backfill logs counts that balance after every window and reach
// zero remaining when the range completes.
func TestBackfill_ProgressLogsIncludeRemainingCounts(t *testing.T) {
	t.Parallel()

	id := "CCOUNTS"
	store := newFakeStore([]Contract{{ID: id, Status: "backfilling"}})
	store.backfills = map[string]BackfillProgress{
		id: {ContractID: id, OldestLedger: 1, NewestLedger: 2_500, NextLedger: 1_500},
	}
	store.syncStates[id] = SyncState{ContractID: id, LastLedger: 2_500}
	rpc := &fakeRPC{latestLedger: &LatestLedger{Sequence: 2_500}}

	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	p := New(rpc, store, newFakeRedis(), backfillConfig(1_000), log)
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("run: %v", err)
	}

	type counts struct{ total, completed, remaining float64 }
	var got []counts
	for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		if rec["msg"] != "backfill window indexed" || rec["contract_id"] != id {
			continue
		}
		got = append(got, counts{
			total:     rec["total_ledgers"].(float64),
			completed: rec["completed_ledgers"].(float64),
			remaining: rec["remaining_ledgers"].(float64),
		})
	}

	want := []counts{{2_500, 2_000, 500}, {2_500, 2_500, 0}}
	if len(got) != len(want) {
		t.Fatalf("window logs: want %d, got %+v\nlogs:\n%s", len(want), got, buf.String())
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("window %d: want %+v, got %+v", i, want[i], got[i])
		}
	}
}
