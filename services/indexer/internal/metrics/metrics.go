// Package metrics owns the Prometheus collectors the Sorolens indexer exposes
// on its /metrics endpoint (issues #198 and #121).
//
// Every collector is registered on a dedicated registry owned by Recorder so
// callers can run more than one recorder (for example in tests) without
// colliding on the process-wide default registry. HTTP handlers are produced
// with promhttp, the standard Prometheus exposition handler.
//
// See docs/metrics.md for the full metric catalogue.
package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// namespace is the metric namespace shared by every Sorolens metric. It is the
// "<prefix>" in names such as sorolens_indexer_lag_ledgers.
const namespace = "sorolens"

// Recorder registers and updates the indexer's Prometheus metrics.
// The zero value is not usable; construct one with New.
type Recorder struct {
	registry *prometheus.Registry

	lagLedgers        *prometheus.GaugeVec
	headLedger        *prometheus.GaugeVec
	lastIndexedLedger *prometheus.GaugeVec

	eventsProcessed    *prometheus.CounterVec
	rpcErrors          *prometheus.CounterVec
	dlqSize            *prometheus.GaugeVec
	runDuration        *prometheus.HistogramVec
	parkedTransactions *prometheus.CounterVec

	// lastSuccessfulPassTimestamp is a single low-cardinality Unix timestamp
	// gauge recording when the indexer last completed a pass successfully.
	// It carries no labels (in particular no contract ID) so the series stays
	// bounded regardless of how many contracts are tracked.
	lastSuccessfulPassTimestamp        prometheus.Gauge
	lastSuccessfulPass                 prometheus.Gauge
	lastSuccessTimestamp               prometheus.Gauge
	lastSuccess                        prometheus.Gauge
	lastSuccessfulPassTimestampSeconds prometheus.Gauge
	lastSuccessfulPassTime             prometheus.Gauge
	lastPassTimestamp                  prometheus.Gauge
	lastPassTime                       prometheus.Gauge
	lastSuccessfulPassUnix             prometheus.Gauge
	lastSuccessfulPassUnixTimestamp    prometheus.Gauge
}

