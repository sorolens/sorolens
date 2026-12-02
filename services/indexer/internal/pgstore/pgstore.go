// Package pgstore is the indexer's Postgres-backed poller.Store (issue #500).
//
// It writes to the schema in apps/api/internal/db/migrations, the same tables
// the API reads, and its SQL mirrors apps/api/internal/store so the two
// cannot drift on column names or types. That package cannot be imported from
// here: it sits under apps/api/internal and belongs to a different Go module,
// so Go's internal-package rule forbids the import.
//
// Every batch insert is idempotent. Rows are keyed by their natural primary
// key and conflicts are ignored, so re-indexing a ledger window after a crash
// neither duplicates rows nor fails.
package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sorolens/sorolens/services/indexer/internal/poller"
	"github.com/sorolens/sorolens/services/indexer/internal/scval"
)

// storageHealthyHorizonLedgers mirrors the constant in
// apps/api/internal/store/health_score.go: a live storage entry expiring
// within this many ledgers (~1 day) counts against the TTL health component.
const storageHealthyHorizonLedgers int64 = 17_280

// expiryAlertDefaultThresholdLedgers mirrors
// expiryalert.DefaultThresholdLedgers (issue #510). The runner always passes
// its configured threshold explicitly; this is the defensive fallback so a
// zero threshold can never degrade into "everything is expiring".
const expiryAlertDefaultThresholdLedgers int64 = 5_000

// defaultExpiringStorageEntries and maxExpiringStorageEntries bound the
// per-contract expiry scan, mirroring snapshotStorageLimit's intent in
// apps/api/internal/handler/snapshot_export.go.
const (
	defaultExpiringStorageEntries = 200
	maxExpiringStorageEntries     = 1000
)

// connectTimeout bounds the startup connectivity check.
const connectTimeout = 10 * time.Second

// maxEventInsertAttempts is how many times one event is retried inside the
// batch transaction before it is parked in the DLQ.
const maxEventInsertAttempts = 3

// Compile-time check that Store satisfies the poller's interface.
var _ poller.Store = (*Store)(nil)

// Store implements poller.Store on a pgx connection pool.
type Store struct {
	pool *pgxpool.Pool
}

// New wraps an existing pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Connect opens a pool for dsn and pings the database, so a bad DSN or an
// unreachable server fails at startup with a clear error rather than on the
// first indexing pass.
func Connect(ctx context.Context, dsn string) (*Store, error) {
	if dsn == "" {
		return nil, errors.New("pgstore: DATABASE_URL is not set")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("pgstore: invalid DATABASE_URL: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("pgstore: create pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pgstore: database unreachable at %s:%d: %w", cfg.ConnConfig.Host, cfg.ConnConfig.Port, err)
	}
	return New(pool), nil
}

// Close releases the pool.
func (s *Store) Close() { s.pool.Close() }

// Pool exposes the underlying pool (used by tests and future store surfaces).
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

func networkOrDefault(network string) string {
	if network == "" {
		return "testnet"
	}
	return network
}

// ---- contracts ------------------------------------------------------------

// ListContracts returns up to limit contracts ordered by id. cursor is the
// last id of the previous page ("" for the first); the returned cursor is ""
// once the final page has been read.
func (s *Store) ListContracts(ctx context.Context, cursor string, limit int) ([]poller.Contract, string, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, status, network, COALESCE(wasm_hash, '')
		FROM contracts
		WHERE ($1 = '' OR id > $1)
		ORDER BY id ASC
		LIMIT $2`, cursor, limit+1)
	if err != nil {
		return nil, "", fmt.Errorf("list contracts: %w", err)
	}
	defer rows.Close()

	var out []poller.Contract
	for rows.Next() {
		var c poller.Contract
		if err := rows.Scan(&c.ID, &c.Status, &c.Network, &c.WasmHash); err != nil {
			return nil, "", fmt.Errorf("list contracts scan: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("list contracts: %w", err)
	}

	var next string
	if len(out) > limit {
		out = out[:limit]
		next = out[limit-1].ID
	}
	return out, next, nil
}

// UpdateContractWasmHash records the contract's current on-chain Wasm hash.
func (s *Store) UpdateContractWasmHash(ctx context.Context, contractID, wasmHash string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE contracts SET wasm_hash = $2 WHERE id = $1`, contractID, wasmHash)
	if err != nil {
		return fmt.Errorf("update contract wasm hash: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update contract wasm hash: contract %s not found", contractID)
	}
	return nil
}

// ---- events and invocations -----------------------------------------------

