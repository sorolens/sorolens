// Package poller implements the Sorolens indexer worker.
// It reads all tracked contracts from the store, fetches new events and
// invocations from the Soroban RPC, and persists them to Postgres.
//
// The poller never imports apps/api directly. It depends only on the
// RPCClient, Store, and RedisClient interfaces defined in interfaces.go so
// that tests can substitute fakes without touching the network or database.
package poller

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"runtime"
	"strings"
	"time"

	"github.com/sorolens/sorolens/services/indexer/internal/anomaly"
	"github.com/sorolens/sorolens/services/indexer/internal/callgraph"
	"github.com/sorolens/sorolens/services/indexer/internal/failure"
	"github.com/sorolens/sorolens/services/indexer/internal/healthscore"
	"github.com/sorolens/sorolens/services/indexer/internal/lock"
	"github.com/sorolens/sorolens/services/indexer/internal/metrics"
	"github.com/sorolens/sorolens/services/indexer/internal/partition"
	"github.com/sorolens/sorolens/services/indexer/internal/wasm"
	"golang.org/x/sync/errgroup"
)

const (
	// lockTTL is the Redis advisory lock lifetime per contract.
	// Set to twice the expected maximum per-contract processing time.
	lockTTL = 60 * time.Second

	// lockKeyPrefix is the Redis key prefix for per-contract indexer locks.
	lockKeyPrefix = "sorolens:lock:indexer:"

	// lockReleaseTimeout bounds the fresh-context release so shutdown can never
	// block on a Redis that has stopped responding.
	lockReleaseTimeout = 5 * time.Second

	// newContractBackfillWindow is how far behind the chain head a new
	// contract's backfill reaches. At ~5s per ledger this is approximately 6
	// days, inside the 7-day (120,960 ledger) history retention that Soroban
	// RPC defaults to. A node configured to keep less is detected at runtime
	// and the backfill is shortened to what it retains (see runBackfill).
	newContractBackfillWindow uint32 = 100_000
)

// Config holds runtime parameters for the Poller.
type Config struct {
	// Workers is the maximum number of contracts processed concurrently. Values
	// less than one default to GOMAXPROCS.
	Workers int
	// Concurrency sets the bounded worker pool limit (INDEXER_CONCURRENCY).
	// If set to > 0, it takes precedence over Workers.
	Concurrency int
	// LedgerWindow is the maximum number of ledgers to request per getEvents
	// call. Matches INDEXER_LEDGER_WINDOW from the API config.
	LedgerWindow uint32
	// BackfillWindow is how many ledgers one backfill step scans. Zero means
	// DefaultBackfillWindow. It never exceeds LedgerWindow.
	BackfillWindow uint32
	// PollInterval is the sleep duration between full passes in continuous mode.
	PollInterval time.Duration
	// MaxDuration is the wall-clock budget for a single once-mode pass.
	// If a pass exceeds this, the poller logs a warning and exits cleanly.
	MaxDuration time.Duration

	// AnomalyEnabled turns the per-pass anomaly detection job on (default off;
	// issue #136). Indexer main.go wires it via env.
	AnomalyEnabled bool
	// AnomalyLookbackHours is the rolling baseline window, default 168 (7 days).
	AnomalyLookbackHours int
	// AnomalySigma is the standard-deviation threshold, default 3.
	AnomalySigma float64
	// AnomalyMinHistory is the minimum samples before detection starts.
	AnomalyMinHistory int

	// DisableFnCallFallback turns off deriving an invocation's function name
	// from fn_call topics in the window's contract events when the node
	// returns no diagnostic events (issue #504). The fallback is on by
	// default; INDEXER_FN_CALL_FALLBACK=false disables it.
	DisableFnCallFallback bool
}

// Poller fetches and persists events and invocations for all tracked contracts.
type Poller struct {
	rpcClients map[string]RPCClient
	store      Store
	redis      RedisClient
	cfg        Config
	log        *slog.Logger
	// metrics records the per-network lag gauges on every pass (issue #198).
	// It is nil unless SetMetrics is called; nil disables metric recording.
	metrics *metrics.Recorder
	// ruleEval runs user-defined alert rules after each indexing pass. It is
	// nil unless SetRuleEvaluator is called, so deployments without the rule
	// store are unaffected.
	ruleEval RuleEvaluator
	// expiryAlerter raises storage expiry alerts after each indexing pass
	// (issue #510). It is nil unless SetExpiryAlerter is called, so
	// deployments without the feature enabled are unaffected.
	expiryAlerter ExpiryAlerter
}

// RuleEvaluator is the rule engine the poller invokes at the end of a pass
// (see the rulesengine package).
type RuleEvaluator interface {
	EvaluatePass(ctx context.Context) error
}

// ExpiryAlerter is the storage expiry alerting job (issue #510, see the
// expiryalert package) the poller invokes at the end of every pass, after
// the freshly indexed sync-state and storage data is in the store.
type ExpiryAlerter interface {
	AlertExpiry(ctx context.Context) error
}

// SetExpiryAlerter attaches the storage expiry scanner. It must be called
// before Run; a nil alerter disables the job.
func (p *Poller) SetExpiryAlerter(a ExpiryAlerter) { p.expiryAlerter = a }

// SetRuleEvaluator attaches the rule engine. It must be called before Run; a
// nil evaluator disables rule evaluation.
func (p *Poller) SetRuleEvaluator(ev RuleEvaluator) {
	p.ruleEval = ev
}

