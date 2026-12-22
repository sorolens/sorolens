package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sorolens/sorolens/apps/api/failurecategory"
)

// FullStore combines every store interface: all of them are implemented by
// the postgres backend and the in-memory MockStore.
type FullStore interface {
	Store
	ContractBulkStore
	ContractTokenStore
	QueryStore
	LiveStore
	ArchiveStore
	WatchdogStore
	ContractUpgradeStore
	ContractSpecStore
	ContractEventSchemaStore
	ContractTagStore
	ContractNoteStore
	HealthScoreStore
	APIKeyStore
	ReportSubscriptionStore
	AlertSubscriptionStore
	AlertGroupStore
	WatchlistStore
	UserStore
	PerformanceStore
	GroupStore
	ContractWasmStore
	GlobalEventStore
	ContractVerificationStore
	LabelStore
	FailedEventStore
	ParkedTransactionStore
	AlertRuleStore
	WatchedAccountStore
	AuditStore
	ExportJobStore
	UsageStore
	MaintenanceStore
	PushSubscriptionStore
	EscalationPolicyStore
	TTLHistoryStore
	DeliveryStore
	IdempotencyStore
	TokenTransferStore
}

// NewFullStore returns a FullStore backed by the given pool.
func NewFullStore(pool *pgxpool.Pool) FullStore {
	return &postgresStore{pool: pool}
}

// NewStoreWithReplica returns a FullStore backed by a primary pool and a replica read pool with lag guarding.
func NewStoreWithReplica(primaryPool, readPool *pgxpool.Pool, guard *ReplicaLagGuard) FullStore {
	return &postgresStore{
		pool:            primaryPool,
		readPool:        readPool,
		replicaLagGuard: guard,
	}
}

// EventFilters holds optional query filters for listing events.
type EventFilters struct {
	Type    string
	Network string
	// Topic matches events whose decoded topic list contains the given value
	// (JSONB containment). See topicFilterJSON for the accepted encodings.
	Topic            string
	From             uint32
	To               uint32
	InSuccessfulCall *bool
}

// InvocationFilters holds optional query filters for listing invocations.
type InvocationFilters struct {
	// ContractID restricts a cross-contract listing to one contract. The
	// per-contract listing passes the id as a separate argument and leaves
	// this empty.
	ContractID   string
	Status       string
	FunctionName string
	Network      string
	From         uint32
	To           uint32
	// Since and Until are inclusive bounds on ledger_closed_at. The
	// per-contract listing ignores them; the global listing uses them for its
	// date-range filter.
	Since *time.Time
	Until *time.Time
	// FailureCategory restricts the listing to failed invocations of one
	// category (issue #806). The handler validates it against
	// failurecategory.All.
	FailureCategory string
}

// StorageFilters holds optional query filters for listing storage entries.
type StorageFilters struct {
	// ExpiringWithin selects live entries in [synced ledger, synced ledger + horizon].
	// Missing sync data produces an empty result, never an assumed ledger zero.
	ExpiringWithin *uint32
	Durability     string
	Status         string
	Network        string
}

// ContractStats holds per-contract aggregated statistics.
type ContractStats struct {
	EventCount            int64
	InvocationCount       int64
	StorageCount          int64
	LastSyncedLedger      uint32
	WindowEventCount      int64
	WindowInvocationCount int64
	WindowDuration        string
}

// InvocationWindowStats aggregates invocation outcomes and resource usage for
// one time window. Fee is in stroops and CPU is in instructions.
type InvocationWindowStats struct {
	InvocationCount   int64
	FailedInvocations int64
	FailureRate       float64
	AvgFee            float64
	P95Fee            float64
	AvgCPU            float64
	P95CPU            float64
	// FailuresByCategory counts the window's classified failures per
	// failurecategory value (issue #806). Every category is present, with
	// zero when it has no failures.
	FailuresByCategory map[string]int64
	// Fee breakdown aggregates (issue #805).
	AvgInclusionFee float64
	P95InclusionFee float64
	AvgResourceFee  float64
	P95ResourceFee  float64
	TotalFeeRefund  float64
}

// ContractInvocationStats contains the fixed windows exposed by the contract
// invocation stats endpoint.
type ContractInvocationStats struct {
	Last24Hours InvocationWindowStats
	Last7Days   InvocationWindowStats
	Last30Days  InvocationWindowStats
}

// HourlyActivity holds one hour bucket of contract activity (hour start, UTC).
// It backs the indexer's anomaly detector window (issue #136).
type HourlyActivity struct {
	Hour        time.Time // hour start, UTC
	EventCount  int64
	InvokeCount int64
	CPU         int64 // sum of cpu_insn
	Fees        int64 // sum of resource fees, stroops
}

// DailyAggregate holds one calendar day of contract activity. Fees are the
// sum of resource fees charged across invocations (stroops). The forecast
// feature fits trend + weekly seasonality over these cheap aggregate scans
// rather than over raw rows.
type DailyAggregate struct {
	Day         time.Time // midnight UTC
	Fee         float64
	Invocations float64
	Events      float64
}

// LedgerSummary holds aggregate data for a single ledger sequence.
type LedgerSummary struct {
	Sequence        uint32                    `json:"sequence"`
	ClosedAt        time.Time                 `json:"closed_at"`
	TxCount         int64                     `json:"tx_count"`
	InvocationCount int64                     `json:"invocation_count"`
	FailedCount     int64                     `json:"failed_count"`
	EventCount      int64                     `json:"event_count"`
	TopContracts    []ContractActivitySummary `json:"top_contracts"`
}

// ContractActivitySummary is one entry in LedgerSummary.TopContracts.
type ContractActivitySummary struct {
	ContractID  string `json:"contract_id"`
	EventCount  int64  `json:"event_count"`
	InvokeCount int64  `json:"invocation_count"`
}

// ResourceTrendBucket is one UTC day of averaged per-invocation resource
// usage for a contract. It backs GET /api/v1/contracts/{id}/resource-trend
// (issue #600), replacing the dashboard's client-side paging over raw
// invocations.
type ResourceTrendBucket struct {
	Day        time.Time // midnight UTC
	AvgCPUInsn float64
	AvgMemByte float64
	AvgFee     float64
	Count      int64
}