// BatchInsertEvents inserts events, ignoring rows that already exist.
//
// events is partitioned by ledger_closed_at with primary key
// (id, ledger_closed_at), so the conflict clause has no target: it matches
// that key on the partitioned table and plain id on an unpartitioned one.
func (s *Store) BatchInsertEvents(ctx context.Context, events []poller.Event) error {
	if len(events) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	now := time.Now()
	for _, e := range events {
		if err := queueEvent(batch, e, now); err != nil {
			return err
		}
	}
	return execBatch(ctx, s.pool, batch, "batch insert events")
}

// queueEvent adds one idempotent event insert to batch.
func queueEvent(batch *pgx.Batch, e poller.Event, now time.Time) error {
	topics := e.TopicXDR
	if topics == nil {
		topics = []string{}
	}
	topicJSON, err := json.Marshal(topics)
	if err != nil {
		return fmt.Errorf("marshal topic_xdr for event %s: %w", e.ID, err)
	}

	// Decode topics for topic_decoded
	var topicDecoded []any
	var decodeErr error
	for _, topic := range topics {
		sc, err := scval.Decode(topic)
		if err != nil {
			decodeErr = err
			break
		}
		topicDecoded = append(topicDecoded, sc.Value)
	}
	var topicDecodedJSON []byte
	if decodeErr == nil {
		topicDecodedJSON, err = json.Marshal(topicDecoded)
		if err != nil {
			return fmt.Errorf("marshal topic_decoded for event %s: %w", e.ID, err)
		}
	}

	// Decode value for value_decoded
	var valueDecoded any
	if e.ValueXDR != "" {
		sc, err := scval.Decode(e.ValueXDR)
		if err != nil {
			valueDecoded = nil
		} else {
			valueDecoded = sc.Value
		}
	}
	var valueDecodedJSON []byte
	if valueDecoded != nil {
		valueDecodedJSON, err = json.Marshal(valueDecoded)
		if err != nil {
			return fmt.Errorf("marshal value_decoded for event %s: %w", e.ID, err)
		}
	}

	batch.Queue(`
		INSERT INTO events
			(id, contract_id, network, ledger, ledger_closed_at, tx_hash, type,
			 topic_xdr, value_xdr, topic_decoded, value_decoded, in_successful_call, inserted_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		ON CONFLICT DO NOTHING`,
		e.ID, e.ContractID, networkOrDefault(e.Network), int64(e.Ledger), e.LedgerClosedAt, e.TxHash, e.Type,
		topicJSON, e.ValueXDR, topicDecodedJSON, valueDecodedJSON, e.InSuccessfulCall, now,
	)
	return nil
}

// BatchInsertInvocations inserts invocations, ignoring tx hashes already
// stored.
func (s *Store) BatchInsertInvocations(ctx context.Context, invocations []poller.Invocation) error {
	if len(invocations) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	now := time.Now()
	for _, inv := range invocations {
		queueInvocation(batch, inv, now)
	}
	return execBatch(ctx, s.pool, batch, "batch insert invocations")
}

func queueInvocation(batch *pgx.Batch, inv poller.Invocation, now time.Time) {
	batch.Queue(`
		INSERT INTO invocations
			(tx_hash, contract_id, network, ledger, ledger_closed_at, status,
			 result_xdr, application_order, inserted_at,
			 function_name, cpu_insn, mem_byte, ledger_read_byte, ledger_write_byte,
			 failure_category, failure_code)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		ON CONFLICT (tx_hash) DO NOTHING`,
		inv.TxHash, inv.ContractID, networkOrDefault(inv.Network), int64(inv.Ledger), inv.LedgerClosedAt, inv.Status,
		inv.ResultXDR, inv.ApplicationOrder, now,
		nullableString(inv.FunctionName), inv.CPUInsn, inv.MemByte, inv.LedgerReadByte, inv.LedgerWriteByte,
		nullableString(inv.FailureCategory), nullableString(inv.FailureCode),
	)
}

// nullableString maps "" to SQL NULL so an unknown function name is not
// stored as an empty string.
func nullableString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// batchSender is the shared statement surface of a pool and a transaction.
type batchSender interface {
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

func execBatch(ctx context.Context, sender batchSender, batch *pgx.Batch, what string) error {
	br := sender.SendBatch(ctx, batch)
	for i := 0; i < batch.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			br.Close() //nolint:errcheck
			return fmt.Errorf("%s: %w", what, err)
		}
	}
	if err := br.Close(); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// BatchInsertWithCursor commits a poll window as one transaction: events,
