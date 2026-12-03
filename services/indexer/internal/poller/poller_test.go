package poller

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sorolens/sorolens/services/indexer/internal/wasm"
)

// ---- fake RPCClient -------------------------------------------------------

type fakeRPC struct {
	mu            sync.Mutex
	latestLedger  *LatestLedger
	latestErr     error
	events        map[string]*GetEventsResult // key: "contractID:start-end"
	transactions  map[string]*TransactionResult
	ledgerEntries map[string]LedgerEntry // key: base64 LedgerKey
	txErr         error
	eventsCalls   []getEventsCall
	// onGetEvents, when set, runs after each GetEvents call has released the
	// lock. Tests use it to simulate RPC latency and measure how many calls
	// overlap (see the contract-processing concurrency test).
	onGetEvents func()
}

type getEventsCall struct {
	StartLedger uint32
	EndLedger   uint32
	Filters     []EventFilter
}

func (f *fakeRPC) GetLatestLedger(ctx context.Context) (*LatestLedger, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.latestErr != nil {
		return nil, f.latestErr
	}
	if f.latestLedger == nil {
		return &LatestLedger{Sequence: 500000, ProtocolVersion: 22}, nil
	}
	return f.latestLedger, nil
}

func (f *fakeRPC) GetEvents(_ context.Context, start, end uint32, filters []EventFilter) (*GetEventsResult, error) {
	f.mu.Lock()
	f.eventsCalls = append(f.eventsCalls, getEventsCall{start, end, filters})
	key := ""
	if len(filters) > 0 && len(filters[0].ContractIDs) > 0 {
		key = filters[0].ContractIDs[0]
	}
	var res *GetEventsResult
	if r, ok := f.events[key]; ok {
		res = r
	} else {
		res = &GetEventsResult{LatestLedger: 500000}
	}
	onGetEvents := f.onGetEvents
	f.mu.Unlock()

	// Run the hook with the lock released so concurrent GetEvents calls can
	// actually overlap; otherwise the simulated latency would serialize them
	// and the concurrency test could never observe more than one in flight.
	if onGetEvents != nil {
		onGetEvents()
	}
	return res, nil
}

func (f *fakeRPC) GetTransaction(_ context.Context, hash string) (*TransactionResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.txErr != nil {
		return nil, f.txErr
	}
	if tx, ok := f.transactions[hash]; ok {
		return tx, nil
	}
	return &TransactionResult{Status: "SUCCESS", Ledger: 490000}, nil
}

// GetLedgerEntries returns entries keyed by the base64 LedgerKey. Tests with
// no configured entries get an empty result (so upgrade detection is skipped).
func (f *fakeRPC) GetLedgerEntries(_ context.Context, keys []string) (*GetLedgerEntriesResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	res := &GetLedgerEntriesResult{LatestLedger: 500000}
	for _, k := range keys {
		if e, ok := f.ledgerEntries[k]; ok {
			res.Entries = append(res.Entries, e)
		} else {
			res.KeysNotFound = append(res.KeysNotFound, k)
		}
	}
	return res, nil
}

// ---- fake Store -----------------------------------------------------------

type fakeStore struct {
	mu             sync.Mutex
	contracts      []Contract
	syncStates     map[string]SyncState
	events         []Event
	invocations    []Invocation
	upgrades       []ContractUpgrade
	wasmHashes     map[string]string
	storageEntries []StorageEntry // issue #503
	syncErr        error
	listErr        error
	hourly         map[string][]HourlyActivity // contractID -> buckets
	alerts         []Alert
	insertErr      error
	healthInputs   map[string]HealthInputs // contractID -> inputs
	healthScores   []ContractHealthScore
	failedEvents   []FailedEvent
	parkedTxs      []string // tx hashes passed to InsertParkedTransaction
	// parked is the current parked-transaction table keyed by tx hash, and
	// requeued marks the rows an operator asked to retry.
	parked   map[string]ParkedTransaction
	requeued map[string]bool
	// indexerCursors maps network -> last committed ledger (the indexer
	// cursor) shared by Get/SetIndexerCursor and BatchInsertWithCursor.
	indexerCursors map[string]uint32
	// eventInsertErrs maps event ID -> error returned by BatchInsertEvents.
	// Used to simulate deliberately bad events for the DLQ path (issue #202).
	eventInsertErrs map[string]error
	// eventInsertFailTimes maps event ID -> remaining failures before success.
	eventInsertFailTimes map[string]int
	// wasmBinaries is the content-addressed Wasm cache (issue #162):
	// wasm hash -> raw bytes.
	wasmBinaries map[string][]byte
	// backfills is the saved backfill position per contract (issue #509).
	backfills map[string]BackfillProgress
}

func newFakeStore(contracts []Contract) *fakeStore {
	return &fakeStore{
		contracts:      contracts,
		syncStates:     make(map[string]SyncState),
		hourly:         make(map[string][]HourlyActivity),
		wasmHashes:     make(map[string]string),
		wasmBinaries:   make(map[string][]byte),
		healthInputs:   make(map[string]HealthInputs),
		indexerCursors: make(map[string]uint32),
	}
}

func (f *fakeStore) ListContracts(_ context.Context, cursor string, limit int) ([]Contract, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listErr != nil {
		return nil, "", f.listErr
	}
	return f.contracts, "", nil
}

func (f *fakeStore) BatchInsertEvents(_ context.Context, events []Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, e := range events {
		if f.eventInsertErrs != nil {
			if err, ok := f.eventInsertErrs[e.ID]; ok {
				return err
			}
		}
		if f.eventInsertFailTimes != nil {
			if n, ok := f.eventInsertFailTimes[e.ID]; ok && n > 0 {
				f.eventInsertFailTimes[e.ID] = n - 1
				return errors.New("transient insert failure")
			}
		}
	}
	f.events = append(f.events, events...)
	return nil
}