// SetMetrics attaches the Prometheus recorder the poller updates on every
// pass (issue #198). It must be called before Run; when it is never called
// metric recording is skipped, so existing callers are unaffected.
func (p *Poller) SetMetrics(r *metrics.Recorder) {
	p.metrics = r
}

// New returns a Poller wired with the given dependencies.
// It preserves the existing single-client behavior by using the provided RPC
// client for all contracts when no network-specific map is needed.
func New(rpc RPCClient, store Store, redis RedisClient, cfg Config, log *slog.Logger) *Poller {
	return NewWithRPCClients(map[string]RPCClient{"": rpc}, store, redis, cfg, log)
}

// NewWithRPCClients returns a Poller that routes each contract to the RPC
// client matching its network. Contracts with an unconfigured network are
// skipped with a warning.
func NewWithRPCClients(rpcClients map[string]RPCClient, store Store, redis RedisClient, cfg Config, log *slog.Logger) *Poller {
	return &Poller{rpcClients: rpcClients, store: store, redis: redis, cfg: cfg, log: log}
}

// Run starts the poller in the given mode.
// mode must be "once" or "continuous".
// The context controls graceful shutdown: when ctx is cancelled the poller
// finishes in-flight contracts, skips queued contracts, then returns.
func (p *Poller) Run(ctx context.Context, mode string) error {
	switch mode {
	case "once":
		return p.runOnce(ctx)
	case "continuous":
		return p.runContinuous(ctx)
	default:
		return fmt.Errorf("poller: unknown mode %q (want once|continuous)", mode)
	}
}

// runOnce executes one full pass and exits.
// If the pass takes longer than cfg.MaxDuration, it logs a warning and
// returns nil (clean exit for GitHub Actions cron runners).
func (p *Poller) runOnce(ctx context.Context) error {
	start := time.Now()
	if p.cfg.MaxDuration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, p.cfg.MaxDuration)
		defer cancel()
	}

	err := p.processAll(ctx)
	elapsed := time.Since(start)
	if p.metrics != nil {
		p.metrics.ObserveRunDuration("once", elapsed.Seconds())
	}
	if err == nil && ctx.Err() != context.DeadlineExceeded && p.metrics != nil {
		p.metrics.RecordSuccessfulPass()
	}

	if ctx.Err() == context.DeadlineExceeded {
		p.log.Warn("indexer run exceeded max-duration, exiting cleanly",
			"elapsed", elapsed,
			"max_duration", p.cfg.MaxDuration,
		)
		return nil
	}
	return err
}

// runContinuous loops until ctx is cancelled, sleeping PollInterval between passes.
func (p *Poller) runContinuous(ctx context.Context) error {
	for {
		passStart := time.Now()
		if err := p.processAll(ctx); err != nil {
			p.log.Error("indexer pass error", "err", err)
		} else if p.metrics != nil {
			p.metrics.RecordSuccessfulPass()
		}
		if p.metrics != nil {
			p.metrics.ObserveRunDuration("continuous", time.Since(passStart).Seconds())
		}
		select {
		case <-ctx.Done():
			p.log.Info("indexer shutting down")
			return nil
		case <-time.After(p.cfg.PollInterval):
		}
	}
}

// processAll fetches and indexes events for every active contract.
func (p *Poller) processAll(ctx context.Context) error {
	// Ensure the next month's partition exists before processing.
	if err := partition.EnsureNextMonthPartition(ctx, p.store); err != nil {
		p.log.Warn("failed to ensure next month partition", "err", err)
	}
	limit := p.cfg.Concurrency
	if limit < 1 {
		limit = p.cfg.Workers
	}
	if limit < 1 {
		limit = runtime.GOMAXPROCS(0)
	}

	// Track contracts deployed by watched accounts first so they are
	// indexed in this same pass (issue #123).
	p.runDiscovery(ctx)

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(limit)

	var cursor string
	for {
		// Check for shutdown between contract batches.
		if ctx.Err() != nil {
			break
		}

		contracts, next, err := p.store.ListContracts(ctx, cursor, 50)
		if err != nil {
			_ = g.Wait()
			return fmt.Errorf("list contracts: %w", err)
		}

	contractBatch:
		for _, c := range contracts {
			if ctx.Err() != nil {
				break contractBatch
			}
			if c.Status != "active" && c.Status != "backfilling" && c.Status != "pending" {
				continue
			}
			contract := c
			g.Go(func() error {
				if gctx.Err() != nil {
					return nil
				}
				if err := p.indexContract(context.WithoutCancel(gctx), gctx, contract); err != nil {
					// One failing contract must not block the rest of the pass.
					p.log.Error("failed to index contract",
						"contract_id", contract.ID,
						"err", err,
					)
				}
				return nil
			})
		}
		if ctx.Err() != nil {
			break
		}

		if next == "" {
			break
		}
		cursor = next
	}
	if err := g.Wait(); err != nil {
		return err
	}

	if p.cfg.AnomalyEnabled {
		p.runAnomalyDetection(ctx)
	}
	p.runHealthScores(ctx)

	// Storage expiry alerting (issue #510) runs on the freshly indexed sync
	// state, before user rules, so a near-expiry summary reaches the existing
	// notifier every pass.
	if p.expiryAlerter != nil {
		if err := p.expiryAlerter.AlertExpiry(ctx); err != nil {
			p.log.Error("storage expiry alert pass", "err", err)
		}
	}

	// User-defined alert rules run last, on the freshly indexed data.
	if p.ruleEval != nil {
		if err := p.ruleEval.EvaluatePass(ctx); err != nil {
			p.log.Error("rule evaluation pass", "err", err)
		}
	}

	// Report DLQ size per network so operators can see the backlog.
	if p.metrics != nil {
		for network := range p.rpcClients {
			n, err := p.store.CountFailedEvents(ctx, network)
			if err != nil {
				p.log.Warn("dlq size: count failed", "network", network, "err", err)
				continue
			}
			p.metrics.SetDlqSize(network, float64(n))
		}
	}
	return nil
}