// invocations, the contract's sync state and the network cursor either all
// persist or none do. A rejected event is retried inside a savepoint, then
// parked in the dead-letter queue within the same transaction, so the cursor
// only moves past a window whose rows are all durable somewhere.
func (s *Store) BatchInsertWithCursor(ctx context.Context, network string, ledger uint32, events []poller.Event, invocations []poller.Invocation, syncState poller.SyncState) ([]poller.FailedEvent, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("batch insert with cursor: begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	now := time.Now()
	parked, err := insertWindowRows(ctx, tx, events, invocations, now)
	if err != nil {
		return nil, err
	}

	if syncState.ContractID != "" {
		if err := upsertSyncState(ctx, tx, syncState, now); err != nil {
			return nil, err
		}
	}
	if err := setIndexerCursor(ctx, tx, network, ledger); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("batch insert with cursor: commit: %w", err)
	}
	return parked, nil
}

// insertWindowRows writes a window's events and invocations inside tx. Events
// the database rejects are parked in the dead-letter queue and returned.
func insertWindowRows(ctx context.Context, tx pgx.Tx, events []poller.Event, invocations []poller.Invocation, now time.Time) ([]poller.FailedEvent, error) {
	var parked []poller.FailedEvent
	for _, e := range events {
		rejected, cause, err := insertEventAttempts(ctx, tx, e, now)
		if err != nil {
			return nil, err
		}
		if !rejected {
			continue
		}
		fe, err := parkedEvent(e, cause)
		if err != nil {
			return nil, err
		}
		if err := insertFailedEvent(ctx, tx, fe); err != nil {
			return nil, fmt.Errorf("park event %s in DLQ: %w", e.ID, err)
		}
		parked = append(parked, fe)
	}

	if len(invocations) > 0 {
		batch := &pgx.Batch{}
		for _, inv := range invocations {
			queueInvocation(batch, inv, now)
		}
		if err := execBatch(ctx, tx, batch, "batch insert invocations"); err != nil {
			return nil, err
		}
	}
	return parked, nil
}

// insertEventAttempts tries one event up to maxEventInsertAttempts times,
// each inside its own savepoint. A failed statement leaves the surrounding
// transaction aborted until the savepoint is rolled back, so isolating each
// attempt is what lets one bad event be parked without discarding the rest of
// the window. rejected reports that the event should be parked; cause is the
// last insert error.
func insertEventAttempts(ctx context.Context, tx pgx.Tx, e poller.Event, now time.Time) (rejected bool, cause, err error) {
	for attempt := 1; attempt <= maxEventInsertAttempts; attempt++ {
		sp, err := tx.Begin(ctx)
		if err != nil {
			return false, nil, fmt.Errorf("create event savepoint: %w", err)
		}
		batch := &pgx.Batch{}
		if qerr := queueEvent(batch, e, now); qerr != nil {
			_ = sp.Rollback(ctx)
			return true, qerr, nil
		}
		if ierr := execBatch(ctx, sp, batch, "insert event"); ierr != nil {
			if rbErr := sp.Rollback(ctx); rbErr != nil {
				return false, nil, fmt.Errorf("roll back event %s: %w", e.ID, rbErr)
			}
			cause = ierr
			continue
		}
		if cerr := sp.Commit(ctx); cerr != nil {
			return false, nil, fmt.Errorf("release event savepoint %s: %w", e.ID, cerr)
		}
		return false, nil, nil
	}
	return true, cause, nil
}

// parkedEvent builds the DLQ row for an event that exhausted its retries.
// EventPayload is what the requeue endpoint re-inserts, so it carries the
// JSON-serialized poller Event.
func parkedEvent(e poller.Event, cause error) (poller.FailedEvent, error) {
	payload, err := json.Marshal(e)
	if err != nil {
		return poller.FailedEvent{}, fmt.Errorf("marshal event %s for DLQ: %w", e.ID, err)
	}
	msg := "insert retries exhausted"
	if cause != nil {
		msg = cause.Error()
	}
	return poller.FailedEvent{
		EventID:      e.ID,
		ContractID:   e.ContractID,
		Network:      e.Network,
		EventPayload: payload,
		ErrorMessage: msg,
		Attempts:     maxEventInsertAttempts,
	}, nil
}

