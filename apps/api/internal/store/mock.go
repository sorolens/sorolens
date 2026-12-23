package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"
)

// MockStore is an in-memory Store + QueryStore implementation for unit tests.
type MockStore struct {
	contracts             map[string]Contract
	events                []Event
	invocations           []Invocation
	callEdges             []CallEdge
	storageEntries        []StorageEntry
	syncStates            map[string]SyncState
	globalStats           GlobalStats
	globalStatsSet        bool
	monitored             map[string]MonitoredContract
	healthChecks          []HealthCheck
	alerts                []ContractAlert
	apiKeys               []APIKey
	reportSubs            []ReportSubscription
	contractUpgrades      []ContractUpgrade
	watchlist             map[string]map[string]bool
	alertSubscriptions    []AlertSubscription
	pushSubscriptions     []PushSubscription
	users                 map[string]User
	healthScores          map[string]ContractHealthScore
	healthScoreHistory    map[string]map[time.Time]HealthScoreSample
	failedEvents          map[int64]FailedEvent
	failedEventSeq        int64
	indexerCursors        map[string]uint32
	groups                map[string]Group
	groupContracts        map[string]map[string]bool
	contractVersions      map[string][]ContractVersion
	alertGroups           []AlertGroup
	labels                []Label
	contractTags          map[string]map[string]bool
	wasmBinaries          map[string]ContractWasm
	contractSpecs         map[string]ContractSpec
	contractEventSchemas  map[string]map[string]ContractEventSchema
	contractVerifications map[string]ContractVerification
	alertRules            []AlertRule
	contractNotes         map[string][]ContractNote
	watchedAccounts       map[string]WatchedAccount
	maintenanceWindows    map[int64]MaintenanceWindow
	maintenanceWindowSeq  int64
	// maintenanceMu guards maintenanceWindows and maintenanceWindowSeq.
	maintenanceMu       sync.Mutex
	contractTokens      map[string]TokenMetadata
	tokenTransfers      []TokenTransfer
	tokenHolderBalances map[string]*TokenHolder
	deliveries          []WebhookDelivery
	idempotencyKeys     map[string]IdempotencyRecord
	*MockExportJobStore
	escalationStore *MockEscalationPolicyStore
	ttlHistoryStore *MockTTLHistoryStore

	// auditMu guards auditEvents: the audit middleware writes asynchronously.
	auditMu      sync.Mutex
	auditEvents  []AuditEvent
	usageRecords []APIKeyUsageRecord

	// Error injection
	UpsertContractErr                 error
	GetContractErr                    error
	UntrackContractErr                error
	ListContractsErr                  error
	DeleteContractsErr                error
	SetContractLabelErr               error
	GetGlobalStatsErr                 error
	ListEventsErr                     error
	ListInvocationsErr                error
	GetInvocationErr                  error
	GetInvocationWithEventsErr        error
	GetCallEdgesErr                   error
	ListStorageErr                    error
	GetContractStatsErr               error
	GetContractInvocationStatsErr     error
	GetContractResourcePercentilesErr error
	RecentEventsErr                   error
	RecentInvocationsErr              error
	CreateAPIKeyErr                   error
	GetAPIKeyErr                      error
	UpsertUserErr                     error
	GetUserErr                        error
	ListUpgradesErr                   error
	GetHealthScoreErr                 error
	RecordContractVersionErr          error
	ListContractVersionsErr           error
	GetLatestContractVersionErr       error

	UpsertVerificationErr error
	GetVerificationErr    error

	UpsertContractSpecErr error
	GetContractSpecErr    error
	GetWasmErr            error

	InsertFailedEventErr error
	ListFailedEventsErr  error
	GetFailedEventErr    error
	DeleteFailedEventErr error

	CreateAlertRuleErr       error
	GetAlertRuleErr          error
	ListAlertRulesErr        error
	ContractMetricSamplesErr error

	InsertAuditErr error

	// parkedMu guards parkedTxs, the parked indexer transactions (issue #780).
	parkedMu  sync.Mutex
	parkedTxs []MockParkedTransaction
}

func (m *MockStore) UpsertLabel(_ context.Context, label Label) error {
	for i, existing := range m.labels {
		if existing.Label == label.Label && (label.Public || existing.WorkspaceID == label.WorkspaceID) {
			m.labels[i] = label
			return nil
		}
	}
	m.labels = append(m.labels, label)
	return nil
}

func (m *MockStore) ListLabels(_ context.Context, workspaceID, query string) ([]Label, error) {
	query = strings.ToLower(query)
	var out []Label
	for _, label := range m.labels {
		if !label.Public && label.WorkspaceID != workspaceID {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(label.Label), query) || strings.Contains(strings.ToLower(label.Value), query) {
			out = append(out, label)
		}
	}
	// The postgres query orders by label.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	if len(out) > 100 {
		out = out[:100]
	}
	return out, nil
}

func (m *MockStore) ResolveLabel(_ context.Context, workspaceID, query string) (Label, error) {
	// The postgres query gives workspace-scoped labels priority over public
	// ones with the same name.
	for _, label := range m.labels {
		if !label.Public && label.WorkspaceID == workspaceID && strings.EqualFold(label.Label, query) {
			return label, nil
		}
	}
	for _, label := range m.labels {
		if label.Public && strings.EqualFold(label.Label, query) {
			return label, nil
		}
	}
	return Label{}, ErrNotFound
}

// NewMockStore returns an initialized MockStore.
func NewMockStore() *MockStore {
	return &MockStore{
		contracts:             make(map[string]Contract),
		syncStates:            make(map[string]SyncState),
		monitored:             make(map[string]MonitoredContract),
		watchlist:             make(map[string]map[string]bool),
		alerts:                make([]ContractAlert, 0),
		alertSubscriptions:    make([]AlertSubscription, 0),
		users:                 make(map[string]User),
		indexerCursors:        make(map[string]uint32),
		groups:                make(map[string]Group),
		groupContracts:        make(map[string]map[string]bool),
		contractVersions:      make(map[string][]ContractVersion),
		contractTags:          make(map[string]map[string]bool),
		wasmBinaries:          make(map[string]ContractWasm),
		contractSpecs:         make(map[string]ContractSpec),
		contractVerifications: make(map[string]ContractVerification),
		failedEvents:          make(map[int64]FailedEvent),
		labels:                make([]Label, 0),
		watchedAccounts:       make(map[string]WatchedAccount),
		contractTokens:        make(map[string]TokenMetadata),
		deliveries:            make([]WebhookDelivery, 0),
		idempotencyKeys:       make(map[string]IdempotencyRecord),
		MockExportJobStore:    NewMockExportJobStore(),
		escalationStore:       newMockEscalationPolicyStore(),
		ttlHistoryStore:       newMockTTLHistoryStore(),
	}
}

// ---- store.Store ------------------------------------------------------------

func (m *MockStore) UpsertContract(_ context.Context, c Contract) error {
	if m.UpsertContractErr != nil {
		return m.UpsertContractErr
	}
	if c.AddedAt.IsZero() {
		c.AddedAt = time.Now()
	}
	m.contracts[c.ID] = c
	if c.Token != nil {
		m.contractTokens[c.ID] = *c.Token
	}
	return nil
}

func (m *MockStore) GetContract(_ context.Context, contractID string) (Contract, error) {
	if m.GetContractErr != nil {
		return Contract{}, m.GetContractErr
	}
	c, ok := m.contracts[contractID]
	if !ok {
		return Contract{}, ErrNotFound
	}
	c.Tags = m.tagsFor(contractID)
	if t, ok := m.contractTokens[contractID]; ok {
		c.Token = &t
	}
	return c, nil
}