// alertTxKey builds the deterministic de-duplication key for an anomaly alert.
// The contract_alerts table de-duplicates on (tx_hash, contract_id), so this
// synthetic key prevents re-inserting the same alert on every 5-minute pass.
func alertTxKey(metric string, ref time.Time) string {
	return fmt.Sprintf("anomaly:%s:%s", metric, ref.UTC().Format("2006-01-02T15"))
}

// runAnomalyDetection is the periodic anomaly-detection job (issue #136).
// For every active contract it builds a rolling baseline of per-hour activity
// and inserts a Warning contract alert for each metric that spikes more than
// AnomalySigma standard deviations above its mean.
//
// The job is best-effort: store or detection errors are logged and never
// block the indexing pass. It respects context cancellation so the 5-minute
// cadence in continuous mode and once-mode shutdown both behave cleanly.
func (p *Poller) runAnomalyDetection(ctx context.Context) {
	start := time.Now()
	samplesByContract := make(map[string][]anomaly.Sample)

	var cursor string
	for {
		if ctx.Err() != nil {
			return
		}
		contracts, next, err := p.store.ListContracts(ctx, cursor, 50)
		if err != nil {
			p.log.Error("anomaly: list contracts", "err", err)
			return
		}
		for _, c := range contracts {
			if ctx.Err() != nil {
				return
			}
			if c.Status != "active" && c.Status != "backfilling" {
				continue
			}
			samples, err := p.hourlyActivity(ctx, c.ID)
			if err != nil {
				p.log.Warn("anomaly: fetch hourly activity",
					"contract_id", c.ID,
					"err", err,
				)
				continue
			}
			samplesByContract[c.ID] = samples
		}
		if next == "" {
			break
		}
		cursor = next
	}

	var detected int
	for contractID, samples := range samplesByContract {
		cfg := anomaly.Config{
			Sigma:      p.cfg.AnomalySigma,
			MinHistory: p.cfg.AnomalyMinHistory,
		}
		for _, a := range anomaly.Detect(samples, cfg) {
			alert := Alert{
				ContractID: contractID,
				Severity:   "Warning",
				Message:    a.Message,
				Ledger:     0,
				TxHash:     alertTxKey(a.Metric, a.At),
				Timestamp:  time.Now().UTC(),
			}
			if err := p.store.InsertAlert(ctx, alert); err != nil {
				p.log.Warn("anomaly: insert alert",
					"contract_id", contractID,
					"metric", a.Metric,
					"err", err,
				)
				continue
			}
			detected++
			p.log.Warn("anomaly detected",
				"contract_id", contractID,
				"metric", a.Metric,
				"observed", a.Observed,
				"threshold", a.Expected,
				"observed_hours", a.ObservedHours,
				"expected_hours", a.ExpectedHours,
			)
		}
	}

	p.log.Info("anomaly detection pass complete",
		"contracts", len(samplesByContract),
		"alerts", detected,
		"duration", time.Since(start),
	)
}

// hourlyActivity fetches the rolling window of per-hour activity for a
// contract and converts it to the detector's sample format (oldest first).
func (p *Poller) hourlyActivity(ctx context.Context, contractID string) ([]anomaly.Sample, error) {
	lookback := p.cfg.AnomalyLookbackHours
	if lookback <= 0 {
		lookback = anomaly.DefaultLookbackHours
	}
	buckets, err := p.store.RecentHourlyActivity(ctx, contractID, lookback)
	if err != nil {
		return nil, err
	}
	samples := make([]anomaly.Sample, 0, len(buckets))
	for _, b := range buckets {
		samples = append(samples, anomaly.Sample{
			At:          b.Hour,
			Events:      float64(b.EventCount),
			Invocations: float64(b.InvokeCount),
			CPU:         float64(b.CPU),
			Fees:        float64(b.Fees),
		})
	}
	return samples, nil
}