// execer is the shared statement surface of a pool and a transaction.
type execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// InsertParkedTransaction records a transaction whose fetch failed after
// retries (issue #780). Re-parking the same transaction refreshes the error,
// bumps the attempt count and clears any pending requeue.
func (s *Store) InsertParkedTransaction(ctx context.Context, network, contractID, txHash, errMsg string) error {
	now := time.Now().UTC()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO parked_transactions
			(network, contract_id, tx_hash, error_message, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$5)
		ON CONFLICT (network, tx_hash) DO UPDATE SET
			contract_id   = EXCLUDED.contract_id,
			error_message = EXCLUDED.error_message,
			attempts      = parked_transactions.attempts + 1,
			requeued_at   = NULL,
			updated_at    = EXCLUDED.updated_at`,
		networkOrDefault(network), contractID, txHash, errMsg, now,
	)
	if err != nil {
		return fmt.Errorf("insert parked transaction: %w", err)
	}
	return nil
}

// ListRequeuedParkedTransactions returns the parked transactions of a
// contract that were requeued, oldest requeue first.
func (s *Store) ListRequeuedParkedTransactions(ctx context.Context, contractID string, limit int) ([]poller.ParkedTransaction, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT network, contract_id, tx_hash, error_message
		FROM parked_transactions
		WHERE contract_id = $1 AND requeued_at IS NOT NULL
		ORDER BY requeued_at, id
		LIMIT $2`, contractID, limit)
	if err != nil {
		return nil, fmt.Errorf("list requeued parked transactions: %w", err)
	}
	defer rows.Close()
	var out []poller.ParkedTransaction
	for rows.Next() {
		var pt poller.ParkedTransaction
		if err := rows.Scan(&pt.Network, &pt.ContractID, &pt.TxHash, &pt.ErrorMessage); err != nil {
			return nil, fmt.Errorf("scan parked transaction: %w", err)
		}
		out = append(out, pt)
	}
	return out, rows.Err()
}

// ResolveParkedTransaction deletes a parked transaction after its invocation
// was stored.
func (s *Store) ResolveParkedTransaction(ctx context.Context, network, txHash string) error {
	if _, err := s.pool.Exec(ctx,
		`DELETE FROM parked_transactions WHERE network = $1 AND tx_hash = $2`,
		networkOrDefault(network), txHash,
	); err != nil {
		return fmt.Errorf("resolve parked transaction: %w", err)
	}
	return nil
}

// InsertFailedEvent parks an event in the dead-letter queue, replacing an
// earlier failure of the same event.
func (s *Store) InsertFailedEvent(ctx context.Context, fe poller.FailedEvent) error {
	return insertFailedEvent(ctx, s.pool, fe)
}

// CountFailedEvents returns the number of events parked in the DLQ for a
// network.
func (s *Store) CountFailedEvents(ctx context.Context, network string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM failed_events WHERE network = $1`,
		networkOrDefault(network)).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count failed events: %w", err)
	}
	return n, nil
}

func (s *Store) RecordTTLOperation(ctx context.Context, op poller.TTLOperation) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO ttl_history
			(contract_id, network, tx_hash, ledger, ledger_closed_at,
			 op_type, key_xdr, old_live_ledger, new_live_ledger, inserted_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
		ON CONFLICT (contract_id, tx_hash, key_xdr) DO NOTHING`,
		op.ContractID, op.Network, op.TxHash, op.Ledger, op.LedgerClosedAt,
		op.OpType, op.KeyXDR, op.OldLiveLedger, op.NewLiveLedger,
	)
	return err
}

func insertFailedEvent(ctx context.Context, q execer, fe poller.FailedEvent) error {
	attempts := fe.Attempts
	if attempts <= 0 {
		attempts = 3
	}
	_, err := q.Exec(ctx, `
		INSERT INTO failed_events
			(event_id, contract_id, network, event_payload, error_message, attempts, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (event_id) DO UPDATE SET
			contract_id    = EXCLUDED.contract_id,
			network        = EXCLUDED.network,
			event_payload  = EXCLUDED.event_payload,
			error_message  = EXCLUDED.error_message,
			attempts       = EXCLUDED.attempts,
			created_at     = EXCLUDED.created_at`,
		fe.EventID, fe.ContractID, networkOrDefault(fe.Network), fe.EventPayload,
		fe.ErrorMessage, attempts, time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("insert failed event: %w", err)
	}
	return nil
}

// ---- sync state and cursors -----------------------------------------------

