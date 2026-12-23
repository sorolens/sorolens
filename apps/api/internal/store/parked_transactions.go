package store

import (
	"context"
	"fmt"
)

// ParkedTransactionStore manages transactions the indexer parked after their
// getTransaction calls kept failing (issue #780).
type ParkedTransactionStore interface {
	// RequeueParkedTransactions flags parked transactions for the indexer to
	// retry on its next pass and returns how many were flagged. An empty
	// network requeues every network.
	RequeueParkedTransactions(ctx context.Context, network string) (int64, error)
	// CountParkedTransactions returns how many transactions are parked.
	CountParkedTransactions(ctx context.Context, network string) (int64, error)
}

func (s *postgresStore) RequeueParkedTransactions(ctx context.Context, network string) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE parked_transactions
		SET requeued_at = NOW(), updated_at = NOW()
		WHERE requeued_at IS NULL AND ($1 = '' OR network = $1)`, network)
	if err != nil {
		return 0, fmt.Errorf("requeue parked transactions: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (s *postgresStore) CountParkedTransactions(ctx context.Context, network string) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM parked_transactions
		WHERE ($1 = '' OR network = $1)`, network).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count parked transactions: %w", err)
	}
	return n, nil
}

// MockParkedTransaction is one parked row in the in-memory mock.
type MockParkedTransaction struct {
	Network  string
	TxHash   string
	Requeued bool
}

// SeedParkedTransaction adds a parked transaction to the mock.
func (m *MockStore) SeedParkedTransaction(network, txHash string) {
	m.parkedMu.Lock()
	defer m.parkedMu.Unlock()
	m.parkedTxs = append(m.parkedTxs, MockParkedTransaction{Network: network, TxHash: txHash})
}

// ParkedTransactions returns a copy of the mock's parked rows.
func (m *MockStore) ParkedTransactions() []MockParkedTransaction {
	m.parkedMu.Lock()
	defer m.parkedMu.Unlock()
	return append([]MockParkedTransaction(nil), m.parkedTxs...)
}

func (m *MockStore) RequeueParkedTransactions(_ context.Context, network string) (int64, error) {
	m.parkedMu.Lock()
	defer m.parkedMu.Unlock()
	var n int64
	for i := range m.parkedTxs {
		pt := &m.parkedTxs[i]
		if pt.Requeued || (network != "" && pt.Network != network) {
			continue
		}
		pt.Requeued = true
		n++
	}
	return n, nil
}

func (m *MockStore) CountParkedTransactions(_ context.Context, network string) (int64, error) {
	m.parkedMu.Lock()
	defer m.parkedMu.Unlock()
	var n int64
	for _, pt := range m.parkedTxs {
		if network == "" || pt.Network == network {
			n++
		}
	}
	return n, nil
}