func (m *MockStore) UntrackContract(_ context.Context, contractID string) error {
	if m.UntrackContractErr != nil {
		return m.UntrackContractErr
	}
	c, ok := m.contracts[contractID]
	if !ok {
		return ErrNotFound
	}
	c.Status = "paused"
	m.contracts[contractID] = c
	return nil
}

func (m *MockStore) ListContracts(_ context.Context, cursor string, limit int, f ContractFilters) ([]Contract, string, error) {
	if m.ListContractsErr != nil {
		return nil, "", m.ListContractsErr
	}
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	var out []Contract
	for _, c := range m.contracts {
		if cursor != "" && c.ID <= cursor {
			continue
		}
		if f.Network != "" && c.Network != f.Network {
			continue
		}
		if f.Status != "" && c.Status != f.Status {
			continue
		}
		if f.Tag != "" && !m.contractTags[c.ID][f.Tag] {
			continue
		}
		c.Tags = m.tagsFor(c.ID)
		if t, ok := m.contractTokens[c.ID]; ok {
			c.Token = &t
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		var cmp int
		switch f.Sort {
		case "label":
			cmp = strings.Compare(a.Label, b.Label)
		case "network":
			cmp = strings.Compare(a.Network, b.Network)
		case "status":
			cmp = strings.Compare(a.Status, b.Status)
		case "added_at":
			cmp = a.AddedAt.Compare(b.AddedAt)
		default:
			cmp = strings.Compare(a.ID, b.ID)
		}
		// The contract ID is the stable tie-breaker, mirroring the SQL.
		if cmp == 0 {
			cmp = strings.Compare(a.ID, b.ID)
		}
		if strings.EqualFold(f.SortDir, "desc") {
			return cmp > 0
		}
		return cmp < 0
	})
	var nextCursor string
	if len(out) > limit {
		nextCursor = out[limit-1].ID
		out = out[:limit]
	}
	return out, nextCursor, nil
}

// tagsFor returns the sorted tags for a contract, always non-nil.
func (m *MockStore) tagsFor(contractID string) []string {
	set := m.contractTags[contractID]
	out := make([]string, 0, len(set))
	for tag := range set {
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

// filterOut returns items with every element for which drop returns true
// removed, reusing the backing array.
func filterOut[T any](items []T, drop func(T) bool) []T {
	out := items[:0]
	for _, item := range items {
		if !drop(item) {
			out = append(out, item)
		}
	}
	return out
}

func (m *MockStore) DeleteContracts(_ context.Context, ids []string) (int64, error) {
	if m.DeleteContractsErr != nil {
		return 0, m.DeleteContractsErr
	}
	removed := make(map[string]bool, len(ids))
	var deleted int64
	for _, id := range ids {
		if _, ok := m.contracts[id]; !ok {
			continue
		}
		delete(m.contracts, id)
		removed[id] = true
		deleted++
	}
	if deleted == 0 {
		return 0, nil
	}
	// Mirror the postgres transaction: drop every row that referenced the
	// untracked contracts.
	m.events = filterOut(m.events, func(e Event) bool { return removed[e.ContractID] })
	m.invocations = filterOut(m.invocations, func(i Invocation) bool { return removed[i.ContractID] })
	m.storageEntries = filterOut(m.storageEntries, func(se StorageEntry) bool { return removed[se.ContractID] })
	m.contractUpgrades = filterOut(m.contractUpgrades, func(u ContractUpgrade) bool { return removed[u.ContractID] })
	for id := range removed {
		delete(m.syncStates, id)
		delete(m.healthScores, id)
		delete(m.healthScoreHistory, id)
		for _, items := range m.watchlist {
			delete(items, id)
		}
	}
	return deleted, nil
}

func (m *MockStore) SetContractLabel(_ context.Context, ids []string, label string) (int64, error) {
	if m.SetContractLabelErr != nil {
		return 0, m.SetContractLabelErr
	}
	var updated int64
	for _, id := range ids {
		c, ok := m.contracts[id]
		if !ok {
			continue
		}
		c.Label = label
		m.contracts[id] = c
		updated++
	}
	return updated, nil
}

func (m *MockStore) BatchInsertEvents(_ context.Context, events []Event) error {
	m.events = append(m.events, events...)
	return nil
}

func (m *MockStore) BatchInsertInvocations(_ context.Context, invocations []Invocation) error {
	m.invocations = append(m.invocations, invocations...)
	return nil
}

func (m *MockStore) BatchInsertCallEdges(_ context.Context, edges []CallEdge) error {
	m.callEdges = append(m.callEdges, edges...)
	return nil
}
func (m *MockStore) UpsertStorageEntries(_ context.Context, entries []StorageEntry) error {
	m.storageEntries = append(m.storageEntries, entries...)
	return nil
}

func (m *MockStore) GetSyncState(_ context.Context, contractID string) (SyncState, error) {
	ss, ok := m.syncStates[contractID]
	if !ok {
		return SyncState{ContractID: contractID}, nil
	}
	return ss, nil
}

func (m *MockStore) UpsertSyncState(_ context.Context, ss SyncState) error {
	m.syncStates[ss.ContractID] = ss
	return nil
}

func (m *MockStore) GetGlobalStats(_ context.Context) (GlobalStats, error) {
	if m.GetGlobalStatsErr != nil {
		return GlobalStats{}, m.GetGlobalStatsErr
	}
	if m.globalStatsSet {
		return m.globalStats, nil
	}
	// Derive counts from the in-memory rows so the mock mirrors the
	// postgres aggregate query instead of returning a bare stub.
	return GlobalStats{
		TrackedContracts:    int64(len(m.contracts)),
		TotalEvents:         int64(len(m.events)),
		TotalInvocations:    int64(len(m.invocations)),
		TotalStorageEntries: int64(len(m.storageEntries)),
	}, nil
}

// SetGlobalStats lets tests control what GetGlobalStats returns.
func (m *MockStore) SetGlobalStats(gs GlobalStats) {
	m.globalStats = gs
	m.globalStatsSet = true
}

func (m *MockStore) CreateNextMonthPartition(_ context.Context) error { return nil }

func (m *MockStore) CreateMonthlyPartitionIfNotExists(_ context.Context, _ int, _ int) error {
	return nil
}

func (m *MockStore) MaintainPartitions(_ context.Context, _ int) error { return nil }

func (m *MockStore) ArchiveOldEvents(_ context.Context, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		return 0, errors.New("retention days must be positive")
	}
	cutoff := time.Now().Add(-time.Duration(retentionDays) * 24 * time.Hour)
	var remaining []Event
	var moved int64
	for _, e := range m.events {
		if e.LedgerClosedAt.Before(cutoff) {
			moved++
		} else {
			remaining = append(remaining, e)
		}
	}
	m.events = remaining
	return moved, nil
}

func (m *MockStore) GetIndexerCursor(_ context.Context, network string) (uint32, error) {
	if m.indexerCursors == nil {
		return 0, nil
	}
	return m.indexerCursors[networkOrDefault(network)], nil
}

func (m *MockStore) SetIndexerCursor(_ context.Context, network string, ledger uint32) error {
	if m.indexerCursors == nil {
		m.indexerCursors = make(map[string]uint32)
	}
	key := networkOrDefault(network)
	if ledger > m.indexerCursors[key] {
		m.indexerCursors[key] = ledger
	}
	return nil
}

func (m *MockStore) BatchInsertWithCursor(ctx context.Context, network string, ledger uint32, events []Event, invocations []Invocation, callEdges []CallEdge, syncState SyncState) error {
	if err := m.BatchInsertEvents(ctx, events); err != nil {
		return err
	}
	if err := m.BatchInsertInvocations(ctx, invocations); err != nil {
		return err
	}
	if err := m.BatchInsertCallEdges(ctx, callEdges); err != nil {
		return err
	}
	if syncState.ContractID != "" {
		if err := m.UpsertSyncState(ctx, syncState); err != nil {
			return err
		}
	}
	return m.SetIndexerCursor(ctx, network, ledger)
}

// ---- store.QueryStore -------------------------------------------------------

func (m *MockStore) ListEvents(_ context.Context, contractID, cursor string, limit int, f EventFilters) ([]Event, string, error) {
	if m.ListEventsErr != nil {
		return nil, "", m.ListEventsErr
	}
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	var out []Event
	for _, e := range m.events {
		if e.ContractID != contractID {
			continue
		}
		if cursor != "" && e.ID <= cursor {
			continue
		}
		if !matchesEventFilters(e, f) {
			continue
		}
		if f.Topic != "" && !topicDecodedContains(e.TopicDecoded, f.Topic) {
			continue
		}
		out = append(out, e)
		if len(out) > limit {
			break
		}
	}
	var nextCursor string
	if len(out) > limit {
		nextCursor = out[limit-1].ID
		out = out[:limit]
	}
	return out, nextCursor, nil
}

// topicDecodedContains reports whether a decoded topic list contains the value
// encoded by a ?topic= filter. Comparison goes through JSON so an int in test
// data matches the float64 produced by decoding a numeric filter, mirroring the
// containment semantics of postgresStore.ListEvents.
func topicDecodedContains(topics []any, topic string) bool {
	want := topicFilterValue(topic)
	for _, t := range topics {
		if jsonValueEqual(t, want) {
			return true
		}
	}
	return false
}

func jsonValueEqual(a, b any) bool {
	ab, errA := json.Marshal(a)
	bb, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return false
	}
	return string(ab) == string(bb)
}

