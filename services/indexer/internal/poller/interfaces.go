package poller

import (
	"context"
	"time"
)

// RPCClient is the subset of the Soroban RPC client the poller needs.
// The concrete implementation is soroban.Client from apps/api.
type RPCClient interface {
	GetLatestLedger(ctx context.Context) (*LatestLedger, error)
	GetEvents(ctx context.Context, startLedger, endLedger uint32, filters []EventFilter) (*GetEventsResult, error)
	GetTransaction(ctx context.Context, hash string) (*TransactionResult, error)
	GetLedgerEntries(ctx context.Context, keys []string) (*GetLedgerEntriesResult, error)
}

// Store is the subset of the data store the poller needs.
// The concrete implementation is store.postgresStore from apps/api.
type Store interface {
	ListContracts(ctx context.Context, cursor string, limit int) ([]Contract, string, error)
	BatchInsertEvents(ctx context.Context, events []Event) error
	BatchInsertInvocations(ctx context.Context, invocations []Invocation) error
	// BatchInsertWithCursor writes a poll window atomically: events,
	// invocations, the contract's sync state and the network cursor all
	// commit together, or none of them do. Events that cannot be stored are
	// parked in the dead-letter queue inside the same transaction and
	// returned to the caller. The network cursor never advances past a
	// window whose data did not commit.
	BatchInsertWithCursor(ctx context.Context, network string, ledger uint32, events []Event, invocations []Invocation, syncState SyncState) ([]FailedEvent, error)
	// BeginBackfill records the backfill range for a contract and moves it to
	// the backfilling status. An existing saved position wins over p and is
	// returned, which is how a restarted indexer resumes.
	BeginBackfill(ctx context.Context, p BackfillProgress) (BackfillProgress, error)
	// CommitBackfillWindow atomically writes one scanned window together with
	// its new position, and activates the contract on the final window.
	CommitBackfillWindow(ctx context.Context, w BackfillWindow) ([]FailedEvent, error)
	// InsertParkedTransaction records a transaction whose getTransaction call
	// kept failing, so it can be inspected and requeued later.
	InsertParkedTransaction(ctx context.Context, network, contractID, txHash, errMsg string) error
	// ListRequeuedParkedTransactions returns the parked transactions of a
	// contract that an operator asked to retry.
	ListRequeuedParkedTransactions(ctx context.Context, contractID string, limit int) ([]ParkedTransaction, error)
	// ResolveParkedTransaction removes a parked transaction once its
	// invocation has been stored.
	ResolveParkedTransaction(ctx context.Context, network, txHash string) error
	GetSyncState(ctx context.Context, contractID string) (SyncState, error)
	UpsertSyncState(ctx context.Context, s SyncState) error
	CreateNextMonthPartition(ctx context.Context) error
	CreateMonthlyPartitionIfNotExists(ctx context.Context, year int, month int) error

	// GetIndexerCursor returns the last committed ledger for a network, or 0 if none.
	GetIndexerCursor(ctx context.Context, network string) (uint32, error)
	// SetIndexerCursor updates the last committed ledger for a network.
	SetIndexerCursor(ctx context.Context, network string, ledger uint32) error

	// RecentHourlyActivity returns per-hour activity buckets for the most
	// recent `hours` hours (oldest first), aggregated across events and
	// invocations. Used by the anomaly detector to build a rolling baseline.
	RecentHourlyActivity(ctx context.Context, contractID string, hours int) ([]HourlyActivity, error)
	// InsertAlert persists an anomaly/health alert row (severity Warning for
	// anomaly spikes). Implementations may de-duplicate on (tx_hash,
	// contract_id).
	InsertAlert(ctx context.Context, a Alert) error
	// InsertContractUpgrade records a Wasm-hash change for a contract. The
	// store is responsible for ignoring duplicate (contract, tx) rows.
	InsertContractUpgrade(ctx context.Context, u ContractUpgrade) error
	// UpdateContractWasmHash records the now-current on-chain Wasm hash for a
	// contract so subsequent polls can diff against it.
	UpdateContractWasmHash(ctx context.Context, contractID, wasmHash string) error
	// HasContractWasm reports whether the Wasm binary for wasmHash is cached
	// (issue #162). The cache is content-addressed, so an existing row means
	// the bytes never need re-fetching.
	HasContractWasm(ctx context.Context, wasmHash string) (bool, error)
	// UpsertContractWasm stores the raw Wasm bytes under their
	// content-addressed hash (issue #162).
	UpsertContractWasm(ctx context.Context, wasmHash string, code []byte) error

	// ContractHealthInputs aggregates the raw signals that feed the composite
	// health score (issue #137). It never errors on empty data.
	ContractHealthInputs(ctx context.Context, contractID string) (HealthInputs, error)
	// UpsertContractHealthScore caches a computed 0-100 health score.
	UpsertContractHealthScore(ctx context.Context, h ContractHealthScore) error

	// InsertFailedEvent parks an event that exhausted processing retries
	// in the dead-letter queue (issue #202).
	InsertFailedEvent(ctx context.Context, fe FailedEvent) error

	// CountFailedEvents returns the number of events parked in the
	// dead-letter queue for a network, used for the dlq_size metric.
	CountFailedEvents(ctx context.Context, network string) (int, error)

	// RecordTTLOperation persists one ExtendFootprintTTL or RestoreFootprint
	// transaction for the TTL history endpoint (issue #804). It is a no-op
	// when an identical (contract_id, tx_hash, key_xdr) row already exists.
	RecordTTLOperation(ctx context.Context, op TTLOperation) error

	// UpsertStorageEntries upserts storage entry snapshots for a contract.
	UpsertStorageEntries(ctx context.Context, entries []StorageEntry) error
	// ListStorageKeys returns the key_xdr of all live storage entries of a contract.
	ListStorageKeys(ctx context.Context, contractID string) ([]string, error)
	// MarkStorageEntriesArchived marks entries of a contract that are not in
	// activeKeys as archived.
	MarkStorageEntriesArchived(ctx context.Context, contractID string, activeKeys []string) error
}