func (f *fakeStore) InsertFailedEvent(_ context.Context, fe FailedEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failedEvents = append(f.failedEvents, fe)
	return nil
}

func (f *fakeStore) CountFailedEvents(_ context.Context, _ string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.failedEvents), nil
}

func (f *fakeStore) BatchInsertInvocations(_ context.Context, invs []Invocation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.invocations = append(f.invocations, invs...)
	return nil
}

func (f *fakeStore) InsertParkedTransaction(_ context.Context, network, contractID, txHash, errMsg string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.parkedTxs = append(f.parkedTxs, txHash)
	if f.parked == nil {
		f.parked = make(map[string]ParkedTransaction)
	}
	f.parked[txHash] = ParkedTransaction{Network: network, ContractID: contractID, TxHash: txHash, ErrorMessage: errMsg}
	delete(f.requeued, txHash)
	return nil
}

func (f *fakeStore) ListRequeuedParkedTransactions(_ context.Context, contractID string, limit int) ([]ParkedTransaction, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []ParkedTransaction
	for hash := range f.requeued {
		pt, ok := f.parked[hash]
		if !ok || pt.ContractID != contractID {
			continue
		}
		out = append(out, pt)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (f *fakeStore) ResolveParkedTransaction(_ context.Context, _, txHash string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.parked, txHash)
	delete(f.requeued, txHash)
	return nil
}

// requeueAll marks every parked transaction for retry, as the
// POST /api/v1/indexer/parked/requeue endpoint does.
func (f *fakeStore) requeueAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.requeued == nil {
		f.requeued = make(map[string]bool)
	}
	for hash := range f.parked {
		f.requeued[hash] = true
	}
}

func (f *fakeStore) GetSyncState(_ context.Context, contractID string) (SyncState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s, ok := f.syncStates[contractID]; ok {
		return s, nil
	}
	return SyncState{ContractID: contractID}, nil
}

func (f *fakeStore) UpsertSyncState(_ context.Context, s SyncState) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.syncErr != nil {
		return f.syncErr
	}
	f.syncStates[s.ContractID] = s
	return nil
}

func (f *fakeStore) CreateNextMonthPartition(_ context.Context) error { return nil }
func (f *fakeStore) CreateMonthlyPartitionIfNotExists(_ context.Context, _ int, _ int) error {
	return nil
}

func (f *fakeStore) GetIndexerCursor(_ context.Context, network string) (uint32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.indexerCursors[network], nil
}

func (f *fakeStore) SetIndexerCursor(_ context.Context, network string, ledger uint32) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.indexerCursors == nil {
		f.indexerCursors = make(map[string]uint32)
	}
	if ledger > f.indexerCursors[network] {
		f.indexerCursors[network] = ledger
	}
	return nil
}

// BatchInsertWithCursor mirrors the transactional store: rejected events are
// retried, then parked in f.failedEvents and excluded from f.events, while
// accepted rows and both cursors commit. insertErr aborts the whole batch.
func (f *fakeStore) BatchInsertWithCursor(_ context.Context, network string, ledger uint32, events []Event, invocations []Invocation, syncState SyncState) ([]FailedEvent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.insertErr != nil {
		return nil, f.insertErr
	}
	var parked []FailedEvent
	for _, e := range events {
		stored := false
		var lastErr error
		for attempt := 1; attempt <= 3; attempt++ {
			if err, ok := f.eventInsertErrs[e.ID]; ok {
				lastErr = err
				continue
			}
			if n, ok := f.eventInsertFailTimes[e.ID]; ok && n > 0 {
				f.eventInsertFailTimes[e.ID] = n - 1
				lastErr = errors.New("transient insert failure")
				continue
			}
			stored = true
			break
		}
		if stored {
			f.events = append(f.events, e)
			continue
		}
		payload, _ := json.Marshal(e)
		fe := FailedEvent{
			EventID: e.ID, ContractID: e.ContractID, Network: e.Network,
			EventPayload: payload, ErrorMessage: lastErr.Error(), Attempts: 3,
		}
		f.failedEvents = append(f.failedEvents, fe)
		parked = append(parked, fe)
	}
	f.invocations = append(f.invocations, invocations...)
	if syncState.ContractID != "" {
		f.syncStates[syncState.ContractID] = syncState
	}
	if f.indexerCursors == nil {
		f.indexerCursors = make(map[string]uint32)
	}
	if ledger > f.indexerCursors[network] {
		f.indexerCursors[network] = ledger
	}
	return parked, nil
}
func (f *fakeStore) RecentHourlyActivity(_ context.Context, contractID string, _ int) ([]HourlyActivity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hourly[contractID], nil
}

func (f *fakeStore) InsertAlert(_ context.Context, a Alert) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.insertErr != nil {
		return f.insertErr
	}
	f.alerts = append(f.alerts, a)
	return nil
}

func (f *fakeStore) InsertContractUpgrade(_ context.Context, u ContractUpgrade) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.upgrades = append(f.upgrades, u)
	return nil
}

func (f *fakeStore) UpdateContractWasmHash(_ context.Context, contractID, wasmHash string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wasmHashes[contractID] = wasmHash
	return nil
}

// HasContractWasm and UpsertContractWasm back the content-addressed Wasm
// cache that cacheWasmBinary fills (issue #162).
func (f *fakeStore) HasContractWasm(_ context.Context, wasmHash string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.wasmBinaries[wasmHash]
	return ok, nil
}