// GetSyncState returns the contract's indexing cursor, or a zero LastLedger
// when the contract has never been indexed.
func (s *Store) GetSyncState(ctx context.Context, contractID string) (poller.SyncState, error) {
	var last int64
	err := s.pool.QueryRow(ctx, `SELECT last_ledger FROM sync_state WHERE contract_id = $1`, contractID).Scan(&last)
	if errors.Is(err, pgx.ErrNoRows) {
		return poller.SyncState{ContractID: contractID}, nil
	}
	if err != nil {
		return poller.SyncState{}, fmt.Errorf("get sync state: %w", err)
	}
	return poller.SyncState{ContractID: contractID, LastLedger: uint32(last)}, nil
}

// UpsertSyncState records the last fully indexed ledger for a contract and
// clears any previous error.
func (s *Store) UpsertSyncState(ctx context.Context, st poller.SyncState) error {
	return upsertSyncState(ctx, s.pool, st, time.Now())
}

func upsertSyncState(ctx context.Context, q execer, st poller.SyncState, now time.Time) error {
	_, err := q.Exec(ctx, `
		INSERT INTO sync_state (contract_id, last_ledger, last_run_at, error_message, updated_at)
		VALUES ($1, $2, $3, NULL, $3)
		ON CONFLICT (contract_id) DO UPDATE SET
			last_ledger   = EXCLUDED.last_ledger,
			last_run_at   = EXCLUDED.last_run_at,
			error_message = NULL,
			updated_at    = EXCLUDED.updated_at`,
		st.ContractID, int64(st.LastLedger), now,
	)
	if err != nil {
		return fmt.Errorf("upsert sync state: %w", err)
	}
	return nil
}

// GetIndexerCursor returns the last committed ledger for a network, or 0.
func (s *Store) GetIndexerCursor(ctx context.Context, network string) (uint32, error) {
	var ledger int64
	err := s.pool.QueryRow(ctx, `SELECT ledger FROM indexer_cursors WHERE network = $1`, networkOrDefault(network)).Scan(&ledger)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("get indexer cursor: %w", err)
	}
	return uint32(ledger), nil
}

// SetIndexerCursor advances the network cursor; it never moves backwards.
func (s *Store) SetIndexerCursor(ctx context.Context, network string, ledger uint32) error {
	return setIndexerCursor(ctx, s.pool, network, ledger)
}

func setIndexerCursor(ctx context.Context, q execer, network string, ledger uint32) error {
	_, err := q.Exec(ctx, `
		INSERT INTO indexer_cursors (network, ledger, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (network) DO UPDATE SET
			ledger = GREATEST(indexer_cursors.ledger, EXCLUDED.ledger),
			updated_at = NOW()`, networkOrDefault(network), int64(ledger))
	if err != nil {
		return fmt.Errorf("set indexer cursor: %w", err)
	}
	return nil
}

// ---- partitions -----------------------------------------------------------

// CreateNextMonthPartition creates next month's events partition if missing.
func (s *Store) CreateNextMonthPartition(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `SELECT create_next_month_partition()`); err != nil {
		return fmt.Errorf("create next month partition: %w", err)
	}
	return nil
}

// CreateMonthlyPartitionIfNotExists creates the events partition for a month.
func (s *Store) CreateMonthlyPartitionIfNotExists(ctx context.Context, year int, month int) error {
	if _, err := s.pool.Exec(ctx, `SELECT create_monthly_partition($1, $2)`, year, month); err != nil {
		return fmt.Errorf("create monthly partition %04d-%02d: %w", year, month, err)
	}
	return nil
}

// ---- anomaly and health -----------------------------------------------------

// RecentHourlyActivity returns one bucket per hour for the last `hours`
// hours, oldest first, with zero buckets for idle hours.
func (s *Store) RecentHourlyActivity(ctx context.Context, contractID string, hours int) ([]poller.HourlyActivity, error) {
	if hours <= 0 {
		hours = 24
	}
	if hours > 24*31 {
		hours = 24 * 31
	}
	rows, err := s.pool.Query(ctx, `
		WITH buckets AS (
			SELECT date_trunc('hour', d) AS hour
			FROM generate_series(now() - ($2::int || ' hours')::interval, now(), '1 hour') AS d
		)
		SELECT b.hour,
		       COALESCE(ev.events, 0)       AS events,
		       COALESCE(inv.invocations, 0) AS invocations,
		       COALESCE(inv.cpu, 0)         AS cpu,
		       COALESCE(inv.fees, 0)        AS fees
		FROM buckets b
		LEFT JOIN (
			SELECT date_trunc('hour', ledger_closed_at) AS hour,
			       COUNT(*)                             AS events
			FROM events
			WHERE contract_id = $1
			  AND ledger_closed_at >= now() - ($2::int || ' hours')::interval
			GROUP BY 1
		) ev ON ev.hour = b.hour
		LEFT JOIN (
			SELECT date_trunc('hour', ledger_closed_at)   AS hour,
			       COUNT(*)                               AS invocations,
			       COALESCE(SUM(cpu_insn), 0)             AS cpu,
			       COALESCE(SUM(resource_fee_charged), 0) AS fees
			FROM invocations
			WHERE contract_id = $1
			  AND ledger_closed_at >= now() - ($2::int || ' hours')::interval
			GROUP BY 1
		) inv ON inv.hour = b.hour
		ORDER BY b.hour ASC`,
		contractID, hours,
	)
	if err != nil {
		return nil, fmt.Errorf("hourly activity: %w", err)
	}
	defer rows.Close()

	var out []poller.HourlyActivity
	for rows.Next() {
		var a poller.HourlyActivity
		var cpu, fees float64
		if err := rows.Scan(&a.Hour, &a.EventCount, &a.InvokeCount, &cpu, &fees); err != nil {
			return nil, fmt.Errorf("hourly activity scan: %w", err)
		}
		a.CPU = int64(cpu)
		a.Fees = int64(fees)
		out = append(out, a)
	}
	return out, rows.Err()
}