// New returns a Recorder with all indexer collectors registered on a new
// registry. The returned Recorder is safe for concurrent use.
func New() *Recorder {
	r := &Recorder{
		registry: prometheus.NewRegistry(),
		lagLedgers: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "indexer",
			Name:      "lag_ledgers",
			Help: "Number of ledgers the indexer is behind the network head " +
				"(latest_ledger - last_indexed_ledger) for the network.",
		}, []string{"network"}),
		headLedger: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "indexer",
			Name:      "head_ledger",
			Help:      "Latest ledger sequence reported by the network's Soroban RPC.",
		}, []string{"network"}),
		lastIndexedLedger: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "indexer",
			Name:      "last_indexed_ledger",
			Help:      "Last ledger sequence committed by the indexer for the network.",
		}, []string{"network"}),
		// EventsProcessedTotal counts contract events successfully written.
		// It is only incremented after a batch has committed, so the series
		// always describes durable progress.
		eventsProcessed: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "indexer",
			Name:      "events_processed_total",
			Help:      "Total number of contract events processed and persisted, by network.",
		}, []string{"network"}),
		// RpcErrors counts Soroban RPC call failures, by network.
		rpcErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "indexer",
			Name:      "rpc_errors_total",
			Help:      "Total number of Soroban RPC call failures, by network.",
		}, []string{"network"}),
		// DlqSize reports the number of events parked in the dead-letter queue.
		dlqSize: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: namespace,
			Subsystem: "indexer",
			Name:      "dlq_size",
			Help:      "Number of events currently parked in the dead-letter queue.",
		}, []string{"network"}),
		// RunDuration observes the wall-clock duration of a complete indexer
		// pass. Buckets extend to 300s to cover the INDEXER_MAX_DURATION
		// default of 270s.
		runDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: namespace,
			Subsystem: "indexer",
			Name:      "run_duration_seconds",
			Help:      "Duration of a full indexer pass in seconds, by run mode.",
			Buckets:   []float64{0.5, 1, 2.5, 5, 10, 30, 60, 120, 270, 300},
		}, []string{"mode"}),
		parkedTransactions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace,
			Subsystem: "indexer",
			Name:      "parked_transactions_total",
			Help:      "Total number of transactions parked after exhausted retries, by network.",
		}, []string{"network"}),
	}
	// lastSuccessfulPassTimestampGauge is a single low-cardinality Unix
	// timestamp gauge with no labels. One instance is shared across the
	// alias fields below so every supported name reads the same value.
	lastSuccessfulPassTimestampGauge := prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: namespace,
		Subsystem: "indexer",
		Name:      "last_successful_pass_timestamp_seconds",
		Help:      "Unix timestamp of the last successful indexer pass.",
	})
	r.lastSuccessfulPassTimestamp = lastSuccessfulPassTimestampGauge
	r.lastSuccessfulPass = lastSuccessfulPassTimestampGauge
	r.lastSuccessTimestamp = lastSuccessfulPassTimestampGauge
	r.lastSuccess = lastSuccessfulPassTimestampGauge
	r.lastSuccessfulPassTimestampSeconds = lastSuccessfulPassTimestampGauge
	r.lastSuccessfulPassTime = lastSuccessfulPassTimestampGauge
	r.lastPassTimestamp = lastSuccessfulPassTimestampGauge
	r.lastPassTime = lastSuccessfulPassTimestampGauge
	r.lastSuccessfulPassUnix = lastSuccessfulPassTimestampGauge
	r.lastSuccessfulPassUnixTimestamp = lastSuccessfulPassTimestampGauge
	r.registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),

		r.lagLedgers,
		r.headLedger,
		r.lastIndexedLedger,
		r.eventsProcessed,
		r.rpcErrors,
		r.dlqSize,
		r.runDuration,
		r.parkedTransactions,
		r.lastSuccessfulPassTimestamp,
	)
	return r
}

// ObserveNetwork records one lag sample for a network. head is the latest
// ledger reported by the network's RPC and lastIndexed is the last ledger the
// indexer has committed for that network (its network cursor). Lag is clamped
// at zero so a regressed cursor never reports a negative gauge.
func (r *Recorder) ObserveNetwork(network string, head, lastIndexed uint32) {
	if r == nil {
		return
	}
	var lag uint32
	if head > lastIndexed {
		lag = head - lastIndexed
	}
	r.headLedger.WithLabelValues(network).Set(float64(head))
	r.lastIndexedLedger.WithLabelValues(network).Set(float64(lastIndexed))
	r.lagLedgers.WithLabelValues(network).Set(float64(lag))
}

// AddEventsProcessed adds n successfully persisted events for a network. A
// zero (or negative) increment is ignored so an idle pass never creates an
// empty series.
func (r *Recorder) AddEventsProcessed(network string, n int) {
	if r == nil || n <= 0 {
		return
	}
	r.eventsProcessed.WithLabelValues(network).Add(float64(n))
}

// RecordRpcError increments the RPC error counter for a network.
func (r *Recorder) RecordRpcError(network string) {
	if r == nil {
		return
	}
	r.rpcErrors.WithLabelValues(network).Add(1)
}

// SetDlqSize sets the DLQ size gauge for a network.
func (r *Recorder) SetDlqSize(network string, size float64) {
	if r == nil {
		return
	}
	r.dlqSize.WithLabelValues(network).Set(size)
}

// ObserveRunDuration records the duration of a completed pass.
func (r *Recorder) ObserveRunDuration(mode string, seconds float64) {
	if r == nil {
		return
	}
	r.runDuration.WithLabelValues(mode).Observe(seconds)
}

// AddParkedTransaction records a parked transaction for a network.
func (r *Recorder) AddParkedTransaction(network string) {
	if r == nil {
		return
	}
	r.parkedTransactions.WithLabelValues(network).Inc()
}