// runHealthScores refreshes the cached composite health score (issue #137) for
// every active contract. The job is best-effort like the anomaly pass: store
// errors are logged and never block the indexing pass, and the score for a
// contract with no data yet still gets computed from zero-inputs so the cache
// table receives a row on the first poll.
func (p *Poller) runHealthScores(ctx context.Context) {
	start := time.Now()
	var scored int

	var cursor string
	for {
		if ctx.Err() != nil {
			return
		}
		contracts, next, err := p.store.ListContracts(ctx, cursor, 50)
		if err != nil {
			p.log.Error("health score: list contracts", "err", err)
			return
		}
		for _, c := range contracts {
			if ctx.Err() != nil {
				return
			}
			if c.Status != "active" && c.Status != "backfilling" {
				continue
			}
			inputs, err := p.store.ContractHealthInputs(ctx, c.ID)
			if err != nil {
				p.log.Warn("health score: fetch inputs",
					"contract_id", c.ID,
					"err", err,
				)
				continue
			}
			score := healthscore.Compute(healthInputsToScoreInputs(inputs))
			if err := p.store.UpsertContractHealthScore(ctx, ContractHealthScore{
				ContractID:           c.ID,
				Score:                score.Overall,
				ComponentUptime:      score.Uptime,
				ComponentErrorRate:   score.ErrorRate,
				ComponentPerformance: score.Performance,
				ComponentStorageTTL:  score.StorageTTL,
				ComputedAt:           time.Now().UTC(),
			}); err != nil {
				p.log.Warn("health score: upsert",
					"contract_id", c.ID,
					"err", err,
				)
				continue
			}
			scored++
			p.log.Debug("health score updated",
				"contract_id", c.ID,
				"score", score.Overall,
			)
		}
		if next == "" {
			break
		}
		cursor = next
	}

	p.log.Info("health score pass complete",
		"contracts_scored", scored,
		"duration", time.Since(start),
	)
}

// healthInputsToScoreInputs converts the poller's mirror HealthInputs into the
// pure healthscore package's Inputs type.
func healthInputsToScoreInputs(in HealthInputs) healthscore.Inputs {
	activity := make([]healthscore.Activity, 0, len(in.Activity))
	for _, a := range in.Activity {
		activity = append(activity, healthscore.Activity{
			Invocations: a.InvokeCount,
			CPU:         a.CPU,
			Fees:        a.Fees,
		})
	}
	return healthscore.Inputs{
		HealthyChecks:     in.HealthyChecks,
		TotalChecks:       in.TotalChecks,
		WatchdogStatus:    in.WatchdogStatus,
		TotalInvocations:  in.TotalInvocations,
		FailedInvocations: in.FailedInvocations,
		Activity:          activity,
		TotalStorage:      in.TotalStorage,
		ExpiringStorage:   in.ExpiringStorage,
	}
}

// processContract indexes all new events for one contract. It also checks the
// contract's on-chain Wasm hash for upgrades before scanning events so a code
// upgrade with no indexable events still gets recorded.
func (p *Poller) processContract(ctx context.Context, contract Contract) error {
	return p.indexContract(ctx, ctx, contract)
}

// indexContract is processContract with a separate shutdown signal. ctx keeps
// in-flight RPC and store calls alive so the current window always commits;
// stop only ends a backfill between windows.
func (p *Poller) indexContract(ctx, stop context.Context, contract Contract) error {
	contractID := contract.ID
	network := contract.Network
	rpc, ok := p.selectRPCClient(network)
	if !ok {
		p.log.Warn("skipping contract with unconfigured network",
			"contract_id", contractID,
			"network", network,
		)
		return nil
	}

	// Acquire per-contract advisory lock to prevent concurrent runs. A fresh
	// random token per acquisition lets holders be told apart, so renew and
	// release only ever touch this run's lock.
	lockKey := lockKeyPrefix + contractID
	lockValue, err := lock.NewToken()
	if err != nil {
		return fmt.Errorf("generate lock token: %w", err)
	}
	acquired, err := p.redis.SetNX(ctx, lockKey, lockValue, lockTTL)
	if err != nil {
		return fmt.Errorf("acquire lock: %w", err)
	}
	if !acquired {
		p.log.Info("contract locked by another runner, skipping",
			"contract_id", contractID)
		return nil
	}

	// Renew the lock while the run is active so a long pass never loses it.
	renewStop := make(chan struct{})
	renewDone := make(chan error, 1)
	go func() {
		defer func() { renewDone <- nil }()
		ticker := time.NewTicker(lockTTL / 2)
		defer ticker.Stop()
		for {
			select {
			case <-renewStop:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := p.redis.Renew(ctx, lockKey, lockValue, lockTTL); err != nil {
					p.log.Warn("lock renewal failed",
						"contract_id", contractID,
						"err", err,
					)
				}
			}
		}
	}()
	defer func() {
		close(renewStop)
		<-renewDone
	}()
	// Release on a fresh context: the run context is cancelled on shutdown, but
	// the lock still has to be removed so the next process can take over.
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), lockReleaseTimeout)
		defer cancel()
		_ = p.redis.Del(releaseCtx, lockKey, lockValue)
	}()

	// Detect Wasm upgrades (contract code changes) before scanning events so
	// an upgrade with no indexable events still gets recorded. Any error here
	// must not block event indexing, so we log and continue.
	if err := p.checkWasmHash(ctx, rpc, contract); err != nil {
		p.log.Warn("wasm upgrade check failed (continuing)",
			"contract_id", contractID,
			"err", err,
		)
	}

	// Cache the contract's SEP-48 interface spec on first index (issue #130).
	// Best-effort: every failure mode logs a warning inside, so this never
	// blocks event indexing.
	p.cacheContractSpec(ctx, rpc, contract)

	latest, err := rpc.GetLatestLedger(ctx)
	if err != nil {
		if p.metrics != nil {
			p.metrics.RecordRpcError(network)
		}
		return fmt.Errorf("get latest ledger: %w", err)
	}

	syncState, err := p.store.GetSyncState(ctx, contractID)
	if err != nil {
		return fmt.Errorf("get sync state: %w", err)
	}

	// Retry transactions an operator requeued after they were parked
	// (issue #780). Best-effort: a failure here leaves them parked and must
	// not block forward indexing.
	if err := p.retryRequeuedTransactions(ctx, rpc, contract); err != nil {
		p.log.Warn("requeued transaction retry failed (continuing)",
			"contract_id", contractID,
			"err", err,
		)
	}

	if !needsBackfill(contract, syncState) {
		return p.indexForward(ctx, rpc, contract, latest.Sequence, syncState)
	}

	// New contract: tail the chain head from the start of the backfill while
	// older ledgers are walked in bounded windows behind it.
	progress, err := p.beginBackfill(ctx, contract, latest.Sequence, syncState)
	if err != nil {
		return err
	}
	if syncState.LastLedger == 0 {
		syncState.LastLedger = progress.NewestLedger
	}
	if err := p.indexForward(ctx, rpc, contract, latest.Sequence, syncState); err != nil {
		return err
	}
	return p.runBackfill(ctx, stop, rpc, contract, progress)
}

