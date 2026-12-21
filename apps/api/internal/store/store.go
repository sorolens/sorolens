// Package store defines the data-access layer for indexed Soroban contract
// data. It provides a Store interface backed by PostgreSQL (pgxpool) for
// persisting and querying contracts, events, invocations, storage entries,
// sync state, and global statistics.
//
// # Data model
//
// The Store manages five tables (contracts, events, invocations,
// storage_entries, and sync_state) that together form the indexed
// observability backend for Sorolens. Contracts are tracked by network and
// status; events carry decoded XDR values; invocations include per-call
// resource metrics (CPU, memory, ledger I/O, fees); storage entries track
// durability and TTL health; and sync state records the last-polled ledger
// per contract for incremental indexing.
//
// See internal/db/migrations/ for the full schema DDL.
package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store is the data-access interface for all indexer and API persistence.
// All methods accept a context so callers can enforce deadlines and
// propagate cancellation.
type Store interface {
	// UpsertContract inserts or updates a contract row.
	UpsertContract(ctx context.Context, c Contract) error

	// GetContract returns the contract with the given ID, or ErrNotFound.
	GetContract(ctx context.Context, contractID string) (Contract, error)

	// UntrackContract stops indexing a contract by flipping its status to
	// "paused". The row and all indexed history are retained; re-registering
	// the contract flips the status back to "pending" and resumes tracking.
	// Returns ErrNotFound when the contract does not exist. Untracking an
	// already-paused contract is a no-op success.
	UntrackContract(ctx context.Context, contractID string) error

	// ListContracts returns a cursor-paginated list of tracked contracts
	// matching the optional filters. cursor is opaque; pass "" for the first
	// page. Returns the next cursor (empty string when there are no more
	// pages) as the second return value.
	ListContracts(ctx context.Context, cursor string, limit int, f ContractFilters) ([]Contract, string, error)

	SearchContracts(ctx context.Context, query string, limit int) ([]Contract, error)

	// SearchEvents returns up to limit events whose transaction hash
	// contains query (case-insensitive prefix/substring match), newest
	// first. Results are deduplicated by tx_hash so a transaction that
	// emitted many events contributes only one row. Part of the global
	// search endpoint (issue #159).
	SearchEvents(ctx context.Context, query string, limit int) ([]Event, error)

	// SearchEventValues returns up to limit events whose decoded topic or
	// value text matches query using the event_tsv full-text index (issue
	// #798). Results are newest-first. cursor is opaque; pass "" for the
	// first page.
	SearchEventValues(ctx context.Context, query, cursor string, limit int) ([]Event, string, error)

	// SearchFunctions returns up to limit distinct contract function names
	// containing query (case-insensitive prefix/substring match), each
	// paired with its most recently recorded invocation. Part of the
	// global search endpoint (issue #159).
	SearchFunctions(ctx context.Context, query string, limit int) ([]FunctionMatch, error)

	// BatchInsertEvents inserts events, ignoring duplicates by primary key.
	// All rows are sent in a single network round-trip.
	BatchInsertEvents(ctx context.Context, events []Event) error

	// BatchInsertInvocations inserts invocations, ignoring duplicates.
	BatchInsertInvocations(ctx context.Context, invocations []Invocation) error

	// BatchInsertCallEdges inserts cross-contract call graph edges, ignoring
	// duplicates by (tx_hash, child_span_id) so re-indexing is idempotent.
	BatchInsertCallEdges(ctx context.Context, edges []CallEdge) error

	// UpsertStorageEntries inserts or updates storage entries for a contract.
	UpsertStorageEntries(ctx context.Context, entries []StorageEntry) error

	// GetSyncState returns the sync cursor for a contract, or a zero-value
	// SyncState (LastLedger == 0) if no state has been recorded yet.
	GetSyncState(ctx context.Context, contractID string) (SyncState, error)

	// UpsertSyncState writes the sync cursor for a contract.
	UpsertSyncState(ctx context.Context, s SyncState) error

	// GetGlobalStats returns aggregate counts across all tracked contracts.
	// Computed with a single SQL query.
	GetGlobalStats(ctx context.Context) (GlobalStats, error)

	// CreateNextMonthPartition creates the partition for next month if it does not exist.
	CreateNextMonthPartition(ctx context.Context) error

	// CreateMonthlyPartitionIfNotExists creates a partition for the given year/month if it does not exist.
	CreateMonthlyPartitionIfNotExists(ctx context.Context, year int, month int) error

	// MaintainPartitions ensures future partitions exist up to monthsAhead months ahead.
	MaintainPartitions(ctx context.Context, monthsAhead int) error

	// ArchiveOldEvents archives events older than retentionDays into events_archive.
	ArchiveOldEvents(ctx context.Context, retentionDays int) (int64, error)

	// GetIndexerCursor returns the last successfully committed ledger sequence for a network,
	// or 0 if no cursor has been recorded yet.
	GetIndexerCursor(ctx context.Context, network string) (uint32, error)

	// SetIndexerCursor updates the cursor for a network.
	SetIndexerCursor(ctx context.Context, network string, ledger uint32) error

	// BatchInsertWithCursor inserts events, invocations, cross-contract call
	// graph edges, upserts contract sync state, and advances the network indexer
	// cursor within a single database transaction. If any operation fails or the
	// process crashes mid-poll before commit, the entire batch is rolled back
	// atomically - which is what keeps a committed cursor from ever pointing
	// past a half-materialised call graph.
	BatchInsertWithCursor(ctx context.Context, network string, ledger uint32, events []Event, invocations []Invocation, callEdges []CallEdge, syncState SyncState) error

	// RecordContractVersion appends a new entry to the contract_versions table
	// if the given wasm_hash has not been seen before for this contract.
	// It is a no-op (returns nil) when the (contract_id, wasm_hash) pair already
	// exists, making repeated indexer calls idempotent.
	RecordContractVersion(ctx context.Context, v ContractVersion) error

	// ListContractVersions returns all recorded Wasm hash entries for the given
	// contract, sorted chronologically by first_seen_ledger ascending.
	ListContractVersions(ctx context.Context, contractID string) ([]ContractVersion, error)

	// GetLatestContractVersion returns the most recently seen ContractVersion for
	// the given contract. Returns ErrNotFound when no version has been recorded yet.
	GetLatestContractVersion(ctx context.Context, contractID string) (ContractVersion, error)

	// IncrementRollups increments the hourly and daily rollup buckets for a
	// contract's indexing window (issue #788). events, invocations, and failures
	// are the counts for the window that just committed; closedAt is the latest
	// ledger_closed_at in the window, used to derive the hour/day bucket.
	// A network-wide aggregate row (contract_id = '') is updated alongside the
	// per-contract row. Best-effort: callers log and continue on error.
	IncrementRollups(ctx context.Context, network, contractID string, closedAt time.Time, events, invocations, failures int) error
}