func (m *MockStore) StreamEventsCSV(_ context.Context, contractID string, f EventFilters, w io.Writer) (err error) {
	if m.ListEventsErr != nil {
		return m.ListEventsErr
	}
	csvWriter, err := newEventsCSVWriter(w)
	if err != nil {
		return err
	}
	defer flushEventsCSV(csvWriter, &err)

	// Copy before sorting: m.events is shared with every other reader, and the
	// export order must match the Postgres query's ORDER BY rather than the
	// order events happened to be inserted in.
	matched := make([]Event, 0, len(m.events))
	for _, e := range m.events {
		if e.ContractID == contractID && matchesEventFilters(e, f) {
			matched = append(matched, e)
		}
	}
	sort.SliceStable(matched, func(i, j int) bool { return lessEventOrder(matched[i], matched[j]) })

	var row []string
	for _, e := range matched {
		row = eventCSVRecord(e, eventJSON(e.TopicXDR), eventJSON(e.TopicDecoded), eventJSON(e.ValueDecoded))
		if err := csvWriter.Write(row); err != nil {
			return err
		}
	}
	// flushEventsCSV reports any buffered or flush-time write failure.
	return nil
}

func (m *MockStore) ListInvocations(_ context.Context, contractID, cursor string, limit int, f InvocationFilters) ([]Invocation, string, error) {
	if m.ListInvocationsErr != nil {
		return nil, "", m.ListInvocationsErr
	}
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	var out []Invocation
	for _, inv := range m.invocations {
		if inv.ContractID != contractID {
			continue
		}
		if cursor != "" && inv.TxHash <= cursor {
			continue
		}
		if f.Network != "" && inv.Network != f.Network {
			continue
		}
		if f.FunctionName != "" && inv.FunctionName != f.FunctionName {
			continue
		}
		if f.FailureCategory != "" && inv.FailureCategory != f.FailureCategory {
			continue
		}
		out = append(out, inv)
		if len(out) > limit {
			break
		}
	}
	var nextCursor string
	if len(out) > limit {
		nextCursor = out[limit-1].TxHash
		out = out[:limit]
	}
	return out, nextCursor, nil
}

// GetResourceTrend aggregates seeded invocations by UTC day for the trailing
// `days` days, including zero buckets.
func (m *MockStore) GetResourceTrend(_ context.Context, contractID string, days int) ([]ResourceTrendBucket, error) {
	if m.ListInvocationsErr != nil {
		return nil, m.ListInvocationsErr
	}
	if days <= 0 {
		days = 30
	}
	if days > 365 {
		days = 365
	}

	type acc struct {
		cpu, mem, fee float64
		count         int64
	}
	byDay := map[string]*acc{}
	for _, inv := range m.invocations {
		if inv.ContractID != contractID {
			continue
		}
		key := inv.LedgerClosedAt.UTC().Format("2006-01-02")
		a := byDay[key]
		if a == nil {
			a = &acc{}
			byDay[key] = a
		}
		a.cpu += float64(inv.CPUInsn)
		a.mem += float64(inv.MemByte)
		a.fee += float64(inv.ResourceFeeCharged)
		a.count++
	}

	today := time.Now().UTC().Truncate(24 * time.Hour)
	out := make([]ResourceTrendBucket, 0, days)
	for offset := days - 1; offset >= 0; offset-- {
		day := today.AddDate(0, 0, -offset)
		bucket := ResourceTrendBucket{Day: day}
		if a := byDay[day.Format("2006-01-02")]; a != nil && a.count > 0 {
			bucket.AvgCPUInsn = a.cpu / float64(a.count)
			bucket.AvgMemByte = a.mem / float64(a.count)
			bucket.AvgFee = a.fee / float64(a.count)
			bucket.Count = a.count
		}
		out = append(out, bucket)
	}
	return out, nil
}

// GetInvocation returns the invocation row for a transaction hash.
func (m *MockStore) GetInvocation(_ context.Context, txHash string) (Invocation, error) {
	if m.GetInvocationErr != nil {
		return Invocation{}, m.GetInvocationErr
	}
	for _, inv := range m.invocations {
		if inv.TxHash == txHash {
			return inv, nil
		}
	}
	return Invocation{}, ErrNotFound
}

// GetInvocationWithEvents returns the invocation for the given contract and tx hash,
// along with any associated events emitted by that transaction.
func (m *MockStore) GetInvocationWithEvents(_ context.Context, contractID, txHash string) (Invocation, []Event, error) {
	if m.GetInvocationWithEventsErr != nil {
		return Invocation{}, nil, m.GetInvocationWithEventsErr
	}
	var targetInv *Invocation
	for _, inv := range m.invocations {
		if inv.ContractID == contractID && strings.EqualFold(inv.TxHash, txHash) {
			targetInv = &inv
			break
		}
	}
	if targetInv == nil {
		return Invocation{}, nil, ErrNotFound
	}
	events := make([]Event, 0)
	for _, e := range m.events {
		if strings.EqualFold(e.TxHash, txHash) {
			events = append(events, e)
		}
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].Ledger != events[j].Ledger {
			return events[i].Ledger < events[j].Ledger
		}
		return events[i].ID < events[j].ID
	})
	return *targetInv, events, nil
}

// GetCallEdges returns the call graph edges of a transaction, ordered by span id
// so parents precede children.
func (m *MockStore) GetCallEdges(_ context.Context, txHash string) ([]CallEdge, error) {
	if m.GetCallEdgesErr != nil {
		return nil, m.GetCallEdgesErr
	}
	var out []CallEdge
	for _, e := range m.callEdges {
		if e.TxHash == txHash {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ChildSpanID < out[j].ChildSpanID })
	return out, nil
}

// AddCallEdge is a test helper that seeds a call graph edge directly.
func (m *MockStore) AddCallEdge(e CallEdge) {
	m.callEdges = append(m.callEdges, e)
}

