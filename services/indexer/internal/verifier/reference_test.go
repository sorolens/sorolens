package verifier

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sorolens/sorolens/services/indexer/internal/poller"
)

type fakeReferenceRPC struct {
	start, end uint32
	filters    []poller.EventFilter
	res        *poller.GetEventsResult
	err        error
}

func (f *fakeReferenceRPC) GetEvents(_ context.Context, startLedger, endLedger uint32, filters []poller.EventFilter) (*poller.GetEventsResult, error) {
	f.start, f.end, f.filters = startLedger, endLedger, filters
	return f.res, f.err
}

func TestRPCReferenceReaderReadsOneLedgerIdentities(t *testing.T) {
	rpc := &fakeReferenceRPC{res: &poller.GetEventsResult{Events: []poller.RPCEvent{
		{ID: "e2", TxHash: "t1", Ledger: 42},
		{ID: "e1", TxHash: "t1", Ledger: 42},
		{ID: "e3", TxHash: "t2", Ledger: 43},
	}}}
	reader := NewReferenceReader(rpc)
	got, err := reader.ReadLedger(context.Background(), 42)
	if err != nil {
		t.Fatalf("ReadLedger: %v", err)
	}
	if rpc.start != 42 || rpc.end != 43 {
		t.Fatalf("range = [%d,%d), want [42,43)", rpc.start, rpc.end)
	}
	if strings.Join(got.EventIDs, ",") != "e1,e2" {
		t.Fatalf("event IDs = %v, want [e1 e2]", got.EventIDs)
	}
	if strings.Join(got.TxHashes, ",") != "t1" {
		t.Fatalf("tx hashes = %v, want [t1]", got.TxHashes)
	}
}

func TestRPCReferenceReaderErrorIsUnavailable(t *testing.T) {
	rpc := &fakeReferenceRPC{err: errors.New("rpc down")}
	if _, err := NewRPCReferenceReader(rpc).ReadLedger(context.Background(), 7); err == nil {
		t.Fatal("expected error from failed RPC read")
	}
	_ = NewReferenceReader(nil)
}

func TestCompareLedgerIdentities(t *testing.T) {
	t.Run("equal counts with different IDs disagree", func(t *testing.T) {
		got := compareLedgerIdentities(10,
			LedgerIdentities{EventIDs: []string{"e1"}, TxHashes: []string{"t1"}},
			LedgerIdentities{EventIDs: []string{"e2"}, TxHashes: []string{"t1"}},
			nil, nil)
		if got.Match {
			t.Fatalf("different IDs matched: %+v", got)
		}
		if !got.Available {
			t.Fatalf("both sides were available: %+v", got)
		}
		if got.DbEventCount != got.RpcEventCount || got.DbHash == got.RpcHash {
			t.Fatalf("identity counts/hash = %+v", got)
		}
	})

	t.Run("matching data agrees regardless of order or duplicates", func(t *testing.T) {
		got := compareLedgerIdentities(11,
			LedgerIdentities{EventIDs: []string{"e2", "e1", "e1"}, TxHashes: []string{"t2", "t1"}},
			LedgerIdentities{EventIDs: []string{"e1", "e2"}, TxHashes: []string{"t1", "t2"}},
			nil, nil)
		if !got.Match || !got.Available {
			t.Fatalf("matching identities did not match: %+v", got)
		}
	})

	t.Run("failed read is never verified", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			dbErr    error
			rpcErr   error
			wantText string
		}{
			{"db", errors.New("db gone"), nil, "database"},
			{"rpc", nil, errors.New("rpc gone"), "reference"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got := compareLedgerIdentities(12, LedgerIdentities{}, LedgerIdentities{}, tc.dbErr, tc.rpcErr)
				if got.Match || got.Available {
					t.Fatalf("failed read was marked verified: %+v", got)
				}
				if !strings.Contains(got.Reason, tc.wantText) || !strings.Contains(got.Reason, "unavailable") {
					t.Fatalf("reason = %q, want unavailable %s", got.Reason, tc.wantText)
				}
			})
		}
	})
}