// indexForward indexes the next window of ledgers after the contract's cursor.
func (p *Poller) indexForward(ctx context.Context, rpc RPCClient, contract Contract, latest uint32, syncState SyncState) error {
	contractID := contract.ID
	network := contract.Network

	startLedger := syncState.LastLedger + 1
	if startLedger > latest {
		p.log.Info("contract is up to date",
			"contract_id", contractID,
			"last_ledger", syncState.LastLedger,
		)
		return nil
	}

	// Fetch events in windows to respect RPC page limits.
	endLedger := min32(startLedger+p.cfg.LedgerWindow-1, latest)

	log := p.log.With(
		"contract_id", contractID,
		"start_ledger", startLedger,
		"end_ledger", endLedger,
	)
	log.Info("indexing contract")

	runStart := time.Now()
	events, invocations, err := p.fetchWindow(ctx, rpc, contractID, network, startLedger, endLedger)
	if err != nil {
		return err
	}

	// One transaction for the whole window: events, invocations, the
	// contract cursor and the network cursor commit together. A failure
	// anywhere rolls the batch back and leaves the cursor on the previous
	// ledger, so a retry re-reads the same window instead of skipping it.
	newState := SyncState{ContractID: contractID, LastLedger: endLedger}
	parked, err := p.store.BatchInsertWithCursor(ctx, network, endLedger, events, invocations, newState)
	if err != nil {
		return fmt.Errorf("commit index batch: %w", err)
	}
	for _, fe := range parked {
		p.log.Warn("event parked in DLQ",
			"event_id", fe.EventID,
			"contract_id", fe.ContractID,
			"attempts", fe.Attempts,
			"err", fe.ErrorMessage,
		)
	}

	// Only count work that was actually committed: a failed insert returns
	// above, so these series always describe durable progress. The lag sample
	// uses the batch's final ledger as the committed cursor, which is clamped
	// at zero against the observed head.
	if p.metrics != nil {
		p.metrics.AddEventsProcessed(network, len(events))
		p.metrics.ObserveNetwork(network, latest, endLedger)
	}

	// Snapshot contract storage from getLedgerEntries (issue #503).
	// Best-effort: a transient RPC error must not block event indexing.
	if err := p.snapshotStorage(ctx, rpc, contract); err != nil {
		p.log.Warn("storage snapshot failed (continuing)",
			"contract_id", contractID,
			"err", err,
		)
	}

	log.Info("contract indexed",
		"events", len(events),
		"invocations", len(invocations),
		"duration", time.Since(runStart),
	)
	return nil
}

// snapshotStorage fetches the latest storage state for a contract via
// getLedgerEntries and upserts it into storage_entries (issue #503).
// It always fetches the contract instance entry and any keys already stored
// from previous snapshot passes. Keys no longer found in the chain are marked
// archived. Import constraint: poller cannot import sorobanrpc (circular), so
// we use wasm.ContractInstanceKey which requires a hex contract ID.
func (p *Poller) snapshotStorage(ctx context.Context, rpc RPCClient, contract Contract) error {
	instanceKey, err := wasm.ContractInstanceKey(contract.ID)
	if err != nil {
		// Not all contract IDs are valid 64-char hex (tests use arbitrary IDs).
		return nil
	}

	knownKeys, err := p.store.ListStorageKeys(ctx, contract.ID)
	if err != nil {
		return fmt.Errorf("list storage keys: %w", err)
	}

	seen := make(map[string]bool, len(knownKeys)+1)
	keys := []string{instanceKey}
	seen[instanceKey] = true
	for _, k := range knownKeys {
		if !seen[k] {
			keys = append(keys, k)
			seen[k] = true
		}
	}

	res, err := rpc.GetLedgerEntries(ctx, keys)
	if err != nil {
		return fmt.Errorf("get ledger entries: %w", err)
	}

	entries := make([]StorageEntry, 0, len(res.Entries))
	activeKeys := make([]string, 0, len(res.Entries))
	for _, e := range res.Entries {
		dur := "persistent"
		if e.Key == instanceKey {
			dur = "instance"
		}
		entry := StorageEntry{
			ContractID:         contract.ID,
			Network:            contract.Network,
			KeyXDR:             e.Key,
			ValueXDR:           e.XDR,
			Durability:         dur,
			LastModifiedLedger: int64(e.LastModifiedLedgerSeq),
			Status:             "live",
		}
		if e.LiveUntilLedgerSeq > 0 {
			entry.LiveUntilLedger = int64(e.LiveUntilLedgerSeq)
		}
		entries = append(entries, entry)
		activeKeys = append(activeKeys, e.Key)
	}

	if err := p.store.UpsertStorageEntries(ctx, entries); err != nil {
		return fmt.Errorf("upsert storage entries: %w", err)
	}
	if err := p.store.MarkStorageEntriesArchived(ctx, contract.ID, activeKeys); err != nil {
		return fmt.Errorf("mark archived: %w", err)
	}
	return nil
}

