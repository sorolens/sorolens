package poller

import (
	"context"
	"errors"
	"testing"
)

type flakyRPC struct {
	fakeRPC
	getTx func(ctx context.Context, hash string) (*TransactionResult, error)
}

func (f *flakyRPC) GetTransaction(ctx context.Context, hash string) (*TransactionResult, error) {
	if f.getTx != nil {
		return f.getTx(ctx, hash)
	}
	return f.fakeRPC.GetTransaction(ctx, hash)
}

func newRetryRPC(contractID string, getTx func(context.Context, string) (*TransactionResult, error)) *flakyRPC {
	return &flakyRPC{
		fakeRPC: fakeRPC{
			latestLedger: &LatestLedger{Sequence: 500000},
			events: map[string]*GetEventsResult{
				contractID: {Events: []RPCEvent{
					{ID: "event-" + contractID, ContractID: contractID, Ledger: 499100, TxHash: "tx-" + contractID},
				}},
			},
		},
		getTx: getTx,
	}
}

func runRetryCase(t *testing.T, contractID string, rpc *flakyRPC) (*fakeStore, error) {
	t.Helper()
	store := newFakeStore([]Contract{{ID: contractID, Status: "active", Network: "testnet"}})
	p := New(rpc, store, newFakeRedis(), testConfig(), testLogger())
	err := p.indexForward(context.Background(), rpc, Contract{ID: contractID, Network: "testnet"}, 500000, SyncState{ContractID: contractID, LastLedger: 499000})
	return store, err
}

// A permanent error (404) is not retried and the transaction is parked.
func TestRetry_PermanentFailureParksWithoutRetry(t *testing.T) {
	t.Parallel()
	attempts := 0
	rpc := newRetryRPC("CPERM", func(context.Context, string) (*TransactionResult, error) {
		attempts++
		return nil, errors.New("HTTP 404 not found")
	})
	store, err := runRetryCase(t, "CPERM", rpc)
	if err != nil {
		t.Fatalf("indexForward: %v", err)
	}
	if attempts != 1 {
		t.Errorf("permanent error should be tried exactly once, got %d attempts", attempts)
	}
	if len(store.parkedTxs) != 1 || store.parkedTxs[0] != "tx-CPERM" {
		t.Errorf("parked = %v, want [tx-CPERM]", store.parkedTxs)
	}
}

// A transient error is retried and nothing is parked once a retry succeeds.
func TestRetry_TransientFailureRecovers(t *testing.T) {
	t.Parallel()
	attempts := 0
	rpc := newRetryRPC("CTRANS", func(context.Context, string) (*TransactionResult, error) {
		attempts++
		if attempts < 3 {
			return nil, errors.New("connection reset")
		}
		return &TransactionResult{Status: "SUCCESS", Ledger: 499100}, nil
	})
	store, err := runRetryCase(t, "CTRANS", rpc)
	if err != nil {
		t.Fatalf("indexForward: %v", err)
	}
	if attempts != 3 {
		t.Errorf("attempts = %d, want 3", attempts)
	}
	if len(store.parkedTxs) != 0 {
		t.Errorf("nothing should be parked, got %v", store.parkedTxs)
	}
}

// A parked transaction that an operator requeues is fetched on the next pass,
// stored as an invocation and removed from the parked table, so no invocation
// is lost across failure, parking and requeue.
func TestRetry_RequeuedTransactionIsIndexed(t *testing.T) {
	t.Parallel()
	down := true
	rpc := newRetryRPC("CREQ", func(context.Context, string) (*TransactionResult, error) {
		if down {
			return nil, errors.New("HTTP 404 not found")
		}
		return &TransactionResult{Status: "SUCCESS", Ledger: 499100}, nil
	})
	store := newFakeStore([]Contract{{ID: "CREQ", Status: "active", Network: "testnet"}})
	p := New(rpc, store, newFakeRedis(), testConfig(), testLogger())
	contract := Contract{ID: "CREQ", Network: "testnet"}

	if err := p.indexForward(context.Background(), rpc, contract, 500000, SyncState{ContractID: "CREQ", LastLedger: 499000}); err != nil {
		t.Fatalf("indexForward: %v", err)
	}
	if len(store.parked) != 1 || len(store.invocations) != 0 {
		t.Fatalf("after failure: parked=%v invocations=%d", store.parked, len(store.invocations))
	}

	// Not requeued yet: the retry pass leaves it alone.
	down = false
	if err := p.retryRequeuedTransactions(context.Background(), rpc, contract); err != nil {
		t.Fatal(err)
	}
	if len(store.parked) != 1 || len(store.invocations) != 0 {
		t.Fatalf("unrequeued transaction was retried: parked=%v invocations=%d", store.parked, len(store.invocations))
	}

	store.requeueAll()
	if err := p.retryRequeuedTransactions(context.Background(), rpc, contract); err != nil {
		t.Fatal(err)
	}
	if len(store.parked) != 0 {
		t.Errorf("parked = %v, want empty after requeue", store.parked)
	}
	if len(store.invocations) != 1 || store.invocations[0].TxHash != "tx-CREQ" {
		t.Errorf("invocations = %+v, want the requeued transaction", store.invocations)
	}
}

// A requeued transaction that fails again is parked again instead of lost.
func TestRetry_RequeuedTransactionFailsAgain(t *testing.T) {
	t.Parallel()
	rpc := newRetryRPC("CREQ2", func(context.Context, string) (*TransactionResult, error) {
		return nil, errors.New("HTTP 404 not found")
	})
	store, err := runRetryCase(t, "CREQ2", rpc)
	if err != nil {
		t.Fatal(err)
	}
	store.requeueAll()
	p := New(rpc, store, newFakeRedis(), testConfig(), testLogger())
	if err := p.retryRequeuedTransactions(context.Background(), rpc, Contract{ID: "CREQ2", Network: "testnet"}); err != nil {
		t.Fatal(err)
	}
	if len(store.parked) != 1 || len(store.requeued) != 0 {
		t.Errorf("parked=%v requeued=%v, want parked again and not requeued", store.parked, store.requeued)
	}
	if len(store.invocations) != 0 {
		t.Errorf("invocations = %+v, want none", store.invocations)
	}
}

func TestIsPermanentError(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		"HTTP 404 not found":        true,
		"transaction not found":     true,
		"malformed hash":            true,
		"connection reset by peer":  false,
		"HTTP 503":                  false,
		"context deadline exceeded": false,
	}
	for msg, want := range cases {
		if got := isPermanentError(errors.New(msg)); got != want {
			t.Errorf("isPermanentError(%q) = %v, want %v", msg, got, want)
		}
	}
}
