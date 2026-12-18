package verifier

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sorolens/sorolens/services/indexer/internal/poller"
	"github.com/sorolens/sorolens/services/indexer/internal/sorobanrpc"
)

type LedgerChecksum struct {
	LedgerSeq     int64  `json:"ledger_seq"`
	RpcEventCount int    `json:"rpc_event_count"`
	DbEventCount  int    `json:"db_event_count"`
	RpcTxCount    int    `json:"rpc_tx_count"`
	DbTxCount     int    `json:"db_tx_count"`
	RpcHash       string `json:"rpc_hash"`
	DbHash        string `json:"db_hash"`
	Match         bool   `json:"match"`
	// Available is false when either side could not be read. A failed read is
	// never a successful match; Reason explains which side failed.
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

type VerifyOptions struct {
	Network       string
	StartLedger   int64
	EndLedger     int64
	Repair        bool
	RateLimitPerS int
}

// LedgerIdentities is the equivalent event and transaction identity set for a
// single ledger: event IDs plus distinct transaction hashes.
type LedgerIdentities struct {
	EventIDs []string `json:"event_ids"`
	TxHashes []string `json:"tx_hashes"`
}

// ReferenceRPC is the read-only RPC surface the reference reader needs.
type ReferenceRPC interface {
	GetEvents(ctx context.Context, startLedger, endLedger uint32, filters []poller.EventFilter) (*poller.GetEventsResult, error)
}

// ReferenceReader reads the independent reference identities for one ledger.
type ReferenceReader interface {
	ReadLedger(ctx context.Context, ledgerSeq int64) (LedgerIdentities, error)
}

// RPCReferenceReader is the read-only reference reader backed by the configured
// Soroban RPC client. It never writes and reads one ledger at a time.
type RPCReferenceReader struct {
	rpc ReferenceRPC
}

// NewReferenceReader builds a read-only reference reader over rpc.
func NewReferenceReader(rpc ReferenceRPC) *RPCReferenceReader {
	return &RPCReferenceReader{rpc: rpc}
}

// NewRPCReferenceReader is an explicit alias for NewReferenceReader.
func NewRPCReferenceReader(rpc ReferenceRPC) *RPCReferenceReader {
	return NewReferenceReader(rpc)
}

// ReadLedger fetches the events for ledgerSeq from RPC and derives the event
// ID and transaction-hash identity sets.
func (r *RPCReferenceReader) ReadLedger(ctx context.Context, ledgerSeq int64) (LedgerIdentities, error) {
	if ledgerSeq <= 0 || ledgerSeq > math.MaxUint32 {
		return LedgerIdentities{}, fmt.Errorf("verifier: ledger %d out of range", ledgerSeq)
	}
	if r == nil || r.rpc == nil {
		return LedgerIdentities{}, errors.New("verifier: reference RPC is required")
	}
	start := uint32(ledgerSeq)
	end := start + 1
	res, err := r.rpc.GetEvents(ctx, start, end, []poller.EventFilter{})
	if err != nil {
		return LedgerIdentities{}, fmt.Errorf("get events for ledger %d: %w", ledgerSeq, err)
	}
	if res == nil {
		return LedgerIdentities{}, fmt.Errorf("get events for ledger %d: empty result", ledgerSeq)
	}
	var ids, txs []string
	for _, e := range res.Events {
		if e.Ledger != 0 && e.Ledger != start {
			continue
		}
		if e.ID != "" {
			ids = append(ids, e.ID)
		}
		if e.TxHash != "" {
			txs = append(txs, e.TxHash)
		}
	}
	return normalizeIdentities(LedgerIdentities{EventIDs: ids, TxHashes: txs}), nil
}

type Verifier struct {
	db     *pgxpool.Pool
	rpc    *sorobanrpc.Client
	reader ReferenceReader
}

func NewVerifier(db *pgxpool.Pool, rpc *sorobanrpc.Client) *Verifier {
	v := &Verifier{db: db, rpc: rpc}
	if rpc != nil {
		v.reader = NewReferenceReader(rpc)
	}
	return v
}

// NewVerifierWithReader builds a verifier with an injectable reference reader,
// useful when the reference source is supplied independently of the RPC client.
func NewVerifierWithReader(db *pgxpool.Pool, reader ReferenceReader) *Verifier {
	return &Verifier{db: db, reader: reader}
}

func (v *Verifier) VerifyRange(ctx context.Context, opts VerifyOptions) ([]LedgerChecksum, error) {
	if v == nil || v.db == nil {
		return nil, errors.New("verifier: database pool is required")
	}
	var results []LedgerChecksum
	var ticker *time.Ticker
	if opts.RateLimitPerS > 0 {
		interval := time.Second / time.Duration(opts.RateLimitPerS)
		ticker = time.NewTicker(interval)
		defer ticker.Stop()
	}

	for seq := opts.StartLedger; seq <= opts.EndLedger; seq++ {
		if ticker != nil {
			select {
			case <-ctx.Done():
				return results, ctx.Err()
			case <-ticker.C:
			}
		}

		dbIdentities, dbErr := v.readDBIdentities(ctx, seq)
		var rpcIdentities LedgerIdentities
		var rpcErr error
		if v.reader == nil {
			rpcErr = errors.New("reference reader is not configured")
		} else {
			rpcIdentities, rpcErr = v.reader.ReadLedger(ctx, seq)
		}

		results = append(results, compareLedgerIdentities(seq, dbIdentities, rpcIdentities, dbErr, rpcErr))
	}

	return results, nil
}

// readDBIdentities reads the event IDs and distinct transaction hashes stored
// for one ledger. Read errors are returned rather than replaced by zeroes.
func (v *Verifier) readDBIdentities(ctx context.Context, ledgerSeq int64) (LedgerIdentities, error) {
	rows, err := v.db.Query(ctx, `SELECT id, tx_hash FROM events WHERE ledger = $1`, ledgerSeq)
	if err != nil {
		return LedgerIdentities{}, fmt.Errorf("query events for ledger %d: %w", ledgerSeq, err)
	}
	defer rows.Close()

	var ids, txs []string
	for rows.Next() {
		var id, txHash string
		if err := rows.Scan(&id, &txHash); err != nil {
			return LedgerIdentities{}, fmt.Errorf("scan event for ledger %d: %w", ledgerSeq, err)
		}
		if id != "" {
			ids = append(ids, id)
		}
		if txHash != "" {
			txs = append(txs, txHash)
		}
	}
	if err := rows.Err(); err != nil {
		return LedgerIdentities{}, fmt.Errorf("iterate events for ledger %d: %w", ledgerSeq, err)
	}
	return normalizeIdentities(LedgerIdentities{EventIDs: ids, TxHashes: txs}), nil
}

func normalizeIdentities(in LedgerIdentities) LedgerIdentities {
	return LedgerIdentities{
		EventIDs: uniqueSorted(in.EventIDs),
		TxHashes: uniqueSorted(in.TxHashes),
	}
}

func uniqueSorted(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func identityHash(ids []string) string {
	sum := sha256.Sum256([]byte(strings.Join(ids, "\n")))
	return hex.EncodeToString(sum[:])
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func compareLedgerIdentities(seq int64, db, rpc LedgerIdentities, dbErr, rpcErr error) LedgerChecksum {
	db = normalizeIdentities(db)
	rpc = normalizeIdentities(rpc)
	out := LedgerChecksum{
		LedgerSeq:     seq,
		RpcEventCount: len(rpc.EventIDs),
		DbEventCount:  len(db.EventIDs),
		RpcTxCount:    len(rpc.TxHashes),
		DbTxCount:     len(db.TxHashes),
		RpcHash:       identityHash(append(append([]string{}, rpc.EventIDs...), rpc.TxHashes...)),
		DbHash:        identityHash(append(append([]string{}, db.EventIDs...), db.TxHashes...)),
	}
	if dbErr != nil {
		out.Available = false
		out.Match = false
		out.Reason = "database read unavailable: " + dbErr.Error()
		return out
	}
	if rpcErr != nil {
		out.Available = false
		out.Match = false
		out.Reason = "reference read unavailable: " + rpcErr.Error()
		return out
	}
	out.Available = true
	out.Match = equalStrings(db.EventIDs, rpc.EventIDs) && equalStrings(db.TxHashes, rpc.TxHashes)
	return out
}