// RedisClient is the subset of Redis operations the poller needs for advisory locks.
type RedisClient interface {
	// SetNX sets key to value with ttl if key does not already exist.
	// Returns true if the key was set (lock acquired).
	SetNX(ctx context.Context, key string, value string, ttl time.Duration) (bool, error)
	// Del releases the lock only if key's current value equals expectedValue,
	// using a compare-and-delete so one process never deletes another's lock.
	Del(ctx context.Context, key string, expectedValue string) error
	// Renew resets key's TTL to ttl only if key's current value equals
	// expectedValue, so the holder can extend a long-running lock.
	Renew(ctx context.Context, key string, expectedValue string, ttl time.Duration) (bool, error)
}

// ---- local mirror types (avoid importing apps/api from this package) ------
// The poller defines its own minimal types. The main.go adapter converts
// between apps/api types and these types when wiring up the real implementations.

// LatestLedger mirrors soroban.LatestLedger.
type LatestLedger struct {
	Sequence        uint32
	ProtocolVersion int
}

// EventFilter mirrors soroban.EventFilter.
type EventFilter struct {
	Type        string
	ContractIDs []string
}

// RPCEvent mirrors soroban.RPCEvent.
type RPCEvent struct {
	ID                       string
	ContractID               string
	Ledger                   uint32
	LedgerClosedAt           string
	TxHash                   string
	Type                     string
	Topic                    []string
	Value                    string
	InSuccessfulContractCall bool
	TransactionIndex         int
}

// GetEventsResult mirrors soroban.GetEventsResult.
type GetEventsResult struct {
	Events       []RPCEvent
	LatestLedger uint32
	Cursor       string
}

// TransactionResult mirrors soroban.TransactionResult.
type TransactionResult struct {
	Status           string
	Ledger           uint32
	LedgerClosedAt   time.Time
	ApplicationOrder int
	ResultXDR        string
	ResourceFee      int64
	// DiagnosticEventsXDR holds the base64 host diagnostic events (fn_call,
	// fn_return, core_metrics). Empty when the node does not expose them.
	DiagnosticEventsXDR []string
}

// LedgerEntry mirrors soroban.LedgerEntry.
type LedgerEntry struct {
	// Key is the base64-encoded LedgerKey that was requested.
	Key string
	// XDR is the base64-encoded LedgerEntry from getLedgerEntries.
	XDR string
	// LastModifiedLedgerSeq is the most recent ledger in which the entry
	// was modified.
	LastModifiedLedgerSeq uint32
	// LiveUntilLedgerSeq is the ledger at which the entry expires (issue #503).
	// Zero means the field was not returned by the RPC node.
	LiveUntilLedgerSeq uint32
}

// StorageEntry is a snapshot of one contract storage key (issue #503).
type StorageEntry struct {
	ContractID         string
	Network            string
	KeyXDR             string
	ValueXDR           string
	Durability         string // instance | persistent | temporary
	LiveUntilLedger    int64
	LastModifiedLedger int64
	Status             string // live | archived
}

// GetLedgerEntriesResult mirrors soroban.GetLedgerEntriesResult.
type GetLedgerEntriesResult struct {
	Entries        []LedgerEntry
	LatestLedger   uint32
	KeysNotFound   []string
	DuplicatedKeys []string
}

// WasmHashResult mirrors soroban.GetWasmHashResult.

// ContractUpgrade mirrors store.ContractUpgrade.
type ContractUpgrade struct {
	ContractID string
	FromHash   string
	ToHash     string
	Ledger     uint32
	TxHash     string
	At         time.Time
}

// Contract mirrors store.Contract (fields the poller needs).
type Contract struct {
	ID      string
	Status  string
	Network string
	// WasmHash is the current on-chain Wasm hash the poller last observed.
	WasmHash string
}

// Event mirrors store.Event.
type Event struct {
	ID               string
	ContractID       string
	Network          string
	Ledger           uint32
	LedgerClosedAt   time.Time
	TxHash           string
	Type             string
	TopicXDR         []string
	ValueXDR         string
	InSuccessfulCall bool
}