// AlertSubscriptionStore is the read/write surface for alert webhook subscriptions.
type AlertSubscriptionStore interface {
	Create(ctx context.Context, s AlertSubscription) error
	ListByContract(ctx context.Context, contractID string) ([]AlertSubscription, error)
	Delete(ctx context.Context, id string) error
	ListAll(ctx context.Context) ([]AlertSubscription, error)
	// GetSubscription returns one subscription by id, or ErrNotFound.
	GetSubscription(ctx context.Context, id string) (AlertSubscription, error)
	// RotateSigningSecret replaces a subscription's signing secret and stamps
	// the rotation time. Returns ErrNotFound if the id is unknown.
	RotateSigningSecret(ctx context.Context, id, secret, hash string, rotatedAt time.Time) error
}

// ContractTagStore is the read/write surface for user-defined contract tags.
// Tags are stored in the contract_tags table, one row per (contract, tag).
type ContractTagStore interface {
	// AddContractTag adds a tag to a contract. Adding an existing tag is a
	// no-op (idempotent).
	AddContractTag(ctx context.Context, contractID, tag string) error
	// RemoveContractTag removes a tag from a contract. Removing a tag that
	// is not present is a no-op (idempotent).
	RemoveContractTag(ctx context.Context, contractID, tag string) error
	// ListContractTags returns a contract's tags in ascending order.
	ListContractTags(ctx context.Context, contractID string) ([]string, error)
}