// QueryStore provides read-only querying methods needed by the HTTP API.
type QueryStore interface {
	ListEvents(ctx context.Context, contractID, cursor string, limit int, f EventFilters) ([]Event, string, error)
	ListInvocations(ctx context.Context, contractID, cursor string, limit int, f InvocationFilters) ([]Invocation, string, error)

	// GetInvocation returns the single invocation row identified by its tx
	// hash (the table's primary key), or ErrNotFound. It is the root row of a
	// transaction's call graph.
	GetInvocation(ctx context.Context, txHash string) (Invocation, error)

	// GetInvocationWithEvents returns the invocation for the given contract and
	// transaction hash, paired with all events emitted in that transaction.
	// Returns ErrNotFound when the invocation does not exist or does not belong
	// to the contract.
	GetInvocationWithEvents(ctx context.Context, contractID, txHash string) (Invocation, []Event, error)
	// GetCallEdges returns every cross-contract call edge recorded for a
	// transaction, parent before child (which is the order of the
	// deterministic span ids).
	GetCallEdges(ctx context.Context, txHash string) ([]CallEdge, error)
	// ListAllInvocations lists invocations across every tracked contract,
	// newest first (ledger DESC, tx_hash DESC). cursorLedger/cursorTxHash carry
	// the keyset position from a previous page; a zero ledger starts at the
	// newest row. It returns the next page's cursor components, which are zero
	// and empty when the page returned is the last one.
	ListAllInvocations(ctx context.Context, cursorLedger uint32, cursorTxHash string, limit int, f InvocationFilters) ([]Invocation, uint32, string, error)

	// GetEventsByTxHash returns all events emitted in the given transaction,
	// ordered ledger ASC, id ASC. Returns an empty slice (not ErrNotFound) when
	// no events are recorded for that tx_hash.
	GetEventsByTxHash(ctx context.Context, txHash string) ([]Event, error)

	// GetLedgerSummary returns aggregated stats for the given ledger sequence.
	// Returns ErrNotFound when the ledger has no indexed data.
	GetLedgerSummary(ctx context.Context, sequence uint32, network string) (LedgerSummary, error)
	ListStorageEntries(ctx context.Context, contractID, cursor string, limit int, f StorageFilters) ([]StorageEntry, string, error)
	GetContractStats(ctx context.Context, contractID, window string) (ContractStats, error)
	GetContractInvocationStats(ctx context.Context, contractID string) (ContractInvocationStats, error)
	GetContractResourcePercentiles(ctx context.Context, contractID, window string) (ResourcePercentiles, error)
	RecentEvents(ctx context.Context, contractID string, limit int) ([]Event, error)
	// RecentInvocations returns the most recent invocations for a contract,
	// newest first, capped at limit. Like RecentEvents it backs single-call
	// "latest invocation" lookups (e.g. the dashboard summary) without walking
	// the ascending paginated list.
	RecentInvocations(ctx context.Context, contractID string, limit int) ([]Invocation, error)

	// GetResourceTrend returns one bucket per UTC day for the trailing `days`
	// days, oldest first. Days without invocations yield a zero bucket so the
	// chart gets a contiguous series in a single request.
	GetResourceTrend(ctx context.Context, contractID string, days int) ([]ResourceTrendBucket, error)

	// StreamEventsCSV streams contract events as CSV without buffering all rows.
	// The caller is responsible for setting appropriate HTTP headers.
	StreamEventsCSV(ctx context.Context, contractID string, f EventFilters, w io.Writer) error

	// ContractFirstLedger returns the earliest ledger for which the contract
	// has indexed data (events or invocations). It returns 0 when nothing has
	// been indexed yet, letting callers fall back to the contract's
	// created_at_ledger.
	ContractFirstLedger(ctx context.Context, contractID string) (uint32, error)
	// GetStorageSnapshot returns the storage entry version that was live at
	// the given ledger: for each key, the most recent version written at or
	// before ledger whose TTL had not yet expired.
	GetStorageSnapshot(ctx context.Context, contractID string, ledger uint32) ([]StorageEntry, error)
	// LastEventAtOrBefore returns the most recent event with ledger <= ledger,
	// or ErrNotFound when the contract has no such event.
	LastEventAtOrBefore(ctx context.Context, contractID string, ledger uint32) (Event, error)
	// DailyAggregates returns one row per calendar day for the most recent
	// `days` days (midnight UTC buckets), oldest first. Days with no activity
	// yield a zero aggregate rather than a gap, so the forecasting model can
	// fit a contiguous series.
	DailyAggregates(ctx context.Context, contractID string, days int) ([]DailyAggregate, error)
	// RecentHourlyActivity returns one row per hour bucket for the most recent
	// `hours` hours (hour-start UTC, oldest first). Hours with no activity
	// yield a zero bucket, providing a contiguous series to the indexer's
	// anomaly detector.
	RecentHourlyActivity(ctx context.Context, contractID string, hours int) ([]HourlyActivity, error)
}

// ---- ListEvents --------------------------------------------------------------

