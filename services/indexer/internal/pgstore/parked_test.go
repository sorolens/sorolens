package pgstore

import (
	"context"
	"testing"
)

// TestParkedTransactionLifecycle covers issue #780 against Postgres: a parked
// transaction is invisible to the retry pass until requeued, re-parking bumps
// the attempt count and clears the requeue flag, and resolving removes it.
func TestParkedTransactionLifecycle(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	const contractID = "CPARKEDTEST"
	const txHash = "parked-test-tx"
	t.Cleanup(func() {
		s.pool.Exec(ctx, `DELETE FROM parked_transactions WHERE contract_id = $1`, contractID) //nolint:errcheck
	})

	if err := s.InsertParkedTransaction(ctx, "testnet", contractID, txHash, "HTTP 404"); err != nil {
		t.Fatalf("park: %v", err)
	}
	got, err := s.ListRequeuedParkedTransactions(ctx, contractID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("not requeued yet, got %+v", got)
	}

	if _, err := s.pool.Exec(ctx, `UPDATE parked_transactions SET requeued_at = NOW() WHERE contract_id = $1`, contractID); err != nil {
		t.Fatal(err)
	}
	got, err = s.ListRequeuedParkedTransactions(ctx, contractID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].TxHash != txHash || got[0].ErrorMessage != "HTTP 404" {
		t.Fatalf("requeued = %+v", got)
	}

	// Failing again re-parks it: attempts go up and the requeue flag clears.
	if err := s.InsertParkedTransaction(ctx, "testnet", contractID, txHash, "HTTP 503"); err != nil {
		t.Fatal(err)
	}
	var attempts int
	var requeued bool
	if err := s.pool.QueryRow(ctx, `
		SELECT attempts, requeued_at IS NOT NULL FROM parked_transactions
		WHERE network = 'testnet' AND tx_hash = $1`, txHash).Scan(&attempts, &requeued); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 || requeued {
		t.Errorf("attempts=%d requeued=%v, want 2 and false", attempts, requeued)
	}

	if err := s.ResolveParkedTransaction(ctx, "testnet", txHash); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM parked_transactions WHERE tx_hash = $1`, txHash).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("resolved transaction still parked (%d rows)", n)
	}
}