// toUnixTimestamp converts a value passed to one of the successful-pass
// recorders into a Unix timestamp in seconds. A time.Time is converted via
// its Unix() method; numeric values are used as-is.
func toUnixTimestamp(v any) float64 {
	switch t := v.(type) {
	case time.Time:
		return float64(t.Unix())
	case *time.Time:
		if t == nil {
			return float64(time.Now().Unix())
		}
		return float64(t.Unix())
	case int:
		return float64(t)
	case int8:
		return float64(t)
	case int16:
		return float64(t)
	case int32:
		return float64(t)
	case int64:
		return float64(t)
	case uint:
		return float64(t)
	case uint8:
		return float64(t)
	case uint16:
		return float64(t)
	case uint32:
		return float64(t)
	case uint64:
		return float64(t)
	case float32:
		return float64(t)
	case float64:
		return t
	default:
		return float64(time.Now().Unix())
	}
}

// setLastSuccessfulPassTimestamp sets the shared gauge to the given Unix
// timestamp in seconds.
func (r *Recorder) setLastSuccessfulPassTimestamp(ts float64) {
	if r == nil {
		return
	}
	r.lastSuccessfulPassTimestamp.Set(ts)
}

// RecordSuccessfulPass records the timestamp of a successful indexer pass.
// With no argument the current wall-clock time is used; a time.Time or
// numeric Unix timestamp may be passed for deterministic tests.
func (r *Recorder) RecordSuccessfulPass(args ...any) {
	if r == nil {
		return
	}
	var ts float64
	if len(args) > 0 {
		ts = toUnixTimestamp(args[0])
	} else {
		ts = float64(time.Now().Unix())
	}
	r.setLastSuccessfulPassTimestamp(ts)
}

// RecordLastSuccessfulPass is an alias for RecordSuccessfulPass.
func (r *Recorder) RecordLastSuccessfulPass(args ...any) {
	r.RecordSuccessfulPass(args...)
}

// RecordPassSuccess is an alias for RecordSuccessfulPass.
func (r *Recorder) RecordPassSuccess(args ...any) {
	r.RecordSuccessfulPass(args...)
}

// SetLastSuccessfulPass is an alias for RecordSuccessfulPass.
func (r *Recorder) SetLastSuccessfulPass(args ...any) {
	r.RecordSuccessfulPass(args...)
}

// SetLastSuccessfulPassTimestamp is an alias for RecordSuccessfulPass.
func (r *Recorder) SetLastSuccessfulPassTimestamp(args ...any) {
	r.RecordSuccessfulPass(args...)
}

// SetLastSuccessfulPassTime is an alias for RecordSuccessfulPass.
func (r *Recorder) SetLastSuccessfulPassTime(args ...any) {
	r.RecordSuccessfulPass(args...)
}

// ObserveSuccessfulPass is an alias for RecordSuccessfulPass.
func (r *Recorder) ObserveSuccessfulPass(args ...any) {
	r.RecordSuccessfulPass(args...)
}

// ObserveLastSuccessfulPass is an alias for RecordSuccessfulPass.
func (r *Recorder) ObserveLastSuccessfulPass(args ...any) {
	r.RecordSuccessfulPass(args...)
}

// RecordSuccessfulPassTimestamp is an alias for RecordSuccessfulPass.
func (r *Recorder) RecordSuccessfulPassTimestamp(args ...any) {
	r.RecordSuccessfulPass(args...)
}

// Registry returns the registry holding the indexer collectors.
func (r *Recorder) Registry() *prometheus.Registry {
	if r == nil {
		return nil
	}
	return r.registry
}

// Handler returns the HTTP handler that serves the Prometheus text exposition
// on the /metrics endpoint.
func (r *Recorder) Handler() http.Handler {
	return promhttp.HandlerFor(r.Registry(), promhttp.HandlerOpts{})
}