// checkWasmHash compares the current on-chain Wasm hash of the contract's
// instance entry against the hash observed on the previous poll. A mismatch
// means the contract code was upgraded. The change is recorded as a
// ContractUpgrade row and the stored hash is refreshed so later polls diff
// against the new value.
//
// Best-effort by design: a transient RPC error or an unreadable entry is
// reported to the caller, and processContract logs it without failing the
// event index pass.
func (p *Poller) checkWasmHash(ctx context.Context, rpc RPCClient, contract Contract) error {
	key, err := wasm.ContractInstanceKey(contract.ID)
	if err != nil {
		return fmt.Errorf("build instance key: %w", err)
	}

	res, err := rpc.GetLedgerEntries(ctx, []string{key})
	if err != nil {
		return fmt.Errorf("get instance entry: %w", err)
	}

	var currentHash string
	for _, e := range res.Entries {
		if h, ok := wasm.WasmHashFromInstanceEntry(e.XDR); ok {
			currentHash = h
			break
		}
	}
	if currentHash == "" {
		// Entry not yet readable (e.g. ledger retention); nothing to record.
		return nil
	}

	// First observed hash: baseline it without recording an upgrade.
	if contract.WasmHash == "" {
		if err := p.store.UpdateContractWasmHash(ctx, contract.ID, currentHash); err != nil {
			return fmt.Errorf("baseline contract wasm hash: %w", err)
		}
		if err := p.cacheWasmBinary(ctx, rpc, currentHash); err != nil {
			p.log.Warn("wasm binary cache failed (continuing)",
				"contract_id", contract.ID,
				"wasm_hash", currentHash,
				"err", err,
			)
		}
		return nil
	}

	if currentHash == contract.WasmHash {
		// Hash unchanged â€” still make sure the binary is cached, so
		// contracts tracked before this feature existed get backfilled.
		if err := p.cacheWasmBinary(ctx, rpc, currentHash); err != nil {
			p.log.Warn("wasm binary cache failed (continuing)",
				"contract_id", contract.ID,
				"wasm_hash", currentHash,
				"err", err,
			)
		}
		return nil // unchanged
	}

	upgrade := ContractUpgrade{
		ContractID: contract.ID,
		FromHash:   contract.WasmHash,
		ToHash:     currentHash,
		Ledger:     ledgerFromEntry(res),
		At:         time.Now().UTC(),
	}
	if err := p.store.InsertContractUpgrade(ctx, upgrade); err != nil {
		return fmt.Errorf("insert contract upgrade: %w", err)
	}
	if err := p.store.UpdateContractWasmHash(ctx, contract.ID, currentHash); err != nil {
		return fmt.Errorf("update contract wasm hash: %w", err)
	}
	if err := p.cacheWasmBinary(ctx, rpc, currentHash); err != nil {
		p.log.Warn("wasm binary cache failed after upgrade (continuing)",
			"contract_id", contract.ID,
			"wasm_hash", currentHash,
			"err", err,
		)
	}

	p.log.Info("contract code upgraded",
		"contract_id", contract.ID,
		"from_hash", contract.WasmHash,
		"to_hash", currentHash,
	)
	return nil
}

// cacheWasmBinary fetches the CONTRACT_CODE ledger entry for wasmHash and
// stores the raw bytes in the content-addressed Wasm cache (issue #162).
//
// Best-effort by design: a missing entry (ledger retention, or a race with
// the ledger closing) or a decode failure is reported to the caller, which
// logs it and retries on the next poll. Event indexing is never blocked by a
// Wasm fetch problem.
func (p *Poller) cacheWasmBinary(ctx context.Context, rpc RPCClient, wasmHash string) error {
	cached, err := p.store.HasContractWasm(ctx, wasmHash)
	if err != nil {
		return fmt.Errorf("has contract wasm: %w", err)
	}
	if cached {
		return nil
	}

	key, err := wasm.ContractCodeKey(wasmHash)
	if err != nil {
		return fmt.Errorf("build code key: %w", err)
	}
	res, err := rpc.GetLedgerEntries(ctx, []string{key})
	if err != nil {
		return fmt.Errorf("get code entry: %w", err)
	}

	var code []byte
	for _, e := range res.Entries {
		if c, ok := wasm.WasmCodeFromCodeEntry(e.XDR); ok {
			code = c
			break
		}
	}
	if len(code) == 0 {
		// Code entry not readable yet; retry on the next poll.
		return nil
	}
	if err := p.store.UpsertContractWasm(ctx, wasmHash, code); err != nil {
		return fmt.Errorf("upsert contract wasm: %w", err)
	}

	p.log.Info("cached contract wasm binary",
		"contract_id_hash", wasmHash,
		"size_bytes", len(code),
	)
	return nil
}