// ContractNoteStore is the read/write surface for markdown notes attached to a
// tracked contract (issue #164). A note records the kind of context that
// otherwise lives in a chat thread: why a contract was upgraded, who owns it,
// what was migrated when.
type ContractNoteStore interface {
	// AddContractNote appends a note authored by author and returns the stored
	// row with its server-assigned id and timestamps.
	AddContractNote(ctx context.Context, contractID, author, body string) (ContractNote, error)

	// GetContractNote returns one note scoped to its contract, or ErrNotFound
	// when the contract has no such note.
	GetContractNote(ctx context.Context, contractID, noteID string) (ContractNote, error)

	// ListContractNotes returns a contract's notes newest first. A contract
	// with no notes yields an empty, non-nil slice.
	ListContractNotes(ctx context.Context, contractID string) ([]ContractNote, error)

	// UpdateContractNote replaces a note body and returns the updated row, or
	// ErrNotFound. The author is never reassigned.
	UpdateContractNote(ctx context.Context, contractID, noteID, body string) (ContractNote, error)

	// DeleteContractNote removes a note. Deleting a note that is not present is
	// a no-op, so a retried delete succeeds.
	DeleteContractNote(ctx context.Context, contractID, noteID string) error
}

// WatchlistStore is the interface for per-user watchlist (bookmark) operations.
type WatchlistStore interface {
	// AddToWatchlist adds a contract to a user's watchlist.
	AddToWatchlist(ctx context.Context, userID, contractID string) error

	// RemoveFromWatchlist removes a contract from a user's watchlist.
	RemoveFromWatchlist(ctx context.Context, userID, contractID string) error

	// ListWatchlist returns all contract IDs in a user's watchlist.
	ListWatchlist(ctx context.Context, userID string) ([]string, error)

	// IsInWatchlist checks if a contract is in a user's watchlist.
	IsInWatchlist(ctx context.Context, userID, contractID string) (bool, error)
}

// UserStore is the data-access surface for role-based access control and
// user lookups used by the RBAC middleware.
type UserStore interface {
	// UpsertUser inserts or updates a user, setting its role. Missing GitHub
	// IDs and roles are left untouched on update.
	UpsertUser(ctx context.Context, u User) error
	// GetUserByID returns the user with the given ID, or ErrNotFound.
	GetUserByID(ctx context.Context, id string) (User, error)
	// GetUserByGitHubID returns the user whose GitHub ID matches, or
	// ErrNotFound.
	GetUserByGitHubID(ctx context.Context, githubID string) (User, error)
}

// LabelStore persists public and workspace-scoped human-readable identifiers.
type LabelStore interface {
	UpsertLabel(ctx context.Context, label Label) error
	ListLabels(ctx context.Context, workspaceID, query string) ([]Label, error)
	ResolveLabel(ctx context.Context, workspaceID, query string) (Label, error)
}

// ContractTokenStore is the read/write surface for SAC token metadata.
type ContractTokenStore interface {
	// UpsertContractToken inserts or updates token metadata for a contract.
	UpsertContractToken(ctx context.Context, contractID string, m TokenMetadata) error
	// GetContractToken returns token metadata for a contract, or ErrNotFound.
	GetContractToken(ctx context.Context, contractID string) (TokenMetadata, error)
}

// ContractBulkStore is the write surface for bulk contract actions used by the
// /api/v1/contracts/batch endpoint.
type ContractBulkStore interface {
	// DeleteContracts permanently untracks the given contracts. Each contract
	// row is removed together with every indexed row that references it
	// (events, invocations, storage entries and history, sync state, upgrades,
	// health scores, performance baselines) in a single transaction, so a
	// partial untrack cannot leave orphaned data. Watchlist rows cascade.
	// Returns the number of contracts actually deleted.
	DeleteContracts(ctx context.Context, ids []string) (int64, error)

	// SetContractLabel sets the label (tag) on each of the given contracts and
	// returns the number of contracts updated.
	SetContractLabel(ctx context.Context, ids []string, label string) (int64, error)
}

// ContractFilters holds optional query filters for listing contracts.
type ContractFilters struct {
	// Network restricts results to one of testnet | mainnet | futurenet.
	// Empty means all networks.
	Network string
	// Status restricts results to one contract status (e.g. "active").
	// Empty means all statuses.
	Status string
	// Tag restricts results to contracts carrying this tag. Empty means
	// no tag filter.
	Tag string
	// Sort is the column to order by, one of id, label, network, status,
	// added_at. Empty means the default (id ASC). See ValidContractSort.
	Sort string
	// SortDir is "asc" or "desc". Empty means asc.
	SortDir string
}