func (s *postgresStore) ListEvents(ctx context.Context, contractID, cursor string, limit int, f EventFilters) ([]Event, string, error) {
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	// The topic filter is appended only when set so the planner always sees a
	// plain `topic_decoded @> $n::jsonb` predicate and can use the GIN index
	// added in migration 000009. Wrapping it in a `($n = '' OR ...)` guard
	// like the other filters would hide the containment operator behind a
	// disjunction and force a sequential scan.
	args := []any{contractID, cursor, f.Network, f.Type, f.From, f.To, limit + 1}
	dynamicClauses := ""
	if f.Topic != "" {
		args = append(args, topicFilterJSON(f.Topic))
		dynamicClauses += fmt.Sprintf("  AND topic_decoded @> $%d::jsonb\n", len(args))
	}
	if f.InSuccessfulCall != nil {
		args = append(args, *f.InSuccessfulCall)
		dynamicClauses += fmt.Sprintf("  AND in_successful_call = $%d\n", len(args))
	}

	rows, err := s.readDB(ctx).Query(ctx, `
		SELECT id, contract_id, network, ledger, ledger_closed_at, tx_hash, type,
		       topic_xdr, value_xdr, topic_decoded, value_decoded,
		       in_successful_call, inserted_at
		FROM events
		WHERE contract_id = $1
		  AND ($2 = '' OR id > $2)
		  AND ($3 = '' OR network = $3)
		  AND ($4 = '' OR type = $4)
		  AND ($5 = 0   OR ledger >= $5)
		  AND ($6 = 0   OR ledger <= $6)
`+dynamicClauses+`		ORDER BY ledger ASC, id ASC
		LIMIT $7`,
		args...,
	)
	if err != nil {
		return nil, "", fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()

	var out []Event
	for rows.Next() {
		var e Event
		var topicXDR, topicDec, valDec []byte
		if err := rows.Scan(
			&e.ID, &e.ContractID, &e.Network, &e.Ledger, &e.LedgerClosedAt, &e.TxHash, &e.Type,
			&topicXDR, &e.ValueXDR, &topicDec, &valDec,
			&e.InSuccessfulCall, &e.InsertedAt,
		); err != nil {
			return nil, "", err
		}
		_ = json.Unmarshal(topicXDR, &e.TopicXDR)
		_ = json.Unmarshal(topicDec, &e.TopicDecoded)
		_ = json.Unmarshal(valDec, &e.ValueDecoded)
		out = append(out, e)
	}
	if rows.Err() != nil {
		return nil, "", rows.Err()
	}

	var nextCursor string
	if len(out) > limit {
		nextCursor = out[limit-1].ID
		out = out[:limit]
	}
	return out, nextCursor, nil
}

// topicFilterJSON encodes a ?topic= value as a JSONB array for the containment
// operator used by ListEvents (`topic_decoded @> $n::jsonb`).
//
// The value is treated as JSON when it parses, so `123` matches the number 123
// and `"transfer"` matches the string "transfer". Anything that is not valid
// JSON is treated as a bare string, so `transfer` also matches "transfer".
// Decoded topics are stored as a JSON array, hence the array wrapper.
func topicFilterValue(topic string) any {
	var v any
	if err := json.Unmarshal([]byte(topic), &v); err != nil {
		return topic
	}
	return v
}

func topicFilterJSON(topic string) string {
	b, err := json.Marshal([]any{topicFilterValue(topic)})
	if err != nil {
		return "[]"
	}
	return string(b)
}

func (s *postgresStore) StreamEventsCSV(ctx context.Context, contractID string, f EventFilters, w io.Writer) (err error) {
	rows, err := s.readDB(ctx).Query(ctx, `
		SELECT id, contract_id, network, ledger, ledger_closed_at, tx_hash, type,
		       topic_xdr, value_xdr, topic_decoded, value_decoded,
		       in_successful_call, inserted_at
		FROM events
		WHERE contract_id = $1
		  AND ($2 = '' OR network = $2)
		  AND ($3 = '' OR type = $3)
		  AND ($4 = 0   OR ledger >= $4)
		  AND ($5 = 0   OR ledger <= $5)
		  AND ($6::boolean IS NULL OR in_successful_call = $6)
		ORDER BY ledger ASC, id ASC`,
		contractID, f.Network, f.Type, f.From, f.To, f.InSuccessfulCall,
	)
	if err != nil {
		return fmt.Errorf("stream events csv: %w", err)
	}
	defer rows.Close()

	csvWriter, err := newEventsCSVWriter(w)
	if err != nil {
		return fmt.Errorf("stream events csv: %w", err)
	}
	defer flushEventsCSV(csvWriter, &err)

	// The JSON columns are passed through as stored: re-encoding them here
	// would reorder object keys and could disagree with the stored text.
	var row []string
	for rows.Next() {
		var e Event
		var topicXDR, topicDec, valDec []byte
		if err := rows.Scan(
			&e.ID, &e.ContractID, &e.Network, &e.Ledger, &e.LedgerClosedAt, &e.TxHash, &e.Type,
			&topicXDR, &e.ValueXDR, &topicDec, &valDec,
			&e.InSuccessfulCall, &e.InsertedAt,
		); err != nil {
			return err
		}
		row = eventCSVRecord(e, string(topicXDR), string(topicDec), string(valDec))
		if err := csvWriter.Write(row); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// flushEventsCSV reports any buffered or flush-time write failure.
	return nil
}

// ---- RecentEvents -----------------------------------------------------------

func (s *postgresStore) RecentEvents(ctx context.Context, contractID string, limit int) ([]Event, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.readDB(ctx).Query(ctx, `
		SELECT id, contract_id, network, ledger, ledger_closed_at, tx_hash, type,
		       topic_xdr, value_xdr, topic_decoded, value_decoded,
		       in_successful_call, inserted_at
		FROM events
		WHERE contract_id = $1
		ORDER BY ledger DESC, id DESC
		LIMIT $2`,
		contractID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("recent events: %w", err)
	}
	defer rows.Close()

	var out []Event
	for rows.Next() {
		var e Event
		var topicXDR, topicDec, valDec []byte
		if err := rows.Scan(
			&e.ID, &e.ContractID, &e.Network, &e.Ledger, &e.LedgerClosedAt, &e.TxHash, &e.Type,
			&topicXDR, &e.ValueXDR, &topicDec, &valDec,
			&e.InSuccessfulCall, &e.InsertedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(topicXDR, &e.TopicXDR)
		_ = json.Unmarshal(topicDec, &e.TopicDecoded)
		_ = json.Unmarshal(valDec, &e.ValueDecoded)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---- RecentInvocations ------------------------------------------------------

// RecentInvocations returns the newest invocations for one contract, ordered
// by ledger and tx hash descending. It mirrors RecentEvents and is the
// single-row lookup the dashboard summary uses for "latest invocation".
func (s *postgresStore) RecentInvocations(ctx context.Context, contractID string, limit int) ([]Invocation, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.readDB(ctx).Query(ctx, `
		SELECT tx_hash, contract_id, network, ledger, ledger_closed_at, status,
		       COALESCE(function_name, ''),
		       COALESCE(args_decoded, '{}'::jsonb),
		       COALESCE(result_decoded, 'null'::jsonb),
		       COALESCE(result_xdr, ''),
		       COALESCE(resource_fee_charged, 0),
		       COALESCE(cpu_insn, 0),
		       COALESCE(mem_byte, 0),
		       COALESCE(ledger_read_byte, 0),
		       COALESCE(ledger_write_byte, 0),
		       COALESCE(application_order, 0),
		       inserted_at,
		       COALESCE(failure_category, ''),
		       COALESCE(failure_code, ''),
		       inclusion_fee, resource_fee, resource_fee_refundable, fee_refund
		FROM invocations
		WHERE contract_id = $1
		ORDER BY ledger DESC, tx_hash DESC
		LIMIT $2`,
		contractID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("recent invocations: %w", err)
	}
	defer rows.Close()

	var out []Invocation
	for rows.Next() {
		var inv Invocation
		var argsDec, resultDec []byte
		if err := rows.Scan(
			&inv.TxHash, &inv.ContractID, &inv.Network, &inv.Ledger, &inv.LedgerClosedAt, &inv.Status,
			&inv.FunctionName, &argsDec, &resultDec, &inv.ResultXDR,
			&inv.ResourceFeeCharged, &inv.CPUInsn, &inv.MemByte,
			&inv.LedgerReadByte, &inv.LedgerWriteByte, &inv.ApplicationOrder, &inv.InsertedAt,
			&inv.FailureCategory, &inv.FailureCode,
			&inv.InclusionFee, &inv.ResourceFee, &inv.ResourceFeeRefundable, &inv.FeeRefund,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(argsDec, &inv.ArgsDecoded)
		_ = json.Unmarshal(resultDec, &inv.ResultDecoded)
		out = append(out, inv)
	}
	return out, rows.Err()
}

// GetResourceTrend aggregates invocations by UTC day in Postgres. The
// generate_series left join keeps empty days in the result, so callers never
// have to fill gaps and the chart needs exactly one request.
func (s *postgresStore) GetResourceTrend(ctx context.Context, contractID string, days int) ([]ResourceTrendBucket, error) {
	if days <= 0 {
		days = 30
	}
	if days > 365 {
		days = 365
	}
	rows, err := s.pool.Query(ctx, `
		WITH days AS (
			SELECT generate_series(
				date_trunc('day', NOW() - (($2 - 1) * INTERVAL '1 day')),
				date_trunc('day', NOW()),
				INTERVAL '1 day'
			) AS day
		)
		SELECT d.day,
		       COALESCE(AVG(i.cpu_insn), 0)::float8,
		       COALESCE(AVG(i.mem_byte), 0)::float8,
		       COALESCE(AVG(i.resource_fee_charged), 0)::float8,
		       COUNT(i.tx_hash)
		FROM days d
		LEFT JOIN invocations i
		  ON i.contract_id = $1
		 AND i.ledger_closed_at >= d.day
		 AND i.ledger_closed_at < d.day + INTERVAL '1 day'
		GROUP BY d.day
		ORDER BY d.day ASC`,
		contractID, days,
	)
	if err != nil {
		return nil, fmt.Errorf("get resource trend: %w", err)
	}
	defer rows.Close()

	out := make([]ResourceTrendBucket, 0, days)
	for rows.Next() {
		var bucket ResourceTrendBucket
		if err := rows.Scan(&bucket.Day, &bucket.AvgCPUInsn, &bucket.AvgMemByte, &bucket.AvgFee, &bucket.Count); err != nil {
			return nil, fmt.Errorf("scan resource trend: %w", err)
		}
		out = append(out, bucket)
	}
	return out, rows.Err()
}

func (s *postgresStore) ListInvocations(ctx context.Context, contractID, cursor string, limit int, f InvocationFilters) ([]Invocation, string, error) {
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	rows, err := s.readDB(ctx).Query(ctx, `
		SELECT tx_hash, contract_id, network, ledger, ledger_closed_at, status,
		       COALESCE(function_name, ''),
		       COALESCE(args_decoded, '{}'::jsonb),
		       COALESCE(result_decoded, 'null'::jsonb),
		       COALESCE(result_xdr, ''),
		       COALESCE(resource_fee_charged, 0),
		       COALESCE(cpu_insn, 0),
		       COALESCE(mem_byte, 0),
		       COALESCE(ledger_read_byte, 0),
		       COALESCE(ledger_write_byte, 0),
		       COALESCE(application_order, 0),
		       inserted_at,
		       COALESCE(failure_category, ''),
		       COALESCE(failure_code, ''),
		       inclusion_fee, resource_fee, resource_fee_refundable, fee_refund
		FROM invocations
		WHERE contract_id = $1
		  AND ($2 = '' OR tx_hash > $2)
		  AND ($3 = '' OR network = $3)
		  AND ($4 = '' OR status = $4)
		  AND ($5 = '' OR function_name = $5)
		  AND ($6 = 0   OR ledger >= $6)
		  AND ($7 = 0   OR ledger <= $7)
		  AND ($8 = ''  OR failure_category = $8)
		ORDER BY ledger ASC, tx_hash ASC
		LIMIT $9`,
		contractID, cursor, f.Network, f.Status, f.FunctionName, f.From, f.To, f.FailureCategory, limit+1,
	)
	if err != nil {
		return nil, "", fmt.Errorf("list invocations: %w", err)
	}
	defer rows.Close()

	var out []Invocation
	for rows.Next() {
		var inv Invocation
		var argsDec, resultDec []byte
		if err := rows.Scan(
			&inv.TxHash, &inv.ContractID, &inv.Network, &inv.Ledger, &inv.LedgerClosedAt, &inv.Status,
			&inv.FunctionName, &argsDec, &resultDec, &inv.ResultXDR,
			&inv.ResourceFeeCharged, &inv.CPUInsn, &inv.MemByte,
			&inv.LedgerReadByte, &inv.LedgerWriteByte, &inv.ApplicationOrder, &inv.InsertedAt,
			&inv.FailureCategory, &inv.FailureCode,
			&inv.InclusionFee, &inv.ResourceFee, &inv.ResourceFeeRefundable, &inv.FeeRefund,
		); err != nil {
			return nil, "", err
		}
		_ = json.Unmarshal(argsDec, &inv.ArgsDecoded)
		_ = json.Unmarshal(resultDec, &inv.ResultDecoded)
		out = append(out, inv)
	}
	if rows.Err() != nil {
		return nil, "", rows.Err()
	}

	var nextCursor string
	if len(out) > limit {
		nextCursor = out[limit-1].TxHash
		out = out[:limit]
	}
	return out, nextCursor, nil
}

// ---- GetInvocation ----------------------------------------------------------

func (s *postgresStore) GetInvocation(ctx context.Context, txHash string) (Invocation, error) {
	row := s.readDB(ctx).QueryRow(ctx, `
		SELECT tx_hash, contract_id, network, ledger, ledger_closed_at, status,
		       COALESCE(function_name, ''),
		       COALESCE(args_decoded, '{}'::jsonb),
		       COALESCE(result_decoded, 'null'::jsonb),
		       COALESCE(result_xdr, ''),
		       COALESCE(resource_fee_charged, 0),
		       COALESCE(cpu_insn, 0),
		       COALESCE(mem_byte, 0),
		       COALESCE(ledger_read_byte, 0),
		       COALESCE(ledger_write_byte, 0),
		       COALESCE(application_order, 0),
		       inserted_at,
		       COALESCE(failure_category, ''),
		       COALESCE(failure_code, ''),
		       inclusion_fee, resource_fee, resource_fee_refundable, fee_refund
		FROM invocations
		WHERE tx_hash = $1`, txHash)

	var inv Invocation
	var argsDec, resultDec []byte
	err := row.Scan(
		&inv.TxHash, &inv.ContractID, &inv.Network, &inv.Ledger, &inv.LedgerClosedAt, &inv.Status,
		&inv.FunctionName, &argsDec, &resultDec, &inv.ResultXDR,
		&inv.ResourceFeeCharged, &inv.CPUInsn, &inv.MemByte,
		&inv.LedgerReadByte, &inv.LedgerWriteByte, &inv.ApplicationOrder, &inv.InsertedAt,
		&inv.FailureCategory, &inv.FailureCode,
		&inv.InclusionFee, &inv.ResourceFee, &inv.ResourceFeeRefundable, &inv.FeeRefund,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invocation{}, ErrNotFound
	}
	if err != nil {
		return Invocation{}, fmt.Errorf("get invocation: %w", err)
	}
	_ = json.Unmarshal(argsDec, &inv.ArgsDecoded)
	_ = json.Unmarshal(resultDec, &inv.ResultDecoded)
	return inv, nil
}

// ---- GetInvocationWithEvents ------------------------------------------------

func (s *postgresStore) GetInvocationWithEvents(ctx context.Context, contractID, txHash string) (Invocation, []Event, error) {
	rows, err := s.readDB(ctx).Query(ctx, `
		SELECT i.tx_hash, i.contract_id, i.network, i.ledger, i.ledger_closed_at, i.status,
		       COALESCE(i.function_name, ''),
		       COALESCE(i.args_decoded, '{}'::jsonb),
		       COALESCE(i.result_decoded, 'null'::jsonb),
		       COALESCE(i.result_xdr, ''),
		       COALESCE(i.resource_fee_charged, 0),
		       COALESCE(i.cpu_insn, 0),
		       COALESCE(i.mem_byte, 0),
		       COALESCE(i.ledger_read_byte, 0),
		       COALESCE(i.ledger_write_byte, 0),
		       COALESCE(i.application_order, 0),
		       i.inserted_at,
		       COALESCE(i.failure_category, ''), COALESCE(i.failure_code, ''),
		       i.inclusion_fee, i.resource_fee, i.resource_fee_refundable, i.fee_refund,
		       e.id, e.contract_id, e.network, e.ledger, e.ledger_closed_at, e.tx_hash, e.type,
		       e.topic_xdr, e.value_xdr, e.topic_decoded, e.value_decoded,
		       e.in_successful_call, e.inserted_at
		FROM invocations i
		LEFT JOIN events e ON e.tx_hash = i.tx_hash
		WHERE i.contract_id = $1 AND i.tx_hash = $2
		ORDER BY e.ledger ASC, e.id ASC`,
		contractID, txHash,
	)
	if err != nil {
		return Invocation{}, nil, fmt.Errorf("get invocation with events: %w", err)
	}
	defer rows.Close()

	var inv Invocation
	var events []Event
	found := false

	for rows.Next() {
		var argsDec, resultDec []byte
		var evID, evContractID, evNetwork, evType, evTxHash, evValueXDR *string
		var evLedger *uint32
		var evLedgerClosedAt, evInsertedAt *time.Time
		var evTopicXDR, evTopicDec, evValDec []byte
		var evInSuccessfulCall *bool

		if err := rows.Scan(
			&inv.TxHash, &inv.ContractID, &inv.Network, &inv.Ledger, &inv.LedgerClosedAt, &inv.Status,
			&inv.FunctionName, &argsDec, &resultDec, &inv.ResultXDR,
			&inv.ResourceFeeCharged, &inv.CPUInsn, &inv.MemByte,
			&inv.LedgerReadByte, &inv.LedgerWriteByte, &inv.ApplicationOrder, &inv.InsertedAt,
			&inv.FailureCategory, &inv.FailureCode,
			&inv.InclusionFee, &inv.ResourceFee, &inv.ResourceFeeRefundable, &inv.FeeRefund,
			&evID, &evContractID, &evNetwork, &evLedger, &evLedgerClosedAt, &evTxHash, &evType,
			&evTopicXDR, &evValueXDR, &evTopicDec, &evValDec,
			&evInSuccessfulCall, &evInsertedAt,
		); err != nil {
			return Invocation{}, nil, fmt.Errorf("scan invocation with events: %w", err)
		}

		if !found {
			found = true
			_ = json.Unmarshal(argsDec, &inv.ArgsDecoded)
			_ = json.Unmarshal(resultDec, &inv.ResultDecoded)
		}

		if evID != nil {
			e := Event{
				ID:         *evID,
				ContractID: *evContractID,
				Network:    *evNetwork,
				Ledger:     *evLedger,
				Type:       *evType,
				TxHash:     *evTxHash,
			}
			if evLedgerClosedAt != nil {
				e.LedgerClosedAt = *evLedgerClosedAt
			}
			if evValueXDR != nil {
				e.ValueXDR = *evValueXDR
			}
			if evInSuccessfulCall != nil {
				e.InSuccessfulCall = *evInSuccessfulCall
			}
			if evInsertedAt != nil {
				e.InsertedAt = *evInsertedAt
			}
			if len(evTopicXDR) > 0 {
				_ = json.Unmarshal(evTopicXDR, &e.TopicXDR)
			}
			if len(evTopicDec) > 0 {
				_ = json.Unmarshal(evTopicDec, &e.TopicDecoded)
			}
			if len(evValDec) > 0 {
				_ = json.Unmarshal(evValDec, &e.ValueDecoded)
			}
			events = append(events, e)
		}
	}

	if rows.Err() != nil {
		return Invocation{}, nil, rows.Err()
	}
	if !found {
		return Invocation{}, nil, ErrNotFound
	}
	if events == nil {
		events = []Event{}
	}
	return inv, events, nil
}

// ---- GetCallEdges -----------------------------------------------------------

// maxCallEdges caps a single trace read. The indexer caps a transaction's tree
// at 1024 edges, so this bound only ever trips on pathological data.
const maxCallEdges = 5000

func (s *postgresStore) GetCallEdges(ctx context.Context, txHash string) ([]CallEdge, error) {
	rows, err := s.readDB(ctx).Query(ctx, `
		SELECT tx_hash, parent_span_id, child_span_id, callee_contract_id, function_name,
		       cpu, mem, fee_share, depth, network, ledger, ledger_closed_at, inserted_at
		FROM call_edges
		WHERE tx_hash = $1
		ORDER BY child_span_id ASC
		LIMIT $2`, txHash, maxCallEdges)
	if err != nil {
		return nil, fmt.Errorf("get call edges: %w", err)
	}
	defer rows.Close()

	var out []CallEdge
	for rows.Next() {
		var e CallEdge
		// callee_contract_id, function_name, ledger and ledger_closed_at are
		// nullable: a host frame may have no callee contract, and the backfill
		// path may not know the ledger.
		var callee, fn *string
		var ledger *int64
		var closedAt *time.Time
		if err := rows.Scan(
			&e.TxHash, &e.ParentSpanID, &e.ChildSpanID, &callee, &fn,
			&e.CPU, &e.Mem, &e.FeeShare, &e.Depth, &e.Network, &ledger, &closedAt, &e.InsertedAt,
		); err != nil {
			return nil, fmt.Errorf("scan call edge: %w", err)
		}
		if callee != nil {
			e.CalleeContractID = *callee
		}
		if fn != nil {
			e.FunctionName = *fn
		}
		if ledger != nil {
			e.Ledger = uint32(*ledger)
		}
		if closedAt != nil {
			e.LedgerClosedAt = *closedAt
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---- ListAllInvocations -----------------------------------------------------

// ListAllInvocations pages through invocations for every contract. The keyset
// cursor is (ledger, tx_hash), which is exactly the ORDER BY tuple, so pages
// stay stable while the indexer appends newer rows.
func (s *postgresStore) ListAllInvocations(ctx context.Context, cursorLedger uint32, cursorTxHash string, limit int, f InvocationFilters) ([]Invocation, uint32, string, error) {
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	rows, err := s.readDB(ctx).Query(ctx, `
		SELECT tx_hash, contract_id, network, ledger, ledger_closed_at, status,
		       COALESCE(function_name, ''),
		       COALESCE(args_decoded, '{}'::jsonb),
		       COALESCE(result_decoded, 'null'::jsonb),
		       COALESCE(result_xdr, ''),
		       COALESCE(resource_fee_charged, 0),
		       COALESCE(cpu_insn, 0),
		       COALESCE(mem_byte, 0),
		       COALESCE(ledger_read_byte, 0),
		       COALESCE(ledger_write_byte, 0),
		       COALESCE(application_order, 0),
		       inserted_at,
		       COALESCE(failure_category, ''),
		       COALESCE(failure_code, ''),
		       inclusion_fee, resource_fee, resource_fee_refundable, fee_refund
		FROM invocations
		WHERE ($1 = '' OR contract_id = $1)
		  AND ($2 = '' OR network = $2)
		  AND ($3 = '' OR status = $3)
		  AND ($4 = '' OR function_name = $4)
		  AND ($5 = 0   OR ledger >= $5)
		  AND ($6 = 0   OR ledger <= $6)
		  AND ($7::timestamptz IS NULL OR ledger_closed_at >= $7)
		  AND ($8::timestamptz IS NULL OR ledger_closed_at <= $8)
		  AND ($9 = 0   OR (ledger, tx_hash) < ($9, $10))
		  AND ($11 = '' OR failure_category = $11)
		ORDER BY ledger DESC, tx_hash DESC
		LIMIT $12`,
		f.ContractID, f.Network, f.Status, f.FunctionName, f.From, f.To,
		f.Since, f.Until, cursorLedger, cursorTxHash, f.FailureCategory, limit+1,
	)
	if err != nil {
		return nil, 0, "", fmt.Errorf("list all invocations: %w", err)
	}
	defer rows.Close()

	var out []Invocation
	for rows.Next() {
		var inv Invocation
		var argsDec, resultDec []byte
		if err := rows.Scan(
			&inv.TxHash, &inv.ContractID, &inv.Network, &inv.Ledger, &inv.LedgerClosedAt, &inv.Status,
			&inv.FunctionName, &argsDec, &resultDec, &inv.ResultXDR,
			&inv.ResourceFeeCharged, &inv.CPUInsn, &inv.MemByte,
			&inv.LedgerReadByte, &inv.LedgerWriteByte, &inv.ApplicationOrder, &inv.InsertedAt,
			&inv.FailureCategory, &inv.FailureCode,
			&inv.InclusionFee, &inv.ResourceFee, &inv.ResourceFeeRefundable, &inv.FeeRefund,
		); err != nil {
			return nil, 0, "", err
		}
		_ = json.Unmarshal(argsDec, &inv.ArgsDecoded)
		_ = json.Unmarshal(resultDec, &inv.ResultDecoded)
		out = append(out, inv)
	}
	if rows.Err() != nil {
		return nil, 0, "", rows.Err()
	}

	var nextLedger uint32
	var nextTxHash string
	if len(out) > limit {
		last := out[limit-1]
		nextLedger = last.Ledger
		nextTxHash = last.TxHash
		out = out[:limit]
	}
	return out, nextLedger, nextTxHash, nil
}

// ---- ListStorageEntries -----------------------------------------------------

func (s *postgresStore) ListStorageEntries(ctx context.Context, contractID, cursor string, limit int, f StorageFilters) ([]StorageEntry, string, error) {
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	rows, err := s.readDB(ctx).Query(ctx, `
		SELECT contract_id, network, key_xdr, key_decoded, value_xdr, value_decoded,
		       durability, live_until_ledger, last_modified_ledger, status, last_seen_at
		FROM storage_entries
		WHERE contract_id = $1
		  AND ($2 = '' OR key_xdr > $2)
		  AND ($3 = '' OR network = $3)
		  AND ($4 = '' OR durability = $4)
		  AND ($5 = '' OR status = $5)
		  AND ($7::bigint IS NULL OR (
		    status = 'live' AND live_until_ledger > 0 AND EXISTS (
		      SELECT 1 FROM sync_state ss
		      WHERE ss.contract_id = storage_entries.contract_id AND ss.last_ledger > 0
		        AND live_until_ledger BETWEEN ss.last_ledger AND ss.last_ledger + $7::bigint
		    )
		  ))
		ORDER BY key_xdr ASC
		LIMIT $6`,
		contractID, cursor, f.Network, f.Durability, f.Status, limit+1, f.ExpiringWithin,
	)
	if err != nil {
		return nil, "", fmt.Errorf("list storage entries: %w", err)
	}
	defer rows.Close()

	var out []StorageEntry
	for rows.Next() {
		var se StorageEntry
		var keyDec, valDec []byte
		if err := rows.Scan(
			&se.ContractID, &se.Network, &se.KeyXDR, &keyDec, &se.ValueXDR, &valDec,
			&se.Durability, &se.LiveUntilLedger, &se.LastModifiedLedger, &se.Status, &se.LastSeenAt,
		); err != nil {
			return nil, "", err
		}
		_ = json.Unmarshal(keyDec, &se.KeyDecoded)
		_ = json.Unmarshal(valDec, &se.ValueDecoded)
		out = append(out, se)
	}
	if rows.Err() != nil {
		return nil, "", rows.Err()
	}

	var nextCursor string
	if len(out) > limit {
		nextCursor = out[limit-1].KeyXDR
		out = out[:limit]
	}
	return out, nextCursor, nil
}

// ---- GetContractStats -------------------------------------------------------

func windowToInterval(window string) string {
	switch window {
	case "7d":
		return "7 days"
	case "30d":
		return "30 days"
	default:
		return "24 hours"
	}
}

func (s *postgresStore) GetContractStats(ctx context.Context, contractID, window string) (ContractStats, error) {
	interval := windowToInterval(window)
	row := s.readDB(ctx).QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM events          WHERE contract_id = $1) AS event_count,
			(SELECT COUNT(*) FROM invocations     WHERE contract_id = $1) AS invocation_count,
			(SELECT COUNT(*) FROM storage_entries WHERE contract_id = $1) AS storage_count,
			COALESCE((SELECT last_ledger FROM sync_state WHERE contract_id = $1), 0) AS last_synced_ledger,
			(SELECT COUNT(*) FROM events      WHERE contract_id = $1 AND ledger_closed_at >= NOW() - $2::interval) AS window_events,
			(SELECT COUNT(*) FROM invocations WHERE contract_id = $1 AND ledger_closed_at >= NOW() - $2::interval) AS window_invocations`,
		contractID, interval,
	)
	var cs ContractStats
	err := row.Scan(
		&cs.EventCount, &cs.InvocationCount, &cs.StorageCount,
		&cs.LastSyncedLedger,
		&cs.WindowEventCount, &cs.WindowInvocationCount,
	)
	cs.WindowDuration = window
	if cs.WindowDuration == "" {
		cs.WindowDuration = "24h"
	}
	return cs, err
}

// GetContractInvocationStats calculates all three dashboard windows in one
// aggregate query, scanning at most the contract's most recent 30 days.
func (s *postgresStore) GetContractInvocationStats(ctx context.Context, contractID string) (ContractInvocationStats, error) {
	const query = `
		SELECT
			COUNT(*) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours'),
			COUNT(*) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours' AND status <> 'SUCCESS'),
			COALESCE(
				COUNT(*) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours' AND status <> 'SUCCESS')::float8 /
				NULLIF(COUNT(*) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours'), 0), 0
			),
			COALESCE(AVG(resource_fee_charged) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours'), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY resource_fee_charged::float8)
				FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours'), 0)::float8,
			COALESCE(AVG(cpu_insn) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours'), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY cpu_insn::float8)
				FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours'), 0)::float8,
			COALESCE(AVG(inclusion_fee) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours'), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY inclusion_fee::float8)
				FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours'), 0)::float8,
			COALESCE(AVG(resource_fee) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours'), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY resource_fee::float8)
				FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours'), 0)::float8,
			COALESCE(SUM(fee_refund) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours'), 0)::float8,

			COUNT(*) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days'),
			COUNT(*) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days' AND status <> 'SUCCESS'),
			COALESCE(
				COUNT(*) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days' AND status <> 'SUCCESS')::float8 /
				NULLIF(COUNT(*) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days'), 0), 0
			),
			COALESCE(AVG(resource_fee_charged) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days'), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY resource_fee_charged::float8)
				FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days'), 0)::float8,
			COALESCE(AVG(cpu_insn) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days'), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY cpu_insn::float8)
				FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days'), 0)::float8,
			COALESCE(AVG(inclusion_fee) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days'), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY inclusion_fee::float8)
				FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days'), 0)::float8,
			COALESCE(AVG(resource_fee) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days'), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY resource_fee::float8)
				FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days'), 0)::float8,
			COALESCE(SUM(fee_refund) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days'), 0)::float8,

			COUNT(*),
			COUNT(*) FILTER (WHERE status <> 'SUCCESS'),
			COALESCE(COUNT(*) FILTER (WHERE status <> 'SUCCESS')::float8 / NULLIF(COUNT(*), 0), 0),
			COALESCE(AVG(resource_fee_charged), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY resource_fee_charged::float8), 0)::float8,
			COALESCE(AVG(cpu_insn), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY cpu_insn::float8), 0)::float8,
			COALESCE(AVG(inclusion_fee), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY inclusion_fee::float8), 0)::float8,
			COALESCE(AVG(resource_fee), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY resource_fee::float8), 0)::float8,
			COALESCE(SUM(fee_refund), 0)::float8
		FROM invocations
		WHERE contract_id = $1
		  AND ledger_closed_at >= NOW() - INTERVAL '30 days'
		  AND ledger_closed_at <= NOW()`

	var stats ContractInvocationStats
	err := s.readDB(ctx).QueryRow(ctx, query, contractID).Scan(
		&stats.Last24Hours.InvocationCount, &stats.Last24Hours.FailedInvocations, &stats.Last24Hours.FailureRate,
		&stats.Last24Hours.AvgFee, &stats.Last24Hours.P95Fee, &stats.Last24Hours.AvgCPU, &stats.Last24Hours.P95CPU,
		&stats.Last24Hours.AvgInclusionFee, &stats.Last24Hours.P95InclusionFee,
		&stats.Last24Hours.AvgResourceFee, &stats.Last24Hours.P95ResourceFee, &stats.Last24Hours.TotalFeeRefund,
		&stats.Last7Days.InvocationCount, &stats.Last7Days.FailedInvocations, &stats.Last7Days.FailureRate,
		&stats.Last7Days.AvgFee, &stats.Last7Days.P95Fee, &stats.Last7Days.AvgCPU, &stats.Last7Days.P95CPU,
		&stats.Last7Days.AvgInclusionFee, &stats.Last7Days.P95InclusionFee,
		&stats.Last7Days.AvgResourceFee, &stats.Last7Days.P95ResourceFee, &stats.Last7Days.TotalFeeRefund,
		&stats.Last30Days.InvocationCount, &stats.Last30Days.FailedInvocations, &stats.Last30Days.FailureRate,
		&stats.Last30Days.AvgFee, &stats.Last30Days.P95Fee, &stats.Last30Days.AvgCPU, &stats.Last30Days.P95CPU,
		&stats.Last30Days.AvgInclusionFee, &stats.Last30Days.P95InclusionFee,
		&stats.Last30Days.AvgResourceFee, &stats.Last30Days.P95ResourceFee, &stats.Last30Days.TotalFeeRefund,
	)
	if err != nil {
		return ContractInvocationStats{}, fmt.Errorf("contract invocation stats: %w", err)
	}
	if err := s.addFailuresByCategory(ctx, contractID, &stats); err != nil {
		return ContractInvocationStats{}, err
	}
	return stats, nil
}

// addFailuresByCategory fills each window's per-category failure counts
// (issue #806) over the same 30-day range GetContractInvocationStats scans.
// Only classified rows carry a failure_category, so no status filter is
// needed.
func (s *postgresStore) addFailuresByCategory(ctx context.Context, contractID string, stats *ContractInvocationStats) error {
	stats.Last24Hours.FailuresByCategory = NewFailureCounts()
	stats.Last7Days.FailuresByCategory = NewFailureCounts()
	stats.Last30Days.FailuresByCategory = NewFailureCounts()

	rows, err := s.readDB(ctx).Query(ctx, `
		SELECT failure_category,
		       COUNT(*) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '24 hours'),
		       COUNT(*) FILTER (WHERE ledger_closed_at >= NOW() - INTERVAL '7 days'),
		       COUNT(*)
		FROM invocations
		WHERE contract_id = $1
		  AND failure_category IS NOT NULL
		  AND ledger_closed_at >= NOW() - INTERVAL '30 days'
		  AND ledger_closed_at <= NOW()
		GROUP BY failure_category`, contractID)
	if err != nil {
		return fmt.Errorf("contract failure categories: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var cat string
		var day, week, month int64
		if err := rows.Scan(&cat, &day, &week, &month); err != nil {
			return fmt.Errorf("scan contract failure categories: %w", err)
		}
		AddFailureCount(stats.Last24Hours.FailuresByCategory, cat, day)
		AddFailureCount(stats.Last7Days.FailuresByCategory, cat, week)
		AddFailureCount(stats.Last30Days.FailuresByCategory, cat, month)
	}
	return rows.Err()
}

// NewFailureCounts returns a per-category count map with every category set
// to zero, so responses always list the full set.
func NewFailureCounts() map[string]int64 {
	m := make(map[string]int64, len(failurecategory.All()))
	for _, c := range failurecategory.All() {
		m[string(c)] = 0
	}
	return m
}

// AddFailureCount adds n to category in m. A stored value outside the known
// set (for example one written by a newer indexer) is counted as "other" so
// it is never dropped from the totals.
func AddFailureCount(m map[string]int64, category string, n int64) {
	if _, ok := failurecategory.Parse(category); !ok {
		category = string(failurecategory.Other)
	}
	m[category] += n
}

// DailyAggregates queries the last `days` calendar days (oldest first),
// coalescing fee/invocation sums from invocations and event counts from
// events. generate_series guarantees a row for every day in the window.
func (s *postgresStore) DailyAggregates(ctx context.Context, contractID string, days int) ([]DailyAggregate, error) {
	if days <= 0 {
		days = 90
	}
	if days > 3650 {
		days = 3650
	}
	rows, err := s.readDB(ctx).Query(ctx, `
		WITH buckets AS (
			SELECT date_trunc('day', d)::date AS day
			FROM generate_series(now() - ($2::int || ' days')::interval, now(), '1 day') AS d
		)
		SELECT b.day,
		       COALESCE(inv.fee, 0)          AS fee,
		       COALESCE(inv.invocations, 0)  AS invocations,
		       COALESCE(ev.events, 0)        AS events
		FROM buckets b
		LEFT JOIN (
			SELECT date_trunc('day', ledger_closed_at)::date AS day,
			       COALESCE(SUM(resource_fee_charged), 0)    AS fee,
			       COUNT(*)                                   AS invocations
			FROM invocations
			WHERE contract_id = $1
			  AND ledger_closed_at >= now() - ($2::int || ' days')::interval
			GROUP BY 1
		) inv ON inv.day = b.day
		LEFT JOIN (
			SELECT date_trunc('day', ledger_closed_at)::date AS day,
			       COUNT(*)                                   AS events
			FROM events
			WHERE contract_id = $1
			  AND ledger_closed_at >= now() - ($2::int || ' days')::interval
			GROUP BY 1
		) ev ON ev.day = b.day
		ORDER BY b.day ASC`,
		contractID, days,
	)
	if err != nil {
		return nil, fmt.Errorf("daily aggregates: %w", err)
	}
	defer rows.Close()

	var out []DailyAggregate
	for rows.Next() {
		var a DailyAggregate
		var day time.Time
		if err := rows.Scan(&day, &a.Fee, &a.Invocations, &a.Events); err != nil {
			return nil, fmt.Errorf("daily aggregates scan: %w", err)
		}
		a.Day = day
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---- ContractFirstLedger ----------------------------------------------------

func (s *postgresStore) ContractFirstLedger(ctx context.Context, contractID string) (uint32, error) {
	row := s.readDB(ctx).QueryRow(ctx, `
		SELECT COALESCE(MIN(ledger), 0) FROM (
			SELECT ledger FROM events      WHERE contract_id = $1
			UNION ALL
			SELECT ledger FROM invocations WHERE contract_id = $1
		) AS l`, contractID)
	var first uint32
	if err := row.Scan(&first); err != nil {
		return 0, fmt.Errorf("contract first ledger: %w", err)
	}
	return first, nil
}

// RecentHourlyActivity queries the most recent `hours` hourly buckets
// (oldest first), coalescing event counts from events and invocation/CPU/fee
// totals from invocations. generate_series guarantees a zero bucket for every
// hour even when the contract was idle, giving the indexer's anomaly detector
// a contiguous baseline series.
func (s *postgresStore) RecentHourlyActivity(ctx context.Context, contractID string, hours int) ([]HourlyActivity, error) {
	if hours <= 0 {
		hours = 24
	}
	if hours > 24*31 {
		hours = 24 * 31
	}
	rows, err := s.readDB(ctx).Query(ctx, `
		WITH buckets AS (
			SELECT date_trunc('hour', d) AS hour
			FROM generate_series(now() - ($2::int || ' hours')::interval, now(), '1 hour') AS d
		)
		SELECT b.hour,
		       COALESCE(ev.events, 0)      AS events,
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
			SELECT date_trunc('hour', ledger_closed_at) AS hour,
			       COUNT(*)                             AS invocations,
			       COALESCE(SUM(cpu_insn), 0)           AS cpu,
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

	var out []HourlyActivity
	for rows.Next() {
		var a HourlyActivity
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

// ---- GetStorageSnapshot -----------------------------------------------------

func (s *postgresStore) GetStorageSnapshot(ctx context.Context, contractID string, ledger uint32) ([]StorageEntry, error) {
	rows, err := s.readDB(ctx).Query(ctx, `
		SELECT DISTINCT ON (key_xdr)
		       contract_id, key_xdr, key_decoded, value_xdr, value_decoded,
		       durability, live_until_ledger, last_modified_ledger, status, recorded_at
		FROM storage_entry_history
		WHERE contract_id = $1
		  AND (last_modified_ledger IS NULL OR last_modified_ledger <= $2)
		  AND (live_until_ledger IS NULL OR live_until_ledger >= $2)
		ORDER BY key_xdr ASC, last_modified_ledger DESC NULLS LAST`,
		contractID, ledger,
	)
	if err != nil {
		return nil, fmt.Errorf("get storage snapshot: %w", err)
	}
	defer rows.Close()

	var out []StorageEntry
	for rows.Next() {
		var se StorageEntry
		var keyDec, valDec []byte
		if err := rows.Scan(
			&se.ContractID, &se.KeyXDR, &keyDec, &se.ValueXDR, &valDec,
			&se.Durability, &se.LiveUntilLedger, &se.LastModifiedLedger, &se.Status, &se.LastSeenAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(keyDec, &se.KeyDecoded)
		_ = json.Unmarshal(valDec, &se.ValueDecoded)
		out = append(out, se)
	}
	return out, rows.Err()
}

// ---- LastEventAtOrBefore ----------------------------------------------------

func (s *postgresStore) LastEventAtOrBefore(ctx context.Context, contractID string, ledger uint32) (Event, error) {
	row := s.readDB(ctx).QueryRow(ctx, `
		SELECT id, contract_id, network, ledger, ledger_closed_at, tx_hash, type,
		       topic_xdr, value_xdr, topic_decoded, value_decoded,
		       in_successful_call, inserted_at
		FROM events
		WHERE contract_id = $1 AND ledger <= $2
		ORDER BY ledger DESC, id DESC
		LIMIT 1`, contractID, ledger)

	var e Event
	var topicXDR, topicDec, valDec []byte
	err := row.Scan(
		&e.ID, &e.ContractID, &e.Network, &e.Ledger, &e.LedgerClosedAt, &e.TxHash, &e.Type,
		&topicXDR, &e.ValueXDR, &topicDec, &valDec,
		&e.InSuccessfulCall, &e.InsertedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	if err != nil {
		return Event{}, err
	}
	_ = json.Unmarshal(topicXDR, &e.TopicXDR)
	_ = json.Unmarshal(topicDec, &e.TopicDecoded)
	_ = json.Unmarshal(valDec, &e.ValueDecoded)
	return e, nil
}