// FailedEvent mirrors store.FailedEvent for the indexer DLQ (issue #202).
type FailedEvent struct {
	EventID      string
	ContractID   string
	Network      string
	EventPayload []byte
	ErrorMessage string
	Attempts     int
}

// Invocation mirrors store.Invocation.
type Invocation struct {
	TxHash           string
	ContractID       string
	Network          string
	Ledger           uint32
	LedgerClosedAt   time.Time
	Status           string
	ResultXDR        string
	ApplicationOrder int

	// Decoded from the transaction's diagnostic events (issue #504). An
	// empty FunctionName and nil counters mean the node did not report them;
	// the columns are then stored as NULL rather than zero.
	FunctionName    string
	CPUInsn         *int64
	MemByte         *int64
	LedgerReadByte  *int64
	LedgerWriteByte *int64

	// FailureCategory and FailureCode classify a FAILED invocation by its
	// host error (issue #806, see internal/failure). Both are empty for any
	// other status and are then stored as NULL.
	FailureCategory string
	FailureCode     string
}

// SyncState mirrors store.SyncState.
type SyncState struct {
	ContractID string
	LastLedger uint32
}

// HourlyActivity is one per-hour aggregate bucket for a contract, used by the
// anomaly detector. CPU and fees are totals over the hour.
type HourlyActivity struct {
	Hour        time.Time // bucket start, UTC
	EventCount  int64
	InvokeCount int64
	CPU         int64 // sum of cpu_insn
	Fees        int64 // sum of resource fees, stroops
}

// Alert mirrors store.ContractAlert. TxHash carries a synthetic, deterministic
// key (see anomaly job) so implementations can de-duplicate re-runs.
type Alert struct {
	ContractID string
	Severity   string // Info | Warning | Critical
	Message    string
	Ledger     int64
	TxHash     string
	Timestamp  time.Time
}

// ExpiringStorageEntry is one live storage entry whose TTL is within the
// expiry-alert threshold (issue #510). It mirrors the columns the indexer's
// expiry scan reads from storage_entries, so the scan package never needs to
// import the store implementation.
type ExpiringStorageEntry struct {
	KeyXDR string
	// Durability is temporary | persistent | instance.
	Durability string
	// LiveUntilLedger is the ledger at which the entry expires.
	LiveUntilLedger int64
}

// HealthInputs mirrors store.HealthScoreInputs (issue #137). It carries the
// raw aggregates an implementation gathers so the pure healthscore package can
// compute the composite score without importing apps/api.
type HealthInputs struct {
	HealthyChecks     int64
	TotalChecks       int64
	WatchdogStatus    string
	TotalInvocations  int64
	FailedInvocations int64
	Activity          []HourlyActivity
	TotalStorage      int64
	ExpiringStorage   int64
}

// LedgerTransaction is one entry of a getTransactions page.
type LedgerTransaction struct {
	Status      string // SUCCESS | FAILED
	Ledger      uint32
	TxHash      string
	EnvelopeXDR string // base64 TransactionEnvelope
}

// GetTransactionsResult mirrors a getTransactions response page.
type GetTransactionsResult struct {
	Transactions []LedgerTransaction
	LatestLedger uint32
	// Cursor continues pagination after the last returned transaction.
	Cursor string
}

// WatchedAccount mirrors store.WatchedAccount (fields discovery needs).
type WatchedAccount struct {
	AccountID string
}

// TokenMetadata mirrors store.TokenMetadata (token/SAC metadata).
type TokenMetadata struct {
	AssetCode string
	Issuer    string
	Decimals  uint32
	Symbol    string
	Name      string
}

// DiscoveredContract mirrors store.DiscoveredContract.
type DiscoveredContract struct {
	ContractID string
	Network    string
	AccountID  string
	Ledger     int64
	IsSAC      bool
	SAC        *TokenMetadata
}

// ContractHealthScore mirrors store.ContractHealthScore.
type ContractHealthScore struct {
	ContractID           string
	Score                int32
	ComponentUptime      int32
	ComponentErrorRate   int32
	ComponentPerformance int32
	ComponentStorageTTL  int32
	ComputedAt           time.Time
}

// ContractVersion mirrors store.ContractVersion.
type ContractVersion struct {
	ContractID        string
	WasmHash          string
	FirstSeenLedger   int64
	TxHash            string
	VerifiedSourceRef string
}

// TTLOperation mirrors store.TTLOperation for the TTL history table.
type TTLOperation struct {
	ContractID     string
	Network        string
	TxHash         string
	Ledger         uint32
	LedgerClosedAt time.Time
	// OpType is "extend_ttl" or "restore_footprint".
	OpType        string
	KeyXDR        string
	OldLiveLedger *uint32
	NewLiveLedger *uint32
}

// ErrVersionNotFound is returned by GetLatestContractVersion when no entry exists.
var ErrVersionNotFound = errorString("poller: contract version not found")

type errorString string

func (e errorString) Error() string { return string(e) }

// ParkedTransaction is a transaction whose getTransaction call kept failing
// (issue #780). It stays parked until an operator requeues it and the indexer
// fetches it successfully.
type ParkedTransaction struct {
	Network      string
	ContractID   string
	TxHash       string
	ErrorMessage string
}