// ledgerFromEntry returns the modification ledger of the first instance entry
// if present, falling back to the latest ledger reported by the RPC result.
func ledgerFromEntry(res *GetLedgerEntriesResult) uint32 {
	for _, e := range res.Entries {
		if e.LastModifiedLedgerSeq != 0 {
			return e.LastModifiedLedgerSeq
		}
	}
	if res.LatestLedger != 0 {
		return res.LatestLedger
	}
	return 0
}

// fetchWindow calls getEvents for [startLedger, endLedger] and fetches the
// corresponding transactions for each unique tx hash. The contract's network
// is stamped onto every row so multi-network queries can filter on it.
func (p *Poller) fetchWindow(ctx context.Context, rpc RPCClient, contractID, network string, startLedger, endLedger uint32) ([]Event, []Invocation, error) {
	filters := []EventFilter{{
		Type:        "contract",
		ContractIDs: []string{contractID},
	}}

	result, err := rpc.GetEvents(ctx, startLedger, endLedger, filters)
	if err != nil {
		if p.metrics != nil {
			p.metrics.RecordRpcError(network)
		}
		return nil, nil, fmt.Errorf("get events [%d,%d]: %w", startLedger, endLedger, err)
	}

	var events []Event
	seenTx := make(map[string]struct{})
	// fnCallTopics keeps, per transaction, the topics of any fn_call event
	// the node surfaced with the contract events. It feeds the function-name
	// fallback for nodes that do not return diagnostic events.
	fnCallTopics := make(map[string][][]string)

	for _, re := range result.Events {
		closedAt, _ := time.Parse(time.RFC3339, re.LedgerClosedAt)
		events = append(events, Event{
			ID:               re.ID,
			ContractID:       re.ContractID,
			Network:          network,
			Ledger:           re.Ledger,
			LedgerClosedAt:   closedAt,
			TxHash:           re.TxHash,
			Type:             re.Type,
			TopicXDR:         re.Topic,
			ValueXDR:         re.Value,
			InSuccessfulCall: re.InSuccessfulContractCall,
		})
		seenTx[re.TxHash] = struct{}{}
		if !p.cfg.DisableFnCallFallback && len(re.Topic) >= 2 {
			fnCallTopics[re.TxHash] = append(fnCallTopics[re.TxHash], re.Topic)
		}
	}

	// Fetch one transaction record per unique tx hash. Transient failures
	// are retried with backoff; a transaction that still cannot be fetched is
	// parked (issue #780) so it is never silently dropped. If parking itself
	// fails the window errors out and the cursor does not advance.
	var invocations []Invocation
	for txHash := range seenTx {
		tx, err := p.fetchTransactionWithRetry(ctx, rpc, txHash)
		if err != nil {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			p.log.Error("transaction fetch failed after retries, parking",
				"tx_hash", txHash,
				"contract_id", contractID,
				"err", err,
			)
			if perr := p.store.InsertParkedTransaction(ctx, network, contractID, txHash, err.Error()); perr != nil {
				return nil, nil, fmt.Errorf("park transaction %s: %w", txHash, perr)
			}
			p.metrics.AddParkedTransaction(network)
			continue
		}
		if tx == nil {
			continue
		}
		invocations = append(invocations, p.invocationFromTx(txHash, contractID, network, tx, fnCallTopics[txHash]))
	}

	return events, invocations, nil
}

// applyDiagnostics fills the invocation's function name and resource counters
// from the transaction's diagnostic events (issue #504).
//
// When the node returns no diagnostic events, or they carry no function name,
// the name falls back to the first fn_call topic set seen for the transaction
// among the window's contract events, unless the fallback is disabled. Missing
// data never fails the pass: fields the node did not report stay empty and are
// stored as NULL.
func (p *Poller) applyDiagnostics(inv *Invocation, diagnosticEventsXDR []string, fnCallTopics [][]string) {
	sum := callgraph.Summarize(diagnosticEventsXDR)
	inv.FunctionName = sum.FunctionName
	inv.CPUInsn = sum.CPUInsn
	inv.MemByte = sum.MemByte
	inv.LedgerReadByte = sum.LedgerReadByte
	inv.LedgerWriteByte = sum.LedgerWriteByte

	if inv.FunctionName == "" && !p.cfg.DisableFnCallFallback {
		for _, topics := range fnCallTopics {
			if fn, ok := callgraph.FunctionNameFromTopics(topics, inv.ContractID); ok {
				inv.FunctionName = fn
				break
			}
		}
	}

	if sum.HasMetrics() {
		p.log.Debug("reconstructed invocation resource metrics",
			"tx_hash", inv.TxHash,
			"cpu_insn_source", string(sum.CPUInsnSource),
			"mem_byte_source", string(sum.MemByteSource),
			"ledger_read_byte_source", string(sum.LedgerReadByteSource),
			"ledger_write_byte_source", string(sum.LedgerWriteByteSource),
		)
	}
	if len(diagnosticEventsXDR) > 0 && sum.Empty() {
		p.log.Debug("diagnostic events present but undecodable; leaving function and metrics empty",
			"tx_hash", inv.TxHash,
			"events", len(diagnosticEventsXDR),
		)
	}
}