func (m *MockStore) GetEventsByTxHash(_ context.Context, txHash string) ([]Event, error) {
	if m.ListEventsErr != nil {
		return nil, m.ListEventsErr
	}
	var out []Event
	for _, e := range m.events {
		if strings.EqualFold(e.TxHash, txHash) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Ledger != out[j].Ledger {
			return out[i].Ledger < out[j].Ledger
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (m *MockStore) GetLedgerSummary(_ context.Context, sequence uint32, network string) (LedgerSummary, error) {
	var invCount, failedCount int64
	var closedAt time.Time
	txHashes := map[string]struct{}{}
	for _, inv := range m.invocations {
		if inv.Ledger != sequence {
			continue
		}
		if network != "" && inv.Network != network {
			continue
		}
		txHashes[inv.TxHash] = struct{}{}
		invCount++
		if inv.Status == "FAILED" {
			failedCount++
		}
		if inv.LedgerClosedAt.After(closedAt) {
			closedAt = inv.LedgerClosedAt
		}
	}
	var eventCount int64
	contractEventCounts := map[string]int64{}
	for _, e := range m.events {
		if e.Ledger != sequence {
			continue
		}
		if network != "" && e.Network != network {
			continue
		}
		eventCount++
		contractEventCounts[e.ContractID]++
	}
	if int64(len(txHashes)) == 0 && eventCount == 0 {
		return LedgerSummary{}, ErrNotFound
	}
	sum := LedgerSummary{
		Sequence:        sequence,
		ClosedAt:        closedAt,
		TxCount:         int64(len(txHashes)),
		InvocationCount: invCount,
		FailedCount:     failedCount,
		EventCount:      eventCount,
		TopContracts:    []ContractActivitySummary{},
	}
	for cid, ec := range contractEventCounts {
		sum.TopContracts = append(sum.TopContracts, ContractActivitySummary{ContractID: cid, EventCount: ec})
	}
	sort.Slice(sum.TopContracts, func(i, j int) bool {
		return sum.TopContracts[i].EventCount > sum.TopContracts[j].EventCount
	})
	if len(sum.TopContracts) > 10 {
		sum.TopContracts = sum.TopContracts[:10]
	}
	return sum, nil
}

func (m *MockStore) ListAllInvocations(_ context.Context, cursorLedger uint32, cursorTxHash string, limit int, f InvocationFilters) ([]Invocation, uint32, string, error) {
	if m.ListInvocationsErr != nil {
		return nil, 0, "", m.ListInvocationsErr
	}
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	out := make([]Invocation, 0, len(m.invocations))
	for _, inv := range m.invocations {
		if f.ContractID != "" && inv.ContractID != f.ContractID {
			continue
		}
		if f.Network != "" && inv.Network != f.Network {
			continue
		}
		if f.Status != "" && inv.Status != f.Status {
			continue
		}
		if f.FunctionName != "" && inv.FunctionName != f.FunctionName {
			continue
		}
		if f.From != 0 && inv.Ledger < f.From {
			continue
		}
		if f.To != 0 && inv.Ledger > f.To {
			continue
		}
		if f.Since != nil && inv.LedgerClosedAt.Before(*f.Since) {
			continue
		}
		if f.Until != nil && inv.LedgerClosedAt.After(*f.Until) {
			continue
		}
		if f.FailureCategory != "" && inv.FailureCategory != f.FailureCategory {
			continue
		}
		out = append(out, inv)
	}

	// Mirror the postgres ordering: newest first, tx_hash as the tie-breaker.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Ledger != out[j].Ledger {
			return out[i].Ledger > out[j].Ledger
		}
		return out[i].TxHash > out[j].TxHash
	})

	if cursorLedger != 0 || cursorTxHash != "" {
		kept := out[:0]
		for _, inv := range out {
			if inv.Ledger < cursorLedger || (inv.Ledger == cursorLedger && inv.TxHash < cursorTxHash) {
				kept = append(kept, inv)
			}
		}
		out = kept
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

func (m *MockStore) ListStorageEntries(_ context.Context, contractID, cursor string, limit int, f StorageFilters) ([]StorageEntry, string, error) {
	if m.ListStorageErr != nil {
		return nil, "", m.ListStorageErr
	}
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	var out []StorageEntry
	for _, se := range m.storageEntries {
		if se.ContractID != contractID {
			continue
		}
		if cursor != "" && se.KeyXDR <= cursor {
			continue
		}
		if f.Network != "" && se.Network != f.Network {
			continue
		}
		if (f.Durability != "" && se.Durability != f.Durability) || (f.Status != "" && se.Status != f.Status) {
			continue
		}
		if f.ExpiringWithin != nil {
			current := int64(m.syncStates[contractID].LastLedger)
			if current == 0 || se.Status != "live" || se.LiveUntilLedger <= 0 || se.LiveUntilLedger < current || se.LiveUntilLedger > current+int64(*f.ExpiringWithin) {
				continue
			}
		}
		out = append(out, se)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].KeyXDR < out[j].KeyXDR })
	var nextCursor string
	if len(out) > limit {
		nextCursor = out[limit-1].KeyXDR
		out = out[:limit]
	}
	return out, nextCursor, nil
}

func (m *MockStore) GetContractInvocationStats(_ context.Context, contractID string) (ContractInvocationStats, error) {
	if m.GetContractInvocationStatsErr != nil {
		return ContractInvocationStats{}, m.GetContractInvocationStatsErr
	}

	now := time.Now()
	cutoffs := []time.Time{now.Add(-24 * time.Hour), now.Add(-7 * 24 * time.Hour), now.Add(-30 * 24 * time.Hour)}
	values := [3][]Invocation{}
	for _, inv := range m.invocations {
		if inv.ContractID != contractID || inv.LedgerClosedAt.Before(cutoffs[2]) || inv.LedgerClosedAt.After(now) {
			continue
		}
		for i, cutoff := range cutoffs {
			if !inv.LedgerClosedAt.Before(cutoff) {
				values[i] = append(values[i], inv)
			}
		}
	}
	return ContractInvocationStats{
		Last24Hours: invocationWindowStats(values[0]),
		Last7Days:   invocationWindowStats(values[1]),
		Last30Days:  invocationWindowStats(values[2]),
	}, nil
}

func invocationWindowStats(invocations []Invocation) InvocationWindowStats {
	stats := InvocationWindowStats{
		InvocationCount:    int64(len(invocations)),
		FailuresByCategory: NewFailureCounts(),
	}
	fees := make([]float64, 0, len(invocations))
	cpus := make([]float64, 0, len(invocations))
	inclFees := make([]float64, 0, len(invocations))
	resFees := make([]float64, 0, len(invocations))
	for _, inv := range invocations {
		if inv.Status != "SUCCESS" {
			stats.FailedInvocations++
		}
		if inv.FailureCategory != "" {
			AddFailureCount(stats.FailuresByCategory, inv.FailureCategory, 1)
		}
		fees = append(fees, float64(inv.ResourceFeeCharged))
		cpus = append(cpus, float64(inv.CPUInsn))
		stats.AvgFee += float64(inv.ResourceFeeCharged)
		stats.AvgCPU += float64(inv.CPUInsn)
		if inv.InclusionFee != nil {
			inclFees = append(inclFees, float64(*inv.InclusionFee))
			stats.AvgInclusionFee += float64(*inv.InclusionFee)
		}
		if inv.ResourceFee != nil {
			resFees = append(resFees, float64(*inv.ResourceFee))
			stats.AvgResourceFee += float64(*inv.ResourceFee)
		}
		if inv.FeeRefund != nil {
			stats.TotalFeeRefund += float64(*inv.FeeRefund)
		}
	}
	if stats.InvocationCount > 0 {
		stats.FailureRate = float64(stats.FailedInvocations) / float64(stats.InvocationCount)
		stats.AvgFee /= float64(stats.InvocationCount)
		stats.AvgCPU /= float64(stats.InvocationCount)
		stats.P95Fee = percentile95(fees)
		stats.P95CPU = percentile95(cpus)
	}
	if len(inclFees) > 0 {
		stats.AvgInclusionFee /= float64(len(inclFees))
		stats.P95InclusionFee = percentile95(inclFees)
	}
	if len(resFees) > 0 {
		stats.AvgResourceFee /= float64(len(resFees))
		stats.P95ResourceFee = percentile95(resFees)
	}
	return stats
}