// InsertAlert persists an anomaly alert, de-duplicated on (tx_hash,
// contract_id).
func (s *Store) InsertAlert(ctx context.Context, a poller.Alert) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO contract_alerts (contract_id, severity, message, ledger, tx_hash, timestamp)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (tx_hash, contract_id) DO NOTHING`,
		a.ContractID, a.Severity, a.Message, a.Ledger, a.TxHash, a.Timestamp,
	)
	if err != nil {
		return fmt.Errorf("insert alert: %w", err)
	}
	return nil
}

// AlertExists reports whether an alert row with this synthetic de-duplication
// key was already recorded for the contract (issue #510). The jobs that raise
// synthetic alerts (anomaly, expiry) use it to skip re-dispatching to the
// webhooks when the underlying state has not changed since the last pass;
// InsertAlert's ON CONFLICT clause keeps the row itself idempotent.
func (s *Store) AlertExists(ctx context.Context, txHash, contractID string) (bool, error) {
	if txHash == "" {
		return false, errors.New("alert exists: tx_hash is required")
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM contract_alerts
			WHERE tx_hash = $1 AND contract_id = $2
		)`, txHash, contractID,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("alert exists: %w", err)
	}
	return exists, nil
}

// ExpiringStorageEntries returns up to limit live storage entries of
// contractID whose TTL runs out within thresholdLedgers ledgers of the
// contract's last indexed ledger, soonest expiry first (issue #510).
//
// The reference ledger is sync_state.last_ledger for the contract, exactly as
// the TTL component of the health score computes it, so the scan measures the
// same horizon the API reports. Entries already past their
// live_until_ledger still count — they need attention even more urgently — and
// entries with a NULL TTL (unbounded/deleted bookkeeping rows) never do.
//
// limit bounds the scan so a contract with a huge storage footprint cannot turn
// every pass into an unbounded query.
func (s *Store) ExpiringStorageEntries(ctx context.Context, contractID string, thresholdLedgers int64, limit int) ([]poller.ExpiringStorageEntry, error) {
	if thresholdLedgers <= 0 {
		thresholdLedgers = expiryAlertDefaultThresholdLedgers
	}
	if limit <= 0 || limit > maxExpiringStorageEntries {
		limit = defaultExpiringStorageEntries
	}
	rows, err := s.pool.Query(ctx, `
		SELECT key_xdr, durability, live_until_ledger
		FROM storage_entries
		WHERE contract_id = $1
		  AND status = 'live'
		  AND live_until_ledger IS NOT NULL
		  AND live_until_ledger <= COALESCE((SELECT MAX(last_ledger) FROM sync_state WHERE contract_id = $1), 0) + $2
		ORDER BY live_until_ledger ASC, key_xdr ASC
		LIMIT $3`,
		contractID, thresholdLedgers, limit+1,
	)
	if err != nil {
		return nil, fmt.Errorf("expiring storage entries: %w", err)
	}
	defer rows.Close()

	var out []poller.ExpiringStorageEntry
	for rows.Next() {
		var e poller.ExpiringStorageEntry
		if err := rows.Scan(&e.KeyXDR, &e.Durability, &e.LiveUntilLedger); err != nil {
			return nil, fmt.Errorf("expiring storage entries scan: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("expiring storage entries: %w", err)
	}
	// Fetch limit+1 so the caller's own truncation notice stays honest: never
	// hand back a full page that is silently exactly the cap.
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// AlertSubscription mirrors store.AlertSubscription from
// apps/api/internal/store (and watchdog.AlertSubscription): the indexer cannot
// import either package across module boundaries, so the notification
// surface it dispatches through is carried here as a local type.
type AlertSubscription struct {
	ID             string
	ContractID     string
	WebhookURL     string
	SeverityFilter string
	// ChannelType selects the payload format; empty means webhook.
	ChannelType string
	// RoutingKey is the PagerDuty integration key (pagerduty only).
	RoutingKey string
	// SigningSecret is the whsec_... key used to sign outgoing deliveries.
	SigningSecret string
}

// ListAlertSubscriptions returns the alert subscriptions configured for a
// contract. The indexer's expiry alerting uses it to reach the webhooks the
// user registered through the API (issue #510); a contract with no
// subscriptions yields no rows and no error.
//
// alert_subscriptions references monitored_contracts, so contracts that were
// never registered with the watchdog simply have nothing to list.
func (s *Store) ListAlertSubscriptions(ctx context.Context, contractID string) ([]AlertSubscription, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, contract_id, webhook_url, severity_filter, channel_type, routing_key, signing_secret
		FROM alert_subscriptions
		WHERE contract_id = $1
		ORDER BY created_at ASC`, contractID,
	)
	if err != nil {
		return nil, fmt.Errorf("list alert subscriptions: %w", err)
	}
	defer rows.Close()

	var out []AlertSubscription
	for rows.Next() {
		var sub AlertSubscription
		if err := rows.Scan(&sub.ID, &sub.ContractID, &sub.WebhookURL,
			&sub.SeverityFilter, &sub.ChannelType, &sub.RoutingKey, &sub.SigningSecret); err != nil {
			return nil, fmt.Errorf("list alert subscriptions scan: %w", err)
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

// ContractHealthInputs gathers the raw signals behind the health score.
func (s *Store) ContractHealthInputs(ctx context.Context, contractID string) (poller.HealthInputs, error) {
	var in poller.HealthInputs

	if err := s.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM((status = 'Healthy')::int), 0),
			COUNT(*),
			COALESCE((SELECT status FROM monitored_contracts WHERE contract_id = $1), '')
		FROM (
			SELECT status FROM health_checks WHERE contract_id = $1 ORDER BY timestamp DESC LIMIT 100
		) recent`, contractID,
	).Scan(&in.HealthyChecks, &in.TotalChecks, &in.WatchdogStatus); err != nil {
		return in, fmt.Errorf("watchdog health inputs: %w", err)
	}

	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE status <> 'SUCCESS')
		FROM invocations
		WHERE contract_id = $1
		  AND ledger_closed_at >= NOW() - INTERVAL '24 hours'`, contractID,
	).Scan(&in.TotalInvocations, &in.FailedInvocations); err != nil {
		return in, fmt.Errorf("invocation health inputs: %w", err)
	}

	activity, err := s.RecentHourlyActivity(ctx, contractID, 24)
	if err != nil {
		return in, fmt.Errorf("activity health inputs: %w", err)
	}
	in.Activity = activity

	if err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status = 'live'),
			COUNT(*) FILTER (
				WHERE status = 'live'
				  AND live_until_ledger IS NOT NULL
				  AND live_until_ledger <= COALESCE((SELECT MAX(last_ledger) FROM sync_state WHERE contract_id = $1), 0) + $2
			)
		FROM storage_entries
		WHERE contract_id = $1`, contractID, storageHealthyHorizonLedgers,
	).Scan(&in.TotalStorage, &in.ExpiringStorage); err != nil {
		return in, fmt.Errorf("storage health inputs: %w", err)
	}
	return in, nil
}