// contractSortColumns is the whitelist of columns ListContracts may order by,
// mapped to their SQL identifiers. Only these values are ever interpolated
// into the ORDER BY clause, so the sort parameter cannot inject SQL.
var contractSortColumns = map[string]string{
	"id":       "id",
	"label":    "label",
	"network":  "network",
	"status":   "status",
	"added_at": "added_at",
}

// ValidContractSort reports whether col is a sortable contracts column.
func ValidContractSort(col string) bool {
	return contractSortColumns[col] != ""
}

// DeliveryStatusClass narrows ListDeliveries to deliveries whose response
// falls in a given HTTP status class, or that never got a response at all
// (issue #1000).
type DeliveryStatusClass string

const (
	// DeliveryStatusClassNone matches deliveries with no response at all: a
	// transport failure such as a timeout or a connection refusal, where
	// ResponseStatus is nil.
	DeliveryStatusClassNone DeliveryStatusClass = "none"
	DeliveryStatusClass2xx  DeliveryStatusClass = "2xx"
	DeliveryStatusClass3xx  DeliveryStatusClass = "3xx"
	DeliveryStatusClass4xx  DeliveryStatusClass = "4xx"
	DeliveryStatusClass5xx  DeliveryStatusClass = "5xx"
)

// ValidDeliveryStatusClasses reports whether class is a status class
// ListDeliveries accepts.
func ValidDeliveryStatusClasses(class DeliveryStatusClass) bool {
	switch class {
	case DeliveryStatusClassNone, DeliveryStatusClass2xx, DeliveryStatusClass3xx,
		DeliveryStatusClass4xx, DeliveryStatusClass5xx:
		return true
	default:
		return false
	}
}

// DeliveryStore is the read/write surface for webhook delivery records
// (issue #828).
type DeliveryStore interface {
	// ListDeliveries returns deliveries for a subscription, newest first.
	// cursor is opaque; pass "" for the first page. statusClass narrows the
	// page to one HTTP response class, or DeliveryStatusClassNone for
	// deliveries with no response; pass "" for no filter.
	ListDeliveries(ctx context.Context, subscriptionID, cursor string, limit int, statusClass DeliveryStatusClass) ([]WebhookDelivery, string, error)

	// GetDelivery returns one delivery by id, or ErrNotFound.
	GetDelivery(ctx context.Context, id string) (WebhookDelivery, error)

	// UpsertDelivery inserts or updates a delivery row.
	UpsertDelivery(ctx context.Context, d WebhookDelivery) error

	// RetryDelivery marks a delivery for immediate retry and increments the
	// attempt counter, but only if the delivery belongs to subscriptionID.
	// Returns ErrNotFound if id is unknown or belongs to another subscription;
	// in that case nothing is written.
	RetryDelivery(ctx context.Context, subscriptionID, id string) (WebhookDelivery, error)
}

// IdempotencyStore is the read/write surface for idempotency keys (issue #784).
type IdempotencyStore interface {
	// ClaimIdempotencyKey atomically inserts a new in-flight record or returns
	// the existing one. It returns (record, true, nil) on a fresh claim and
	// (existing, false, nil) when the key already exists. The caller must call
	// CompleteIdempotencyKey once the response is ready.
	ClaimIdempotencyKey(ctx context.Context, apiKeyID, key, bodyFingerprint string) (IdempotencyRecord, bool, error)

	// GetIdempotencyRecord returns the saved record, or ErrNotFound.
	GetIdempotencyRecord(ctx context.Context, apiKeyID, key string) (IdempotencyRecord, error)

	// CompleteIdempotencyKey saves the response and marks the record no longer
	// in-flight.
	CompleteIdempotencyKey(ctx context.Context, apiKeyID, key string, status int, headers map[string]string, body string) error

	// ReleaseIdempotencyKey deletes an in-flight claim that will never be
	// completed (for example because the handler panicked) so the key can be
	// used again. Completed records are left untouched.
	ReleaseIdempotencyKey(ctx context.Context, apiKeyID, key string) error

	// DeleteExpiredIdempotencyKeys removes records past their expiry.
	DeleteExpiredIdempotencyKeys(ctx context.Context) (int64, error)
}

// NewStore returns a Store backed by the given pgxpool.Pool.
func NewStore(pool *pgxpool.Pool) Store {
	return &postgresStore{pool: pool}
}