func percentile95(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sort.Float64s(values)
	position := float64(len(values)-1) * 0.95
	lower := int(position)
	upper := lower + 1
	if upper >= len(values) {
		return values[lower]
	}
	fraction := position - float64(lower)
	return values[lower] + (values[upper]-values[lower])*fraction
}

func (m *MockStore) GetContractStats(_ context.Context, contractID, window string) (ContractStats, error) {
	if m.GetContractStatsErr != nil {
		return ContractStats{}, m.GetContractStatsErr
	}
	var cs ContractStats
	cs.WindowDuration = window
	if cs.WindowDuration == "" {
		cs.WindowDuration = "24h"
	}
	for _, e := range m.events {
		if e.ContractID == contractID {
			cs.EventCount++
			cs.WindowEventCount++
		}
	}
	for _, inv := range m.invocations {
		if inv.ContractID == contractID {
			cs.InvocationCount++
			cs.WindowInvocationCount++
		}
	}
	for _, se := range m.storageEntries {
		if se.ContractID == contractID {
			cs.StorageCount++
		}
	}
	return cs, nil
}

// DailyAggregates aggregates the in-memory events/invocations into per-day
// buckets (midnight UTC). Mirrors the postgres generate_series behaviour:
// every day in the window appears, empty days as zeroes.
func (m *MockStore) DailyAggregates(_ context.Context, contractID string, days int) ([]DailyAggregate, error) {
	if days <= 0 {
		days = 90
	}
	now := time.Now().UTC()
	start := now.AddDate(0, 0, -days)
	dayOf := func(t time.Time) time.Time {
		y, mo, d := t.UTC().Date()
		return time.Date(y, mo, d, 0, 0, 0, 0, time.UTC)
	}

	feeByDay := map[time.Time]float64{}
	invByDay := map[time.Time]float64{}
	for _, inv := range m.invocations {
		if inv.ContractID != contractID || inv.LedgerClosedAt.Before(start) {
			continue
		}
		feeByDay[dayOf(inv.LedgerClosedAt)] += float64(inv.ResourceFeeCharged)
		invByDay[dayOf(inv.LedgerClosedAt)]++
	}

	evByDay := map[time.Time]float64{}
	for _, e := range m.events {
		if e.ContractID != contractID || e.LedgerClosedAt.Before(start) {
			continue
		}
		evByDay[dayOf(e.LedgerClosedAt)]++
	}

	var out []DailyAggregate
	for i := days - 1; i >= 0; i-- {
		d := dayOf(now.AddDate(0, 0, -i))
		out = append(out, DailyAggregate{
			Day:         d,
			Fee:         feeByDay[d],
			Invocations: invByDay[d],
			Events:      evByDay[d],
		})
	}
	return out, nil
}

// RecentHourlyActivity returns hourly buckets (oldest first) for the most
// recent `hours` hours, mirroring the postgres query with zero-fill.
func (m *MockStore) RecentHourlyActivity(_ context.Context, contractID string, hours int) ([]HourlyActivity, error) {
	if hours <= 0 {
		hours = 24
	}
	now := time.Now().UTC()
	start := now.Add(-time.Duration(hours) * time.Hour)
	hourOf := func(t time.Time) time.Time {
		y, mo, d := t.UTC().Date()
		return time.Date(y, mo, d, t.Hour(), 0, 0, 0, time.UTC)
	}

	evByHour := map[time.Time]int64{}
	for _, e := range m.events {
		if e.ContractID != contractID || e.LedgerClosedAt.Before(start) {
			continue
		}
		evByHour[hourOf(e.LedgerClosedAt)]++
	}

	invByHour := map[time.Time]int64{}
	cpuByHour := map[time.Time]int64{}
	feeByHour := map[time.Time]int64{}
	for _, inv := range m.invocations {
		if inv.ContractID != contractID || inv.LedgerClosedAt.Before(start) {
			continue
		}
		h := hourOf(inv.LedgerClosedAt)
		invByHour[h]++
		cpuByHour[h] += inv.CPUInsn
		feeByHour[h] += inv.ResourceFeeCharged
	}

	var out []HourlyActivity
	for i := hours - 1; i >= 0; i-- {
		h := hourOf(now.Add(-time.Duration(i) * time.Hour))
		out = append(out, HourlyActivity{
			Hour:        h,
			EventCount:  evByHour[h],
			InvokeCount: invByHour[h],
			CPU:         cpuByHour[h],
			Fees:        feeByHour[h],
		})
	}
	return out, nil
}

func (m *MockStore) RecentEvents(_ context.Context, contractID string, limit int) ([]Event, error) {
	if m.RecentEventsErr != nil {
		return nil, m.RecentEventsErr
	}
	if limit <= 0 {
		limit = 20
	}
	var out []Event
	for i := len(m.events) - 1; i >= 0 && len(out) < limit; i-- {
		if m.events[i].ContractID == contractID {
			out = append(out, m.events[i])
		}
	}
	return out, nil
}

// RecentInvocations returns the newest invocations for a contract, mirroring
// the postgres query's ledger/tx-hash descending order.
func (m *MockStore) RecentInvocations(_ context.Context, contractID string, limit int) ([]Invocation, error) {
	if m.RecentInvocationsErr != nil {
		return nil, m.RecentInvocationsErr
	}
	if limit <= 0 {
		limit = 20
	}
	var out []Invocation
	for i := len(m.invocations) - 1; i >= 0 && len(out) < limit; i-- {
		if m.invocations[i].ContractID == contractID {
			out = append(out, m.invocations[i])
		}
	}
	return out, nil
}

// ---- store.QueryStore snapshot helpers --------------------------------------

// ContractFirstLedger returns the earliest ledger with indexed data for the
// contract, or 0 when there is none.
func (m *MockStore) ContractFirstLedger(_ context.Context, contractID string) (uint32, error) {
	var first uint32
	set := false
	for _, e := range m.events {
		if e.ContractID != contractID {
			continue
		}
		if !set || e.Ledger < first {
			first = e.Ledger
			set = true
		}
	}
	for _, inv := range m.invocations {
		if inv.ContractID != contractID {
			continue
		}
		if !set || inv.Ledger < first {
			first = inv.Ledger
			set = true
		}
	}
	return first, nil
}

// GetStorageSnapshot returns, per key, the version that was live at ledger.
// Because storageEntries is append-only in the mock, historical versions are
// preserved exactly as the indexer would have written them.
func (m *MockStore) GetStorageSnapshot(_ context.Context, contractID string, ledger uint32) ([]StorageEntry, error) {
	best := make(map[string]StorageEntry)
	for _, se := range m.storageEntries {
		if se.ContractID != contractID {
			continue
		}
		// Not written yet at this ledger.
		if se.LastModifiedLedger > int64(ledger) {
			continue
		}
		// TTL had already expired at this ledger.
		if se.LiveUntilLedger > 0 && se.LiveUntilLedger < int64(ledger) {
			continue
		}
		prev, ok := best[se.KeyXDR]
		if !ok || se.LastModifiedLedger >= prev.LastModifiedLedger {
			best[se.KeyXDR] = se
		}
	}
	out := make([]StorageEntry, 0, len(best))
	for _, se := range best {
		out = append(out, se)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].KeyXDR < out[j].KeyXDR })
	return out, nil
}