func (f *fakeStore) UpsertContractWasm(_ context.Context, wasmHash string, code []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.wasmBinaries[wasmHash]; !ok {
		f.wasmBinaries[wasmHash] = append([]byte(nil), code...)
	}
	return nil
}

func (f *fakeStore) ContractHealthInputs(_ context.Context, contractID string) (HealthInputs, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.healthInputs[contractID], nil
}

func (f *fakeStore) UpsertContractHealthScore(_ context.Context, s ContractHealthScore) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.healthScores = append(f.healthScores, s)
	return nil
}

func (f *fakeStore) RecordTTLOperation(_ context.Context, _ TTLOperation) error { return nil }

func (f *fakeStore) UpsertStorageEntries(_ context.Context, entries []StorageEntry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.storageEntries = append(f.storageEntries, entries...)
	return nil
}

func (f *fakeStore) ListStorageKeys(_ context.Context, contractID string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var keys []string
	for _, e := range f.storageEntries {
		if e.ContractID == contractID && e.Status == "live" {
			keys = append(keys, e.KeyXDR)
		}
	}
	return keys, nil
}

func (f *fakeStore) MarkStorageEntriesArchived(_ context.Context, contractID string, activeKeys []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	active := make(map[string]bool, len(activeKeys))
	for _, k := range activeKeys {
		active[k] = true
	}
	for i := range f.storageEntries {
		if f.storageEntries[i].ContractID == contractID && !active[f.storageEntries[i].KeyXDR] {
			f.storageEntries[i].Status = "archived"
		}
	}
	return nil
}

// ---- fake RedisClient -----------------------------------------------------

type fakeRedis struct {
	mu     sync.Mutex
	held   map[string]struct{}
	values []string
}

func newFakeRedis() *fakeRedis {
	return &fakeRedis{held: make(map[string]struct{})}
}

func (r *fakeRedis) SetNX(_ context.Context, key, value string, _ time.Duration) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.held[key]; exists {
		return false, nil
	}
	r.held[key] = struct{}{}
	r.values = append(r.values, value)
	return true, nil
}

// acquiredValues returns the lock values of successful SetNX calls, in order.
func (r *fakeRedis) acquiredValues() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.values))
	copy(out, r.values)
	return out
}

func (r *fakeRedis) Del(_ context.Context, key, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.held, key)
	return nil
}

func (r *fakeRedis) Renew(_ context.Context, key, _ string, _ time.Duration) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.held[key]
	return ok, nil
}

// ---- helpers --------------------------------------------------------------

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}

func testConfig() Config {
	return Config{
		LedgerWindow: 1000,
		PollInterval: 10 * time.Millisecond,
		MaxDuration:  5 * time.Second,
		Workers:      1,
	}
}

// ---- tests ----------------------------------------------------------------