// UpsertContractHealthScore caches a computed health score.
func (s *Store) UpsertContractHealthScore(ctx context.Context, h poller.ContractHealthScore) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO contract_health_scores
			(contract_id, score, component_uptime, component_error_rate,
			 component_performance, component_storage_ttl, computed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (contract_id) DO UPDATE SET
			score                 = EXCLUDED.score,
			component_uptime      = EXCLUDED.component_uptime,
			component_error_rate  = EXCLUDED.component_error_rate,
			component_performance = EXCLUDED.component_performance,
			component_storage_ttl = EXCLUDED.component_storage_ttl,
			computed_at           = EXCLUDED.computed_at`,
		h.ContractID, h.Score, h.ComponentUptime, h.ComponentErrorRate,
		h.ComponentPerformance, h.ComponentStorageTTL, h.ComputedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert contract health score: %w", err)
	}
	return nil
}

// ---- upgrades and Wasm cache ------------------------------------------------

// InsertContractUpgrade records a Wasm hash change, ignoring duplicates of the
// same (contract, tx).
func (s *Store) InsertContractUpgrade(ctx context.Context, u poller.ContractUpgrade) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO contract_upgrades (contract_id, from_hash, to_hash, ledger, tx_hash, at)
		VALUES ($1,$2,$3,$4,NULLIF($5,''),$6)
		ON CONFLICT (contract_id, tx_hash) DO NOTHING`,
		u.ContractID, u.FromHash, u.ToHash, int64(u.Ledger), u.TxHash, u.At,
	)
	if err != nil {
		return fmt.Errorf("insert contract upgrade: %w", err)
	}
	return nil
}