// LastEventAtOrBefore returns the most recent event with ledger <= ledger.
func (m *MockStore) LastEventAtOrBefore(_ context.Context, contractID string, ledger uint32) (Event, error) {
	var latest Event
	found := false
	for _, e := range m.events {
		if e.ContractID != contractID || e.Ledger > ledger {
			continue
		}
		if !found || e.Ledger >= latest.Ledger {
			latest = e
			found = true
		}
	}
	if !found {
		return Event{}, ErrNotFound
	}
	return latest, nil
}

// ---- store.APIKeyStore ------------------------------------------------------

// AddAPIKey is a test helper that seeds an API key directly.
func (m *MockStore) AddAPIKey(k APIKey) {
	m.apiKeys = append(m.apiKeys, k)
}

func (m *MockStore) CreateAPIKey(_ context.Context, k APIKey) error {
	if m.CreateAPIKeyErr != nil {
		return m.CreateAPIKeyErr
	}
	for _, scope := range k.Scopes {
		if !ValidScopes[scope] {
			return ErrInvalidScope
		}
	}
	m.apiKeys = append(m.apiKeys, k)
	return nil
}

func (m *MockStore) GetAPIKeyByHash(_ context.Context, hash string) (APIKey, error) {
	if m.GetAPIKeyErr != nil {
		return APIKey{}, m.GetAPIKeyErr
	}
	for _, k := range m.apiKeys {
		if k.KeyHash == hash && !k.Revoked() && !k.Expired(time.Now()) {
			return k, nil
		}
	}
	return APIKey{}, ErrNotFound
}

func (m *MockStore) GetAPIKey(_ context.Context, id string) (APIKey, error) {
	if m.GetAPIKeyErr != nil {
		return APIKey{}, m.GetAPIKeyErr
	}
	for _, k := range m.apiKeys {
		if k.ID == id {
			return k, nil
		}
	}
	return APIKey{}, ErrNotFound
}

func (m *MockStore) RotateAPIKey(_ context.Context, id, newHash, newPrefix string) error {
	for i := range m.apiKeys {
		if m.apiKeys[i].ID == id && !m.apiKeys[i].Revoked() {
			now := time.Now().UTC()
			m.apiKeys[i].KeyHash = newHash
			m.apiKeys[i].KeyPrefix = newPrefix
			m.apiKeys[i].RotatedAt = &now
			return nil
		}
	}
	return ErrNotFound
}