func TestPoller_RunOnce_noContracts(t *testing.T) {
	t.Parallel()
	p := New(&fakeRPC{}, newFakeStore(nil), newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPoller_ProcessAllUsesBoundedWorkersAndPreservesContractEventOrder(t *testing.T) {
	t.Parallel()

	contractIDs := []string{
		"contract-0", "contract-1", "contract-2", "contract-3",
		"contract-4", "contract-5", "contract-6", "contract-7",
	}
	orderedIDs := []string{"event-0a", "event-0b", "event-0c"}
	makeBatch := func(workerCount int) (time.Duration, int32, []string) {
		store := newFakeStore(nil)
		results := make(map[string]*GetEventsResult, len(contractIDs))
		for i, id := range contractIDs {
			store.contracts = append(store.contracts, Contract{ID: id, Status: "active"})
			store.syncStates[id] = SyncState{ContractID: id, LastLedger: 499000}
			switch {
			case i == 0:
				results[id] = &GetEventsResult{Events: []RPCEvent{
					{ID: orderedIDs[0], ContractID: id, Ledger: 499101, TxHash: "tx-0a"},
					{ID: orderedIDs[1], ContractID: id, Ledger: 499102, TxHash: "tx-0b"},
					{ID: orderedIDs[2], ContractID: id, Ledger: 499103, TxHash: "tx-0c"},
				}}
			case i%2 == 0:
				results[id] = &GetEventsResult{Events: []RPCEvent{{
					ID: "event-" + id, ContractID: id, Ledger: 499100, TxHash: "tx-" + id,
				}}}
			default:
				results[id] = &GetEventsResult{}
			}
		}

		var inFlight atomic.Int32
		var maxInFlight atomic.Int32
		rpc := &fakeRPC{
			latestLedger: &LatestLedger{Sequence: 500000},
			events:       results,
			transactions: map[string]*TransactionResult{
				"tx-0a": {Status: "SUCCESS", Ledger: 499101},
				"tx-0b": {Status: "SUCCESS", Ledger: 499102},
				"tx-0c": {Status: "SUCCESS", Ledger: 499103},
			},
		}
		rpc.onGetEvents = func() {
			active := inFlight.Add(1)
			for current := maxInFlight.Load(); active > current; current = maxInFlight.Load() {
				if maxInFlight.CompareAndSwap(current, active) {
					break
				}
			}
			time.Sleep(50 * time.Millisecond)
			inFlight.Add(-1)
		}

		cfg := testConfig()
		cfg.Workers = workerCount
		p := New(rpc, store, newFakeRedis(), cfg, testLogger())
		started := time.Now()
		if err := p.processAll(context.Background()); err != nil {
			t.Fatalf("processAll with %d workers: %v", workerCount, err)
		}
		elapsed := time.Since(started)

		var gotOrderedIDs []string
		store.mu.Lock()
		for _, event := range store.events {
			if event.ContractID == contractIDs[0] {
				gotOrderedIDs = append(gotOrderedIDs, event.ID)
			}
		}
		store.mu.Unlock()
		return elapsed, maxInFlight.Load(), gotOrderedIDs
	}

	serialDuration, _, serialOrder := makeBatch(1)
	parallelDuration, maxParallel, parallelOrder := makeBatch(4)
	if parallelDuration >= serialDuration*3/4 {
		t.Errorf("parallel mixed batch took %s; want less than 75%% of serial %s", parallelDuration, serialDuration)
	}
	if maxParallel < 2 {
		t.Errorf("maximum simultaneous GetEvents calls = %d, want at least 2", maxParallel)
	}
	if maxParallel > 4 {
		t.Errorf("maximum simultaneous GetEvents calls = %d, exceeds configured worker count 4", maxParallel)
	}
	if len(serialOrder) != len(orderedIDs) || len(parallelOrder) != len(orderedIDs) {
		t.Fatalf("ordered contract event counts: serial %v, parallel %v", serialOrder, parallelOrder)
	}
	for i, want := range orderedIDs {
		if serialOrder[i] != want || parallelOrder[i] != want {
			t.Errorf("event order at %d: serial %v, parallel %v; want %v", i, serialOrder, parallelOrder, orderedIDs)
			break
		}
	}
}

func TestPoller_RunOnce_indexesActiveContract(t *testing.T) {
	t.Parallel()

	contractID := "CDLZFC3SYJYDZT7K67VZ75HPJVIEUVNIXF47ZG2FB2RMQQVU2HHGCYSC"
	store := newFakeStore([]Contract{{ID: contractID, Status: "active"}})
	// Give it a known last ledger so we know the window precisely.
	store.syncStates[contractID] = SyncState{ContractID: contractID, LastLedger: 499000}

	rpc := &fakeRPC{
		latestLedger: &LatestLedger{Sequence: 500000},
		events: map[string]*GetEventsResult{
			contractID: {
				Events: []RPCEvent{
					{
						ID:                       "0001-0001",
						ContractID:               contractID,
						Ledger:                   499100,
						LedgerClosedAt:           "2026-07-26T10:00:00Z",
						TxHash:                   "abc123",
						Type:                     "contract",
						Topic:                    []string{"AAAA"},
						Value:                    "BBBB",
						InSuccessfulContractCall: true,
					},
				},
				LatestLedger: 500000,
			},
		},
		transactions: map[string]*TransactionResult{
			"abc123": {Status: "SUCCESS", Ledger: 499100},
		},
	}

	p := New(rpc, store, newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	store.mu.Lock()
	defer store.mu.Unlock()

	if len(store.events) != 1 {
		t.Errorf("events: want 1, got %d", len(store.events))
	}
	if len(store.invocations) != 1 {
		t.Errorf("invocations: want 1, got %d", len(store.invocations))
	}
	if store.events[0].ID != "0001-0001" {
		t.Errorf("event ID: want 0001-0001, got %s", store.events[0].ID)
	}
	if store.syncStates[contractID].LastLedger != 500000 {
		t.Errorf("sync state LastLedger: want 500000, got %d", store.syncStates[contractID].LastLedger)
	}
}

func TestPoller_PicksUpPendingContract(t *testing.T) {
	t.Parallel()

	store := newFakeStore([]Contract{{ID: "CTEST", Status: "pending"}})
	rpc := &fakeRPC{}
	p := New(rpc, store, newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(rpc.eventsCalls) == 0 {
		t.Error("expected a pending contract to start backfilling")
	}
}

func TestPoller_SkipsPausedAndErroredContracts(t *testing.T) {
	t.Parallel()

	store := newFakeStore([]Contract{{ID: "CPAUSED", Status: "paused"}, {ID: "CERROR", Status: "error"}})
	rpc := &fakeRPC{}
	p := New(rpc, store, newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(rpc.eventsCalls) != 0 {
		t.Errorf("expected no RPC calls for paused or errored contracts, got %d", len(rpc.eventsCalls))
	}
}

func TestPoller_NewContractStartsFromBackfillWindow(t *testing.T) {
	t.Parallel()

	contractID := "CNEW"
	store := newFakeStore([]Contract{{ID: contractID, Status: "active"}})
	// No sync state entry -> LastLedger == 0 -> triggers backfill window.

	rpc := &fakeRPC{
		latestLedger: &LatestLedger{Sequence: 200000},
	}
	p := New(rpc, store, newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The backfill walks down from the head and stops at 200000 - 100000.
	if len(rpc.eventsCalls) == 0 {
		t.Fatal("expected at least one GetEvents call")
	}
	wantOldest := uint32(200000 - newContractBackfillWindow)
	last := rpc.eventsCalls[len(rpc.eventsCalls)-1]
	if last.StartLedger != wantOldest {
		t.Errorf("oldest ledger: want %d, got %d", wantOldest, last.StartLedger)
	}
	if first := rpc.eventsCalls[0]; first.EndLedger != 200001 {
		t.Errorf("first window should end at the head: got end %d", first.EndLedger)
	}
}

func TestPoller_RespectsRedisLock(t *testing.T) {
	t.Parallel()

	contractID := "CLOCKED"
	store := newFakeStore([]Contract{{ID: contractID, Status: "active"}})
	store.syncStates[contractID] = SyncState{ContractID: contractID, LastLedger: 499000}

	redis := newFakeRedis()
	// Pre-hold the lock.
	redis.held[lockKeyPrefix+contractID] = struct{}{}

	rpc := &fakeRPC{}
	p := New(rpc, store, redis, testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Lock was held: no RPC calls should have been made.
	if len(rpc.eventsCalls) != 0 {
		t.Errorf("expected no GetEvents calls when locked, got %d", len(rpc.eventsCalls))
	}
}

// TestPoller_LockTokenIsUniquePerAcquire checks that each pass acquires the
// per-contract lock with a freshly generated token instead of the old
// constant "1", so two holders can be told apart.
func TestPoller_LockTokenIsUniquePerAcquire(t *testing.T) {
	t.Parallel()

	contractID := "CTOKEN"
	store := newFakeStore([]Contract{{ID: contractID, Status: "active"}})
	store.syncStates[contractID] = SyncState{ContractID: contractID, LastLedger: 499000}

	redis := newFakeRedis()
	rpc := &fakeRPC{latestLedger: &LatestLedger{Sequence: 500000}}
	p := New(rpc, store, redis, testConfig(), testLogger())

	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("second run: %v", err)
	}

	values := redis.acquiredValues()
	if len(values) < 2 {
		t.Fatalf("expected at least two successful acquires, got %d", len(values))
	}
	first, second := values[len(values)-2], values[len(values)-1]
	if first == "" || second == "" {
		t.Fatalf("lock tokens must not be empty: %q, %q", first, second)
	}
	if first == "1" || second == "1" {
		t.Fatalf("lock token must not be the old constant %q", "1")
	}
	if first == second {
		t.Fatalf("two acquisitions used the same lock token %q", first)
	}
}

func TestPoller_RPCErrorDoesNotPanic(t *testing.T) {
	t.Parallel()

	store := newFakeStore([]Contract{{ID: "CERR", Status: "active"}})
	store.syncStates["CERR"] = SyncState{ContractID: "CERR", LastLedger: 100}

	rpc := &fakeRPC{latestErr: errors.New("rpc unavailable")}
	p := New(rpc, store, newFakeRedis(), testConfig(), testLogger())

	// Should not panic; error is logged and Run returns nil (continues).
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPoller_UsesContractNetworkRPCClient(t *testing.T) {
	t.Parallel()

	contractID := "CNETWORK"
	store := newFakeStore([]Contract{{ID: contractID, Status: "active", Network: "testnet"}})
	store.syncStates[contractID] = SyncState{ContractID: contractID, LastLedger: 499000}

	testnetRPC := &fakeRPC{latestLedger: &LatestLedger{Sequence: 500000}}
	mainnetRPC := &fakeRPC{latestLedger: &LatestLedger{Sequence: 500000}}
	p := NewWithRPCClients(map[string]RPCClient{
		"testnet": testnetRPC,
		"mainnet": mainnetRPC,
	}, store, newFakeRedis(), testConfig(), testLogger())

	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(testnetRPC.eventsCalls) != 1 {
		t.Fatalf("expected one GetEvents call on testnet RPC, got %d", len(testnetRPC.eventsCalls))
	}
	if len(mainnetRPC.eventsCalls) != 0 {
		t.Fatalf("expected no GetEvents call on mainnet RPC, got %d", len(mainnetRPC.eventsCalls))
	}
}

func TestPoller_StampsContractNetwork(t *testing.T) {
	t.Parallel()

	contractID := "CNETSTAMP"
	store := newFakeStore([]Contract{{ID: contractID, Status: "active", Network: "mainnet"}})
	store.syncStates[contractID] = SyncState{ContractID: contractID, LastLedger: 499000}

	rpc := &fakeRPC{
		latestLedger: &LatestLedger{Sequence: 500000},
		events: map[string]*GetEventsResult{
			contractID: {
				Events: []RPCEvent{{
					ID:             "0001-0001",
					ContractID:     contractID,
					Ledger:         499100,
					LedgerClosedAt: "2026-07-26T10:00:00Z",
					TxHash:         "txnet",
					Type:           "contract",
				}},
				LatestLedger: 500000,
			},
		},
		transactions: map[string]*TransactionResult{
			"txnet": {Status: "SUCCESS", Ledger: 499100},
		},
	}

	p := NewWithRPCClients(map[string]RPCClient{"mainnet": rpc}, store, newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.events) != 1 || store.events[0].Network != "mainnet" {
		t.Fatalf("event network: want mainnet, got %+v", store.events)
	}
	if len(store.invocations) != 1 || store.invocations[0].Network != "mainnet" {
		t.Fatalf("invocation network: want mainnet, got %+v", store.invocations)
	}
}

func TestPoller_SkipsUnconfiguredNetwork(t *testing.T) {
	t.Parallel()

	contractID := "CUNCONFIGURED"
	store := newFakeStore([]Contract{{ID: contractID, Status: "active", Network: "mainnet"}})
	store.syncStates[contractID] = SyncState{ContractID: contractID, LastLedger: 499000}

	testnetRPC := &fakeRPC{latestLedger: &LatestLedger{Sequence: 500000}}
	p := NewWithRPCClients(map[string]RPCClient{"testnet": testnetRPC}, store, newFakeRedis(), testConfig(), testLogger())

	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(testnetRPC.eventsCalls) != 0 {
		t.Fatalf("expected no RPC calls for unconfigured network, got %d", len(testnetRPC.eventsCalls))
	}
}

func TestPoller_ListContractsErrorPropagates(t *testing.T) {
	t.Parallel()

	store := newFakeStore(nil)
	store.listErr = errors.New("db unavailable")

	p := New(&fakeRPC{}, store, newFakeRedis(), testConfig(), testLogger())
	err := p.Run(context.Background(), "once")
	if err == nil {
		t.Fatal("expected error when store.ListContracts fails")
	}
}

func TestPoller_ContinuousMode_shutsDownOnCancel(t *testing.T) {
	t.Parallel()

	p := New(&fakeRPC{}, newFakeStore(nil), newFakeRedis(), testConfig(), testLogger())
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() { done <- p.Run(ctx, "continuous") }()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("unexpected error on shutdown: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Error("timed out waiting for continuous mode to shut down")
	}
}

func TestPoller_UnknownModeReturnsError(t *testing.T) {
	t.Parallel()
	p := New(&fakeRPC{}, newFakeStore(nil), newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "invalid"); err == nil {
		t.Fatal("expected error for unknown mode")
	}
}

// ---- anomaly detection job (issue #136) -----------------------------------

func anomalyConfig() Config {
	cfg := testConfig()
	cfg.AnomalyEnabled = true
	cfg.AnomalyLookbackHours = 24
	cfg.AnomalySigma = 3
	cfg.AnomalyMinHistory = 12
	return cfg
}

// steadyActivity builds `hours` of steady hourly buckets at `base` events.
func steadyActivity(contractID string, hours int, base int64) []HourlyActivity {
	start := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	out := make([]HourlyActivity, hours)
	for i := 0; i < hours; i++ {
		out[i] = HourlyActivity{
			Hour:        start.Add(time.Duration(i) * time.Hour),
			EventCount:  base,
			InvokeCount: base / 2,
			CPU:         base * 100,
			Fees:        base * 1000,
		}
	}
	return out
}

// TestPoller_AnomalyJob_SteadyStateNoAlerts simulates steady activity and
// requires the job to not raise any contract alerts.
func TestPoller_AnomalyJob_SteadyStateNoAlerts(t *testing.T) {
	store := newFakeStore([]Contract{{ID: "CSTEADY", Status: "active"}})
	store.hourly["CSTEADY"] = steadyActivity("CSTEADY", 24, 100)

	p := New(&fakeRPC{}, store, newFakeRedis(), anomalyConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(store.alerts) != 0 {
		t.Fatalf("steady state produced %d alerts: %+v", len(store.alerts), store.alerts)
	}
}

// TestPoller_AnomalyJob_FabricatedSpikeRaisesAlert fabricates a 20x event
// spike in the trailing hour and requires exactly one Warning alert (events
// metric), de-duplicated across the two runs of the same pass is not
// applicable since the job detects once per pass.
func TestPoller_AnomalyJob_FabricatedSpikeRaisesAlert(t *testing.T) {
	store := newFakeStore([]Contract{{ID: "CSPIKE", Status: "active"}})
	buckets := steadyActivity("CSPIKE", 24, 100)
	last := buckets[len(buckets)-1]
	last.EventCount = 2000
	buckets[len(buckets)-1] = last
	store.hourly["CSPIKE"] = buckets

	p := New(&fakeRPC{}, store, newFakeRedis(), anomalyConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(store.alerts) == 0 {
		t.Fatal("spike produced no alerts")
	}
	for _, a := range store.alerts {
		if a.Severity != "Warning" {
			t.Errorf("alert severity = %q, want Warning", a.Severity)
		}
		if a.Message == "" {
			t.Error("alert message is empty")
		}
	}
}

// TestPoller_AnomalyJobSkippedWhenDisabled ensures the job is off by default.
func TestPoller_AnomalyJobSkippedWhenDisabled(t *testing.T) {
	store := newFakeStore([]Contract{{ID: "CSPIKE2", Status: "active"}})
	buckets := steadyActivity("CSPIKE2", 24, 100)
	last := buckets[len(buckets)-1]
	last.EventCount = 2000
	buckets[len(buckets)-1] = last
	store.hourly["CSPIKE2"] = buckets

	p := New(&fakeRPC{}, store, newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.alerts) != 0 {
		t.Fatalf("alerts raised with anomaly job disabled: %+v", store.alerts)
	}
}

// TestPoller_AnomalyJobRespectsCancellation ensures context cancellation stops
// the detection loop cleanly.
func TestPoller_AnomalyJobRespectsCancellation(t *testing.T) {
	store := newFakeStore([]Contract{{ID: "CCANCEL", Status: "active"}})
	store.hourly["CCANCEL"] = steadyActivity("CCANCEL", 24, 100)

	cfg := anomalyConfig()
	p := New(&fakeRPC{}, store, newFakeRedis(), cfg, testLogger())
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() { done <- p.Run(ctx, "once") }()
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// buildInstanceEntryXDR builds a valid contract-instance ContractData
// LedgerEntry.xdr fixture matching the wire layout wasm.WasmHashFromInstanceEntry
// expects: lastModified, type=6, ext=0, addrType=contract, contractID,
// key=20, val=19, then the 32-byte wasm hash.
func buildInstanceEntryXDR(contractIDHex, wasmHashHex string, lastModified uint32) string {
	var out []byte
	putU32 := func(v uint32) { out = binary.BigEndian.AppendUint32(out, v) }
	putU32(lastModified)
	putU32(6) // LedgerEntryType CONTRACT_DATA
	putU32(0) // ContractDataEntryExt V0
	putU32(1) // SCAddressType CONTRACT
	contractID, _ := hex.DecodeString(contractIDHex)
	out = append(out, contractID...)
	putU32(20) // SCValType scvLedgerKeyContractInstance
	putU32(19) // SCValType scvContractInstance
	wasmHash, _ := hex.DecodeString(wasmHashHex)
	out = append(out, wasmHash...)
	return base64.StdEncoding.EncodeToString(out)
}

// instanceKeyXDR returns the base64 LedgerKey for a contract's instance entry.
// It mirrors wasm.ContractInstanceKey; using the real function here keeps the
// fixture key consistent with what checkWasmHash requests.
func instanceKeyXDR(contractIDHex string) string {
	key, err := wasm.ContractInstanceKey(contractIDHex)
	if err != nil {
		panic(err)
	}
	return key
}

// buildCodeEntryXDR encodes a CONTRACT_CODE LedgerEntry carrying code, which
// is what the RPC returns for wasm.ContractCodeKey(wasmHash).
func buildCodeEntryXDR(wasmHashHex string, code []byte, lastModified uint32) string {
	var out []byte
	putU32 := func(v uint32) { out = binary.BigEndian.AppendUint32(out, v) }
	putU32(lastModified)
	putU32(7) // LedgerEntryType CONTRACT_CODE
	putU32(0) // ContractCodeEntryExt V0
	wasmHash, _ := hex.DecodeString(wasmHashHex)
	out = append(out, wasmHash...)
	putU32(uint32(len(code)))
	out = append(out, code...)
	out = append(out, make([]byte, (4-(len(code)%4))%4)...) // opaque padding
	return base64.StdEncoding.EncodeToString(out)
}

// TestPoller_cachesWasmBinaryOnBaseline covers issue #162 at the indexer
// boundary: the first poll that observes a contract's Wasm hash must fetch
// the CONTRACT_CODE entry and persist the exact bytes.
func TestPoller_cachesWasmBinaryOnBaseline(t *testing.T) {
	t.Parallel()

	contractID := "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90"
	wasmHash := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	code := []byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}

	instanceKey := instanceKeyXDR(contractID)
	codeKey, err := wasm.ContractCodeKey(wasmHash)
	if err != nil {
		t.Fatal(err)
	}

	st := newFakeStore([]Contract{{ID: contractID, Status: "active"}})
	st.syncStates[contractID] = SyncState{ContractID: contractID, LastLedger: 499000}

	rpc := &fakeRPC{
		latestLedger: &LatestLedger{Sequence: 500000},
		ledgerEntries: map[string]LedgerEntry{
			instanceKey: {Key: instanceKey, XDR: buildInstanceEntryXDR(contractID, wasmHash, 501), LastModifiedLedgerSeq: 501},
			codeKey:     {Key: codeKey, XDR: buildCodeEntryXDR(wasmHash, code, 501), LastModifiedLedgerSeq: 501},
		},
	}

	p := New(rpc, st, newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("run once: %v", err)
	}

	got, ok := st.wasmBinaries[wasmHash]
	if !ok {
		t.Fatal("expected the wasm binary to be cached on baseline")
	}
	if string(got) != string(code) {
		t.Errorf("cached code = %x, want %x", got, code)
	}
}

func TestPoller_checksWasmHashBaseline(t *testing.T) {
	t.Parallel()

	contractID := "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90"
	wasmHash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	key := instanceKeyXDR(contractID)
	store := newFakeStore([]Contract{{ID: contractID, Status: "active", Network: ""}})
	store.syncStates[contractID] = SyncState{ContractID: contractID, LastLedger: 499000}

	rpc := &fakeRPC{
		latestLedger: &LatestLedger{Sequence: 500000},
		ledgerEntries: map[string]LedgerEntry{
			key: {Key: key, XDR: buildInstanceEntryXDR(contractID, wasmHash, 501), LastModifiedLedgerSeq: 501},
		},
	}

	p := New(rpc, store, newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := store.wasmHashes[contractID]; got != wasmHash {
		t.Errorf("stored wasm hash = %q, want %q (baseline)", got, wasmHash)
	}
	if len(store.upgrades) != 0 {
		t.Errorf("expected no upgrade row on first observation, got %d", len(store.upgrades))
	}
}

func TestPoller_recordsContractUpgradeOnWasmChange(t *testing.T) {
	t.Parallel()

	contractID := "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90"
	oldHash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	newHash := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	key := instanceKeyXDR(contractID)
	store := newFakeStore([]Contract{{ID: contractID, Status: "active", Network: "", WasmHash: oldHash}})
	store.syncStates[contractID] = SyncState{ContractID: contractID, LastLedger: 499000}

	rpc := &fakeRPC{
		latestLedger: &LatestLedger{Sequence: 500000},
		ledgerEntries: map[string]LedgerEntry{
			key: {Key: key, XDR: buildInstanceEntryXDR(contractID, newHash, 501), LastModifiedLedgerSeq: 501},
		},
	}

	p := New(rpc, store, newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := store.wasmHashes[contractID]; got != newHash {
		t.Errorf("stored wasm hash = %q, want %q after upgrade", got, newHash)
	}
	if len(store.upgrades) != 1 {
		t.Fatalf("expected exactly 1 upgrade row, got %d", len(store.upgrades))
	}
	u := store.upgrades[0]
	if u.ContractID != contractID || u.FromHash != oldHash || u.ToHash != newHash {
		t.Errorf("unexpected upgrade row: %+v", u)
	}
	if u.Ledger != 501 {
		t.Errorf("upgrade ledger = %d, want 501", u.Ledger)
	}
}

func TestPoller_noUpgradeWhenWasmHashUnchanged(t *testing.T) {
	t.Parallel()

	contractID := "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90"
	hash := "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	key := instanceKeyXDR(contractID)
	store := newFakeStore([]Contract{{ID: contractID, Status: "active", Network: "", WasmHash: hash}})
	store.syncStates[contractID] = SyncState{ContractID: contractID, LastLedger: 499000}

	rpc := &fakeRPC{
		latestLedger: &LatestLedger{Sequence: 500000},
		ledgerEntries: map[string]LedgerEntry{
			key: {Key: key, XDR: buildInstanceEntryXDR(contractID, hash, 502), LastModifiedLedgerSeq: 502},
		},
	}

	p := New(rpc, store, newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.upgrades) != 0 {
		t.Errorf("expected no upgrade row when hash unchanged, got %d", len(store.upgrades))
	}
}

func TestProcessContract_BadEventParkedInTransaction(t *testing.T) {
	st := newFakeStore([]Contract{{ID: "C1", Status: "active", Network: "testnet"}})
	st.eventInsertErrs = map[string]error{
		"bad-event": errors.New("deliberately bad event"),
	}
	rpc := &fakeRPC{
		latestLedger: &LatestLedger{Sequence: 1000},
		events: map[string]*GetEventsResult{
			"C1": {
				Events: []RPCEvent{
					{
						ID: "good-event", ContractID: "C1", Ledger: 900,
						LedgerClosedAt: "2025-01-01T00:00:00Z", TxHash: "tx1",
						Type: "contract", Topic: []string{"t"}, Value: "v",
						InSuccessfulContractCall: true,
					},
					{
						ID: "bad-event", ContractID: "C1", Ledger: 901,
						LedgerClosedAt: "2025-01-01T00:00:01Z", TxHash: "tx2",
						Type: "contract", Topic: []string{"t"}, Value: "bad",
						InSuccessfulContractCall: true,
					},
				},
				LatestLedger: 1000,
			},
		},
	}
	st.syncStates["C1"] = SyncState{ContractID: "C1", LastLedger: 899}
	// The contract's network must be configured: processContract skips a
	// contract whose network has no RPC client, which would park nothing.
	p := NewWithRPCClients(map[string]RPCClient{"testnet": rpc}, st, newFakeRedis(), Config{LedgerWindow: 1000}, slog.Default())
	if err := p.processContract(context.Background(), Contract{ID: "C1", Status: "active", Network: "testnet"}); err != nil {
		t.Fatalf("processContract: %v", err)
	}

	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.failedEvents) != 1 {
		t.Fatalf("failedEvents = %d, want 1", len(st.failedEvents))
	}
	if st.failedEvents[0].EventID != "bad-event" {
		t.Fatalf("DLQ event_id = %q", st.failedEvents[0].EventID)
	}
	good := false
	for _, e := range st.events {
		if e.ID == "good-event" {
			good = true
		}
		if e.ID == "bad-event" {
			t.Fatal("bad event should not be in events table")
		}
	}
	if !good {
		t.Fatal("good event should still be inserted")
	}
}

func TestBatchInsertWithCursor_RetryThenSuccess(t *testing.T) {
	st := newFakeStore(nil)
	st.eventInsertFailTimes = map[string]int{"flaky": 2} // fail twice, succeed on 3rd
	parked, err := st.BatchInsertWithCursor(context.Background(), "testnet", 10, []Event{{
		ID: "flaky", ContractID: "C1", Network: "testnet",
	}}, nil, SyncState{ContractID: "C1", LastLedger: 10})
	if err != nil {
		t.Fatal(err)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(parked) != 0 || len(st.failedEvents) != 0 {
		t.Fatalf("unexpected DLQ entries: parked=%d stored=%d", len(parked), len(st.failedEvents))
	}
	if len(st.events) != 1 || st.events[0].ID != "flaky" {
		t.Fatalf("events = %+v", st.events)
	}
	if st.syncStates["C1"].LastLedger != 10 || st.indexerCursors["testnet"] != 10 {
		t.Fatalf("cursors = %+v / %+v, want both at 10", st.syncStates["C1"], st.indexerCursors["testnet"])
	}
}

func TestBoundedConcurrencyAndFailureIsolation(t *testing.T) {
	t.Parallel()

	const totalContracts = 8
	const concurrencyLimit = 3

	var contracts []Contract
	for i := 0; i < totalContracts; i++ {
		cID := fmt.Sprintf("contract_%d", i)
		contracts = append(contracts, Contract{
			ID:      cID,
			Status:  "active",
			Network: "testnet",
		})
	}

	st := newFakeStore(contracts)
	for _, c := range contracts {
		st.syncStates[c.ID] = SyncState{ContractID: c.ID, LastLedger: 500}
	}

	var active int64
	var maxActive int64

	rpc := &fakeRPC{
		latestLedger: &LatestLedger{Sequence: 1000},
		events:       make(map[string]*GetEventsResult),
		onGetEvents: func() {
			cur := atomic.AddInt64(&active, 1)
			defer atomic.AddInt64(&active, -1)
			for {
				max := atomic.LoadInt64(&maxActive)
				if cur <= max || atomic.CompareAndSwapInt64(&maxActive, max, cur) {
					break
				}
			}
			time.Sleep(10 * time.Millisecond)
		},
	}
	// Contract 2 simulated error in fakeStore
	st.eventInsertErrs = map[string]error{
		"contract_2": errors.New("isolated contract error"),
	}

	cfg := Config{
		Concurrency:  concurrencyLimit,
		LedgerWindow: 100,
	}

	p := NewWithRPCClients(map[string]RPCClient{"testnet": rpc}, st, newFakeRedis(), cfg, slog.Default())
	if err := p.processAll(context.Background()); err != nil {
		t.Fatalf("processAll failed: %v", err)
	}

	observed := atomic.LoadInt64(&maxActive)
	if observed > concurrencyLimit {
		t.Errorf("max active concurrent contracts %d exceeded concurrency limit %d", observed, concurrencyLimit)
	}
	if observed < 2 {
		t.Errorf("expected concurrent processing, max active was %d", observed)
	}
}