// applyFailure classifies a FAILED invocation from its transaction result and
// diagnostic events (issue #806). Classification never fails: an error it
// cannot decode is stored as category "other" with the raw code kept.
// Invocations with any other status keep both fields empty.
func applyFailure(inv *Invocation, diagnosticEventsXDR []string) {
	if inv.Status != "FAILED" {
		return
	}
	res := failure.Classify(inv.ResultXDR, diagnosticEventsXDR)
	inv.FailureCategory = string(res.Category)
	inv.FailureCode = res.Code
}

func (p *Poller) selectRPCClient(network string) (RPCClient, bool) {
	if p.rpcClients == nil {
		return nil, false
	}
	if network == "" {
		if rpc, ok := p.rpcClients[""]; ok {
			return rpc, true
		}
		if len(p.rpcClients) == 1 {
			for _, rpc := range p.rpcClients {
				return rpc, true
			}
		}
		return nil, false
	}
	rpc, ok := p.rpcClients[network]
	return rpc, ok
}

func min32(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}

// invocationFromTx builds the invocation row for a fetched transaction.
func (p *Poller) invocationFromTx(txHash, contractID, network string, tx *TransactionResult, fnCallTopics [][]string) Invocation {
	inv := Invocation{
		TxHash:           txHash,
		ContractID:       contractID,
		Network:          network,
		Ledger:           tx.Ledger,
		LedgerClosedAt:   tx.LedgerClosedAt,
		Status:           tx.Status,
		ResultXDR:        tx.ResultXDR,
		ApplicationOrder: tx.ApplicationOrder,
	}
	p.applyDiagnostics(&inv, tx.DiagnosticEventsXDR, fnCallTopics)
	applyFailure(&inv, tx.DiagnosticEventsXDR)
	return inv
}

// retryRequeuedTransactions fetches the parked transactions of a contract
// that an operator requeued (POST /api/v1/indexer/parked/requeue). A fetched
// transaction is stored as an invocation and then removed from the parked
// table; one that still fails is parked again with the new error, which also
// clears its requeue flag.
func (p *Poller) retryRequeuedTransactions(ctx context.Context, rpc RPCClient, contract Contract) error {
	parked, err := p.store.ListRequeuedParkedTransactions(ctx, contract.ID, maxRequeuedPerPass)
	if err != nil {
		return fmt.Errorf("list requeued transactions: %w", err)
	}
	for _, pt := range parked {
		network := pt.Network
		if network == "" {
			network = contract.Network
		}
		tx, err := p.fetchTransactionWithRetry(ctx, rpc, pt.TxHash)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if perr := p.store.InsertParkedTransaction(ctx, network, contract.ID, pt.TxHash, err.Error()); perr != nil {
				return fmt.Errorf("re-park transaction %s: %w", pt.TxHash, perr)
			}
			p.metrics.AddParkedTransaction(network)
			continue
		}
		if tx != nil {
			inv := p.invocationFromTx(pt.TxHash, contract.ID, network, tx, nil)
			if err := p.store.BatchInsertInvocations(ctx, []Invocation{inv}); err != nil {
				return fmt.Errorf("store requeued invocation %s: %w", pt.TxHash, err)
			}
		}
		if err := p.store.ResolveParkedTransaction(ctx, network, pt.TxHash); err != nil {
			return fmt.Errorf("resolve parked transaction %s: %w", pt.TxHash, err)
		}
		p.log.Info("requeued transaction indexed", "tx_hash", pt.TxHash, "contract_id", contract.ID)
	}
	return nil
}

// maxRequeuedPerPass bounds how many requeued transactions one pass retries
// per contract, so a large requeue cannot stall forward indexing.
const maxRequeuedPerPass = 50

// Transaction fetch retry policy (issue #780).
const (
	txFetchMaxAttempts = 5
	txFetchBaseDelay   = 100 * time.Millisecond
	txFetchMaxDelay    = 5 * time.Second
)

// isPermanentError reports whether a getTransaction error will not go away on
// retry: the node does not know the hash, or rejected the request as
// malformed. Everything else (timeouts, resets, 5xx, rate limits) is treated
// as transient.
func isPermanentError(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	for _, marker := range []string{"404", "not found", "malformed", "invalid hash", "invalid params", "-32602"} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

// fetchTransactionWithRetry fetches a transaction with bounded exponential
// backoff and jitter. Permanent errors are returned at once.
func (p *Poller) fetchTransactionWithRetry(ctx context.Context, rpc RPCClient, txHash string) (*TransactionResult, error) {
	var lastErr error
	for attempt := 1; attempt <= txFetchMaxAttempts; attempt++ {
		tx, err := rpc.GetTransaction(ctx, txHash)
		if err == nil {
			return tx, nil
		}
		lastErr = err
		if isPermanentError(err) {
			return nil, fmt.Errorf("permanent error fetching transaction %s: %w", txHash, err)
		}
		if attempt == txFetchMaxAttempts {
			break
		}
		delay := txFetchBaseDelay << (attempt - 1)
		if delay > txFetchMaxDelay {
			delay = txFetchMaxDelay
		}
		// Full jitter in [delay/2, delay].
		sleep := delay/2 + time.Duration(rand.Int64N(int64(delay/2)+1))
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(sleep):
		}
	}
	return nil, fmt.Errorf("exhausted retries for transaction %s: %w", txHash, lastErr)
}