func (m *MockStore) ListAPIKeys(_ context.Context, cursor string, limit int) ([]APIKey, string, error) {
	// Same page-size bounds as the postgres implementation.
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var out []APIKey
	for _, k := range m.apiKeys {
		if cursor != "" && k.ID <= cursor {
			continue
		}
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	var next string
	if len(out) > limit {
		next = out[limit-1].ID
		out = out[:limit]
	}
	return out, next, nil
}

func (m *MockStore) RevokeAPIKey(_ context.Context, id string) error {
	for i := range m.apiKeys {
		// A key that is already revoked is no longer found, matching the
		// postgres UPDATE ... WHERE revoked_at IS NULL.
		if m.apiKeys[i].ID == id && !m.apiKeys[i].Revoked() {
			now := time.Now().UTC()
			m.apiKeys[i].RevokedAt = &now
			return nil
		}
	}
	return ErrNotFound
}

func (m *MockStore) TouchAPIKey(_ context.Context, id string) error {
	for i := range m.apiKeys {
		if m.apiKeys[i].ID == id {
			now := time.Now().UTC()
			m.apiKeys[i].LastUsedAt = &now
			return nil
		}
	}
	return nil
}

// ---- store.ReportSubscriptionStore ------------------------------------------

// AddReportSubscription is a test helper that seeds a subscription directly.
func (m *MockStore) AddReportSubscription(s ReportSubscription) {
	m.reportSubs = append(m.reportSubs, s)
}

func (m *MockStore) CreateReportSubscription(_ context.Context, s ReportSubscription) error {
	m.reportSubs = append(m.reportSubs, s)
	return nil
}

func (m *MockStore) ListReportSubscriptions(_ context.Context, email string) ([]ReportSubscription, error) {
	var out []ReportSubscription
	for _, s := range m.reportSubs {
		if s.Email == email && s.Active() {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *MockStore) GetReportSubscription(_ context.Context, id string) (ReportSubscription, error) {
	for _, s := range m.reportSubs {
		if s.ID == id {
			return s, nil
		}
	}
	return ReportSubscription{}, ErrNotFound
}

func (m *MockStore) DeleteReportSubscription(_ context.Context, id string) error {
	for i := range m.reportSubs {
		if m.reportSubs[i].ID == id && m.reportSubs[i].Active() {
			now := time.Now().UTC()
			m.reportSubs[i].UnsubscribedAt = &now
			return nil
		}
	}
	return ErrNotFound
}

func (m *MockStore) ListDueReportSubscriptions(_ context.Context, frequency string, weekday int) ([]ReportSubscription, error) {
	var out []ReportSubscription
	for _, s := range m.reportSubs {
		if !s.Active() || s.Frequency != frequency {
			continue
		}
		if frequency == ReportDaily || s.DayOfWeek == weekday {
			out = append(out, s)
		}
	}
	return out, nil
}

// ---- store.AlertSubscriptionStore -------------------------------------------

func (m *MockStore) Create(_ context.Context, s AlertSubscription) error {
	s.ChannelType = channelOrDefault(s.ChannelType)
	m.alertSubscriptions = append(m.alertSubscriptions, s)
	return nil
}

func (m *MockStore) ListByContract(_ context.Context, contractID string) ([]AlertSubscription, error) {
	out := make([]AlertSubscription, 0)
	for _, s := range m.alertSubscriptions {
		if s.ContractID == contractID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *MockStore) Delete(_ context.Context, id string) error {
	filtered := make([]AlertSubscription, 0, len(m.alertSubscriptions))
	for _, s := range m.alertSubscriptions {
		if s.ID != id {
			filtered = append(filtered, s)
		}
	}
	if len(filtered) == len(m.alertSubscriptions) {
		return ErrNotFound
	}
	m.alertSubscriptions = filtered
	return nil
}

func (m *MockStore) GetSubscription(_ context.Context, id string) (AlertSubscription, error) {
	for _, s := range m.alertSubscriptions {
		if s.ID == id {
			return s, nil
		}
	}
	return AlertSubscription{}, ErrNotFound
}

func (m *MockStore) RotateSigningSecret(_ context.Context, id, secret, hash string, rotatedAt time.Time) error {
	for i := range m.alertSubscriptions {
		if m.alertSubscriptions[i].ID == id {
			m.alertSubscriptions[i].SigningSecret = secret
			m.alertSubscriptions[i].SigningSecretHash = hash
			m.alertSubscriptions[i].SigningSecretRotatedAt = &rotatedAt
			m.alertSubscriptions[i].UpdatedAt = rotatedAt
			return nil
		}
	}
	return ErrNotFound
}
func (m *MockStore) ListAll(_ context.Context) ([]AlertSubscription, error) {
	out := make([]AlertSubscription, len(m.alertSubscriptions))
	copy(out, m.alertSubscriptions)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// ---- store.ContractTagStore -------------------------------------------------

func (m *MockStore) AddContractTag(_ context.Context, contractID, tag string) error {
	if m.contractTags[contractID] == nil {
		m.contractTags[contractID] = make(map[string]bool)
	}
	m.contractTags[contractID][tag] = true
	return nil
}

func (m *MockStore) RemoveContractTag(_ context.Context, contractID, tag string) error {
	if m.contractTags[contractID] != nil {
		delete(m.contractTags[contractID], tag)
	}
	return nil
}

func (m *MockStore) ListContractTags(_ context.Context, contractID string) ([]string, error) {
	return m.tagsFor(contractID), nil
}

// ---- store.WatchlistStore ---------------------------------------------------

func (m *MockStore) AddToWatchlist(_ context.Context, userID, contractID string) error {
	if m.watchlist[userID] == nil {
		m.watchlist[userID] = make(map[string]bool)
	}
	m.watchlist[userID][contractID] = true
	return nil
}

func (m *MockStore) RemoveFromWatchlist(_ context.Context, userID, contractID string) error {
	if m.watchlist[userID] != nil {
		delete(m.watchlist[userID], contractID)
	}
	return nil
}

func (m *MockStore) ListWatchlist(_ context.Context, userID string) ([]string, error) {
	items := m.watchlist[userID]
	out := make([]string, 0, len(items))
	for contractID := range items {
		out = append(out, contractID)
	}
	sort.Strings(out)
	return out, nil
}

func (m *MockStore) IsInWatchlist(_ context.Context, userID, contractID string) (bool, error) {
	return m.watchlist[userID][contractID], nil
}

// ---- store.UserStore --------------------------------------------------------

// AddUser is a test helper that seeds a user directly.
func (m *MockStore) AddUser(u User) {
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now()
	}
	if u.Role == "" {
		u.Role = RoleViewer
	}
	m.users[u.ID] = u
}

func (m *MockStore) UpsertUser(_ context.Context, u User) error {
	if m.UpsertUserErr != nil {
		return m.UpsertUserErr
	}
	existing, ok := m.users[u.ID]
	if !ok {
		if u.Role == "" {
			u.Role = RoleViewer
		}
		if u.CreatedAt.IsZero() {
			u.CreatedAt = time.Now()
		}
		m.users[u.ID] = u
		return nil
	}
	// Preserve existing fields when the call does not supply a replacement.
	if u.GitHubID != nil {
		existing.GitHubID = u.GitHubID
	}
	if u.Role != "" {
		existing.Role = u.Role
	}
	m.users[u.ID] = existing
	return nil
}

func (m *MockStore) GetUserByID(_ context.Context, id string) (User, error) {
	if m.GetUserErr != nil {
		return User{}, m.GetUserErr
	}
	u, ok := m.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (m *MockStore) GetUserByGitHubID(_ context.Context, githubID string) (User, error) {
	if m.GetUserErr != nil {
		return User{}, m.GetUserErr
	}
	for _, u := range m.users {
		if u.GitHubID != nil && *u.GitHubID == githubID {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

// ErrPing is returned by MockPinger when Healthy is false.
var ErrPing = errors.New("mock: ping failed")

// MockPinger implements handler.Pinger for tests.
type MockPinger struct {
	Healthy bool
}

func (p *MockPinger) Ping(_ context.Context) error {
	if !p.Healthy {
		return ErrPing
	}
	return nil
}

func (m *MockStore) ComputeAndStoreBaselines(ctx context.Context, snapshotDate time.Time) error {
	return nil
}

func (m *MockStore) CheckAndEmitRegressions(ctx context.Context, snapshotDate time.Time) (int, error) {
	return 0, nil
}

// ---- contract versions ---------------------------------------------------

func (m *MockStore) RecordContractVersion(_ context.Context, v ContractVersion) error {
	if m.RecordContractVersionErr != nil {
		return m.RecordContractVersionErr
	}
	if v.RecordedAt.IsZero() {
		v.RecordedAt = time.Now()
	}
	existing := m.contractVersions[v.ContractID]
	for _, prev := range existing {
		if prev.WasmHash == v.WasmHash {
			return nil // idempotent ON CONFLICT DO NOTHING
		}
	}
	m.contractVersions[v.ContractID] = append(existing, v)
	return nil
}

func (m *MockStore) ListContractVersions(_ context.Context, contractID string) ([]ContractVersion, error) {
	if m.ListContractVersionsErr != nil {
		return nil, m.ListContractVersionsErr
	}
	versions, ok := m.contractVersions[contractID]
	if !ok {
		return nil, nil
	}
	out := make([]ContractVersion, len(versions))
	copy(out, versions)
	sort.Slice(out, func(i, j int) bool {
		return out[i].FirstSeenLedger < out[j].FirstSeenLedger
	})
	return out, nil
}

func (m *MockStore) GetLatestContractVersion(_ context.Context, contractID string) (ContractVersion, error) {
	if m.GetLatestContractVersionErr != nil {
		return ContractVersion{}, m.GetLatestContractVersionErr
	}
	versions, ok := m.contractVersions[contractID]
	if !ok || len(versions) == 0 {
		return ContractVersion{}, ErrNotFound
	}
	latest := versions[0]
	for _, v := range versions[1:] {
		if v.FirstSeenLedger > latest.FirstSeenLedger {
			latest = v
		}
	}
	return latest, nil
}
func (m *MockStore) SearchContracts(_ context.Context, query string, limit int) ([]Contract, error) {
	if query == "" {
		return []Contract{}, nil
	}
	var results []Contract
	searchPattern := strings.ToLower(query)

	for _, c := range m.contracts {
		c.Tags = m.tagsFor(c.ID)
		if t, ok := m.contractTokens[c.ID]; ok {
			c.Token = &t
		}
		match := strings.Contains(strings.ToLower(c.ID), searchPattern) || strings.Contains(strings.ToLower(c.Label), searchPattern)
		if !match && c.Token != nil {
			match = strings.Contains(strings.ToLower(c.Token.AssetCode), searchPattern) || strings.Contains(strings.ToLower(c.Token.Symbol), searchPattern)
		}
		if match {
			results = append(results, c)
		}
	}
	// The postgres query orders by added_at DESC before applying the limit.
	sort.SliceStable(results, func(i, j int) bool {
		return results[i].AddedAt.After(results[j].AddedAt)
	})
	if len(results) > limit {
		results = results[:limit]
	}

	return results, nil
}

// SearchEvents implements store.Store.SearchEvents (issue #159), mirroring
// the postgresStore semantics: matches are deduplicated to the newest event
// per tx_hash, then sorted newest-first before the limit is applied.
func (m *MockStore) SearchEvents(_ context.Context, query string, limit int) ([]Event, error) {
	if query == "" {
		return []Event{}, nil
	}
	searchPattern := strings.ToLower(query)

	best := make(map[string]Event)
	for _, e := range m.events {
		if !strings.Contains(strings.ToLower(e.TxHash), searchPattern) {
			continue
		}
		if cur, ok := best[e.TxHash]; !ok || e.LedgerClosedAt.After(cur.LedgerClosedAt) {
			best[e.TxHash] = e
		}
	}

	matched := make([]Event, 0, len(best))
	for _, e := range best {
		matched = append(matched, e)
	}
	sort.Slice(matched, func(i, j int) bool {
		return matched[i].LedgerClosedAt.After(matched[j].LedgerClosedAt)
	})
	if limit > 0 && len(matched) > limit {
		matched = matched[:limit]
	}
	return matched, nil
}

// SearchEventValues implements store.Store.SearchEventValues (issue #798).
// In-memory mock: searches decoded topic and value text (JSON representation)
// for the query string, newest-first with simple cursor pagination.
func (m *MockStore) SearchEventValues(_ context.Context, query, cursor string, limit int) ([]Event, string, error) {
	if query == "" {
		return []Event{}, "", nil
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	pattern := strings.ToLower(query)

	var matched []Event
	pastCursor := cursor == ""
	for _, e := range m.events {
		if cursor != "" && !pastCursor {
			if e.ID == cursor {
				pastCursor = true
			}
			continue
		}
		topicJSON, _ := json.Marshal(e.TopicDecoded)
		valueJSON, _ := json.Marshal(e.ValueDecoded)
		combined := strings.ToLower(string(topicJSON) + " " + string(valueJSON))
		if strings.Contains(combined, pattern) {
			matched = append(matched, e)
		}
	}
	sort.Slice(matched, func(i, j int) bool {
		if !matched[i].LedgerClosedAt.Equal(matched[j].LedgerClosedAt) {
			return matched[i].LedgerClosedAt.After(matched[j].LedgerClosedAt)
		}
		return matched[i].ID > matched[j].ID
	})

	var nextCursor string
	if len(matched) > limit {
		nextCursor = matched[limit-1].ID
		matched = matched[:limit]
	}
	return matched, nextCursor, nil
}

// SearchFunctions implements store.Store.SearchFunctions (issue #159),
// mirroring the postgresStore semantics: matches are deduplicated to the
// most recent invocation per function name, then sorted newest-first
// before the limit is applied.
func (m *MockStore) SearchFunctions(_ context.Context, query string, limit int) ([]FunctionMatch, error) {
	if query == "" {
		return []FunctionMatch{}, nil
	}
	searchPattern := strings.ToLower(query)

	best := make(map[string]Invocation)
	for _, inv := range m.invocations {
		if !strings.Contains(strings.ToLower(inv.FunctionName), searchPattern) {
			continue
		}
		if cur, ok := best[inv.FunctionName]; !ok || inv.LedgerClosedAt.After(cur.LedgerClosedAt) {
			best[inv.FunctionName] = inv
		}
	}

	matched := make([]FunctionMatch, 0, len(best))
	for name, inv := range best {
		matched = append(matched, FunctionMatch{
			Name:           name,
			ContractID:     inv.ContractID,
			Network:        inv.Network,
			TxHash:         inv.TxHash,
			LedgerClosedAt: inv.LedgerClosedAt,
		})
	}
	sort.Slice(matched, func(i, j int) bool {
		return matched[i].LedgerClosedAt.After(matched[j].LedgerClosedAt)
	})
	if limit > 0 && len(matched) > limit {
		matched = matched[:limit]
	}
	return matched, nil
}

// IncrementRollups is a no-op stub for the mock store (issue #788).
func (m *MockStore) IncrementRollups(_ context.Context, _, _ string, _ time.Time, _, _, _ int) error {
	return nil
}

// ---- ContractTokenStore -----------------------------------------------------

func (m *MockStore) UpsertContractToken(_ context.Context, contractID string, tok TokenMetadata) error {
	if contractID == "" {
		return errors.New("contract_id is required")
	}
	m.contractTokens[contractID] = tok
	if c, ok := m.contracts[contractID]; ok {
		c.Token = &tok
		m.contracts[contractID] = c
	}
	return nil
}

func (m *MockStore) GetContractToken(_ context.Context, contractID string) (TokenMetadata, error) {
	tok, ok := m.contractTokens[contractID]
	if !ok {
		return TokenMetadata{}, ErrNotFound
	}
	return tok, nil
}

// ---- DeliveryStore ----------------------------------------------------------

func (m *MockStore) ListDeliveries(_ context.Context, subscriptionID, cursor string, limit int, statusClass DeliveryStatusClass) ([]WebhookDelivery, string, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var min, max int
	var hasRange bool
	if statusClass != "" && statusClass != DeliveryStatusClassNone {
		var ok bool
		min, max, ok = deliveryStatusClassBounds(statusClass)
		if !ok {
			return nil, "", fmt.Errorf("list deliveries: unsupported status class %q", statusClass)
		}
		hasRange = true
	}
	var out []WebhookDelivery
	for _, d := range m.deliveries {
		if d.SubscriptionID != subscriptionID {
			continue
		}
		if cursor != "" && d.ID >= cursor {
			continue
		}
		switch {
		case statusClass == DeliveryStatusClassNone:
			if d.ResponseStatus != nil {
				continue
			}
		case hasRange:
			if d.ResponseStatus == nil || *d.ResponseStatus < min || *d.ResponseStatus > max {
				continue
			}
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	var nextCursor string
	if len(out) > limit {
		nextCursor = out[limit-1].ID
		out = out[:limit]
	}
	return out, nextCursor, nil
}

func (m *MockStore) GetDelivery(_ context.Context, id string) (WebhookDelivery, error) {
	for _, d := range m.deliveries {
		if d.ID == id {
			return d, nil
		}
	}
	return WebhookDelivery{}, ErrNotFound
}

func (m *MockStore) UpsertDelivery(_ context.Context, d WebhookDelivery) error {
	for i, existing := range m.deliveries {
		if existing.ID == d.ID {
			m.deliveries[i] = d
			return nil
		}
	}
	m.deliveries = append(m.deliveries, d)
	return nil
}

func (m *MockStore) RetryDelivery(_ context.Context, subscriptionID, id string) (WebhookDelivery, error) {
	for i, d := range m.deliveries {
		if d.ID == id && d.SubscriptionID == subscriptionID {
			m.deliveries[i].Status = "pending"
			m.deliveries[i].AttemptNumber++
			m.deliveries[i].NextRetryAt = nil
			m.deliveries[i].LastError = nil
			return m.deliveries[i], nil
		}
	}
	return WebhookDelivery{}, ErrNotFound
}

// ---- IdempotencyStore -------------------------------------------------------

func (m *MockStore) ClaimIdempotencyKey(_ context.Context, apiKeyID, key, bodyFingerprint string) (IdempotencyRecord, bool, error) {
	k := apiKeyID + ":" + key
	if rec, ok := m.idempotencyKeys[k]; ok {
		return rec, false, nil
	}
	rec := IdempotencyRecord{
		APIKeyID:        apiKeyID,
		IdempotencyKey:  key,
		BodyFingerprint: bodyFingerprint,
		ResponseHeaders: map[string]string{},
		InFlight:        true,
		CreatedAt:       time.Now(),
		ExpiresAt:       time.Now().Add(24 * time.Hour),
	}
	m.idempotencyKeys[k] = rec
	return rec, true, nil
}

func (m *MockStore) GetIdempotencyRecord(_ context.Context, apiKeyID, key string) (IdempotencyRecord, error) {
	k := apiKeyID + ":" + key
	if rec, ok := m.idempotencyKeys[k]; ok {
		return rec, nil
	}
	return IdempotencyRecord{}, ErrNotFound
}

func (m *MockStore) CompleteIdempotencyKey(_ context.Context, apiKeyID, key string, status int, headers map[string]string, body string) error {
	k := apiKeyID + ":" + key
	if rec, ok := m.idempotencyKeys[k]; ok {
		rec.ResponseStatus = status
		rec.ResponseHeaders = headers
		rec.ResponseBody = body
		rec.InFlight = false
		m.idempotencyKeys[k] = rec
		return nil
	}
	return ErrNotFound
}

func (m *MockStore) ReleaseIdempotencyKey(_ context.Context, apiKeyID, key string) error {
	k := apiKeyID + ":" + key
	if rec, ok := m.idempotencyKeys[k]; ok && rec.InFlight {
		delete(m.idempotencyKeys, k)
	}
	return nil
}

func (m *MockStore) DeleteExpiredIdempotencyKeys(_ context.Context) (int64, error) {
	now := time.Now()
	var deleted int64
	newKeys := make(map[string]IdempotencyRecord)
	for k, rec := range m.idempotencyKeys {
		if rec.ExpiresAt.After(now) {
			newKeys[k] = rec
		} else {
			deleted++
		}
	}
	m.idempotencyKeys = newKeys
	return deleted, nil
}