// ---- storage snapshots (issue #503) ----------------------------------------

// UpsertStorageEntries upserts storage entry snapshots for a contract.
func (s *Store) UpsertStorageEntries(ctx context.Context, entries []poller.StorageEntry) error {
	if len(entries) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, e := range entries {
		batch.Queue(`
			INSERT INTO storage_entries
				(contract_id, network, key_xdr, value_xdr, durability,
				 live_until_ledger, last_modified_ledger, status, last_seen_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,'live',NOW())
			ON CONFLICT (contract_id, key_xdr) DO UPDATE
			  SET value_xdr            = EXCLUDED.value_xdr,
			      network              = EXCLUDED.network,
			      durability           = EXCLUDED.durability,
			      live_until_ledger    = EXCLUDED.live_until_ledger,
			      last_modified_ledger = EXCLUDED.last_modified_ledger,
			      status               = 'live',
			      last_seen_at         = NOW()`,
			e.ContractID, networkOrDefault(e.Network), e.KeyXDR, e.ValueXDR, e.Durability,
			nullableInt64(e.LiveUntilLedger), nullableInt64(e.LastModifiedLedger),
		)
	}
	return execBatch(ctx, s.pool, batch, "upsert storage entries")
}

// ListStorageKeys returns key_xdr values of all live storage entries for contractID.
func (s *Store) ListStorageKeys(ctx context.Context, contractID string) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT key_xdr FROM storage_entries WHERE contract_id = $1 AND status = 'live'`,
		contractID)
	if err != nil {
		return nil, fmt.Errorf("list storage keys: %w", err)
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, fmt.Errorf("scan storage key: %w", err)
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

// MarkStorageEntriesArchived sets status = 'archived' for entries of contractID
// that are not in activeKeys (i.e. they were absent from the latest snapshot).
func (s *Store) MarkStorageEntriesArchived(ctx context.Context, contractID string, activeKeys []string) error {
	if len(activeKeys) == 0 {
		_, err := s.pool.Exec(ctx,
			`UPDATE storage_entries SET status = 'archived' WHERE contract_id = $1 AND status = 'live'`,
			contractID)
		if err != nil {
			return fmt.Errorf("archive all storage entries: %w", err)
		}
		return nil
	}
	_, err := s.pool.Exec(ctx,
		`UPDATE storage_entries SET status = 'archived'
		 WHERE contract_id = $1 AND status = 'live' AND key_xdr != ALL($2)`,
		contractID, activeKeys)
	if err != nil {
		return fmt.Errorf("archive stale storage entries: %w", err)
	}
	return nil
}

// nullableInt64 maps 0 to nil (SQL NULL) so a missing ledger sequence is not
// stored as 0. pgx accepts an interface{} with nil as NULL.
func nullableInt64(v int64) interface{} {
	if v == 0 {
		return nil
	}
	return v
}

// HasContractWasm reports whether the Wasm for wasmHash is cached.
func (s *Store) HasContractWasm(ctx context.Context, wasmHash string) (bool, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM contract_wasm WHERE wasm_hash = $1)`, wasmHash,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("has contract wasm: %w", err)
	}
	return exists, nil
}

// UpsertContractWasm caches Wasm bytes under their content hash.
func (s *Store) UpsertContractWasm(ctx context.Context, wasmHash string, code []byte) error {
	if wasmHash == "" {
		return errors.New("upsert contract wasm: empty hash")
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO contract_wasm (wasm_hash, code, size_bytes, fetched_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (wasm_hash) DO NOTHING`,
		wasmHash, code, len(code),
	)
	if err != nil {
		return fmt.Errorf("upsert contract wasm: %w", err)
	}
	return nil
}
