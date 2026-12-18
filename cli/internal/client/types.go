package client

import "time"

// Contract mirrors the API contract response.
type Contract struct {
	ID                 string     `json:"id"`
	Network            string     `json:"network"`
	Label              string     `json:"label"`
	WasmHash           string     `json:"wasm_hash"`
	CreatedAtLedger    int64      `json:"created_at_ledger"`
	BackfillCompleteAt *time.Time `json:"backfill_complete_at"`
	Status             string     `json:"status"`
	AddedAt            time.Time  `json:"added_at"`
	// TrackingPreset is the preset type applied when the contract was tracked
	// (e.g. "dex", "lending", "stablecoin"). Empty when no preset was selected.
	TrackingPreset string `json:"tracking_preset,omitempty"`
}

// Label mirrors the API label response.
type Label struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Scope string `json:"scope"`
}

// Event mirrors the API event response.
type Event struct {
	ID               string    `json:"id"`
	ContractID       string    `json:"contract_id"`
	Ledger           uint32    `json:"ledger"`
	LedgerClosedAt   time.Time `json:"ledger_closed_at"`
	TxHash           string    `json:"tx_hash"`
	Type             string    `json:"type"`
	TopicXDR         []string  `json:"topic_xdr"`
	ValueXDR         string    `json:"value_xdr"`
	TopicDecoded     []any     `json:"topic_decoded"`
	ValueDecoded     any       `json:"value_decoded"`
	InSuccessfulCall bool      `json:"in_successful_call"`
}

// StorageEntry mirrors the API storage entry response.
type StorageEntry struct {
	ContractID         string    `json:"contract_id"`
	KeyXDR             string    `json:"key_xdr"`
	KeyDecoded         any       `json:"key_decoded"`
	ValueXDR           string    `json:"value_xdr"`
	ValueDecoded       any       `json:"value_decoded"`
	Durability         string    `json:"durability"`
	LiveUntilLedger    int64     `json:"live_until_ledger"`
	LastModifiedLedger int64     `json:"last_modified_ledger"`
	Status             string    `json:"status"`
	LastSeenAt         time.Time `json:"last_seen_at"`
}

// Invocation mirrors the API invocation response.
type Invocation struct {
	TxHash             string         `json:"tx_hash"`
	ContractID         string         `json:"contract_id"`
	Ledger             uint32         `json:"ledger"`
	LedgerClosedAt     time.Time      `json:"ledger_closed_at"`
	Status             string         `json:"status"`
	FunctionName       string         `json:"function_name"`
	ArgsDecoded        map[string]any `json:"args_decoded"`
	ResultDecoded      any            `json:"result_decoded"`
	ResultXDR          string         `json:"result_xdr"`
	ResourceFeeCharged int64          `json:"resource_fee_charged"`
	CPUInsn            int64          `json:"cpu_insn"`
	MemByte            int64          `json:"mem_byte"`
	LedgerReadByte     int64          `json:"ledger_read_byte"`
	LedgerWriteByte    int64          `json:"ledger_write_byte"`
	ApplicationOrder   int            `json:"application_order"`
	FailureCategory    string         `json:"failure_category,omitempty"`
	FailureCode        string         `json:"failure_code,omitempty"`
}

// InvocationDetail mirrors GET /api/v1/contracts/{id}/invocations/{tx_hash}:
// the invocation plus the events its transaction emitted.
type InvocationDetail struct {
	Invocation
	Events []Event `json:"events"`
}

// InvocationTrace mirrors the parts of GET /api/v1/invocations/{tx_hash}/trace
// the CLI needs. Root.ContractID is empty when the transaction has call edges
// but no invocation row.
type InvocationTrace struct {
	TxHash  string `json:"tx_hash"`
	Status  string `json:"status"`
	Network string `json:"network"`
	Ledger  uint32 `json:"ledger"`
	Root    *struct {
		ContractID   string `json:"contract_id"`
		FunctionName string `json:"function_name"`
	} `json:"root"`
}

// GlobalStats mirrors the API global stats response.
type GlobalStats struct {
	TrackedContracts    int64 `json:"tracked_contracts"`
	TotalEvents         int64 `json:"total_events"`
	TotalInvocations    int64 `json:"total_invocations"`
	TotalStorageEntries int64 `json:"total_storage_entries"`
}

// ContractStats mirrors the API contract stats response.
type ContractStats struct {
	EventCount            int64  `json:"event_count"`
	InvocationCount       int64  `json:"invocation_count"`
	StorageCount          int64  `json:"storage_count"`
	LastSyncedLedger      uint32 `json:"last_synced_ledger"`
	WindowEventCount      int64  `json:"window_event_count"`
	WindowInvocationCount int64  `json:"window_invocation_count"`
	WindowDuration        string `json:"window_duration"`
}

// EventsResponse wraps the paginated events API response.
type EventsResponse struct {
	Events     []Event `json:"events"`
	NextCursor string  `json:"next_cursor"`
}

// StorageResponse wraps the paginated storage API response.
type StorageResponse struct {
	Storage    []StorageEntry `json:"storage"`
	NextCursor string         `json:"next_cursor"`
}

// ContractsResponse wraps the paginated contracts API response.
type ContractsResponse struct {
	Contracts  []Contract `json:"contracts"`
	NextCursor string     `json:"next_cursor"`
}

// InvocationsResponse wraps the paginated invocations API response.
type InvocationsResponse struct {
	Invocations []Invocation `json:"invocations"`
	NextCursor  string       `json:"next_cursor"`
}

// ContractAlert mirrors the watchdog alert response.
type ContractAlert struct {
	ContractID string    `json:"contract_id"`
	Severity   string    `json:"severity"`
	Message    string    `json:"message"`
	Ledger     int64     `json:"ledger"`
	TxHash     string    `json:"tx_hash"`
	Timestamp  time.Time `json:"timestamp"`
}

// AlertsResponse wraps the watchdog alerts API response.
type AlertsResponse struct {
	Alerts []ContractAlert `json:"alerts"`
}

// MonitoredContract mirrors the API watchdog monitored-contract response.
type MonitoredContract struct {
	ContractID    string     `json:"contract_id"`
	Network       string     `json:"network"`
	Name          string     `json:"name"`
	Owner         string     `json:"owner"`
	Status        string     `json:"status"`
	LastCheck     *time.Time `json:"last_check"`
	CheckInterval int64      `json:"check_interval"`
	RegisteredAt  time.Time  `json:"registered_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// StreamMessage mirrors a single server-sent event emitted by the
// /api/v1/stream/events endpoint. Type is one of "connected", "event" or
// "alert"; exactly one of Event or Alert is populated for those cases.
type StreamMessage struct {
	Type       string `json:"type"`
	ContractID string `json:"contract_id,omitempty"`
	Event      *Event `json:"event,omitempty"`
	Alert      any    `json:"alert,omitempty"`
	Message    string `json:"message,omitempty"`
}

// SorolensError carries the error envelope returned by the API on non-2xx responses.
type SorolensError struct {
	Code      string
	Message   string
	RequestID string
	Status    int
}

func (e *SorolensError) Error() string {
	return e.Message
}

// ContractReport mirrors the API report response for a contract's monthly SLA.
type ContractReport struct {
	ContractID           string     `json:"contract_id"`
	Month                string     `json:"month"`
	UptimePct            float64    `json:"uptime_pct"`
	TotalChecks          int64      `json:"total_checks"`
	HealthyChecks        int64      `json:"healthy_checks"`
	Incidents            int64      `json:"incidents"`
	MTTRSeconds          float64    `json:"mttr_seconds"`
	TotalDowntimeSeconds float64    `json:"total_downtime_seconds"`
	LongestOutageSeconds float64    `json:"longest_outage_seconds"`
	OngoingOutage        bool       `json:"ongoing_outage"`
	CriticalAlerts       int64      `json:"critical_alerts"`
	WarningAlerts        int64      `json:"warning_alerts"`
	InfoAlerts           int64      `json:"info_alerts"`
	TotalAlerts          int64      `json:"total_alerts"`
	FirstCheck           *time.Time `json:"first_check"`
	LastCheck            *time.Time `json:"last_check"`
	Signed               bool       `json:"signed"`
	Signature            string     `json:"signature,omitempty"`
	SignatureAlgorithm   string     `json:"signature_algorithm,omitempty"`
	SamplingNote         string     `json:"sampling_note,omitempty"`
}

// ContractSnapshot mirrors the API contract storage snapshot at a historical ledger.
type ContractSnapshot struct {
	ContractID         string         `json:"contract_id"`
	Network            string         `json:"network"`
	Ledger             uint32         `json:"ledger"`
	FirstTrackedLedger uint32         `json:"first_tracked_ledger"`
	Storage            []StorageEntry `json:"storage"`
	LastEvent          *Event         `json:"last_event"`
}

// CompareVolumePoint is one hourly event-volume bucket in a comparison.
type CompareVolumePoint struct {
	Timestamp string `json:"timestamp"` // RFC3339 UTC hour start
	Count     int64  `json:"count"`
}

// CompareContractEntry is one contract's metrics from GET /api/v1/compare.
type CompareContractEntry struct {
	ID               string               `json:"id"`
	Network          string               `json:"network"`
	Label            string               `json:"label"`
	Status           string               `json:"status"`
	Tracked          bool                 `json:"tracked"`
	HasData          bool                 `json:"has_data"`
	EventCount       int64                `json:"event_count"`
	InvocationCount  int64                `json:"invocation_count"`
	AvgCPU           float64              `json:"avg_cpu"`
	AvgFee           float64              `json:"avg_fee"`
	HealthScore      *int32               `json:"health_score"`
	LastSyncedLedger uint32               `json:"last_synced_ledger"`
	EventVolume      []CompareVolumePoint `json:"event_volume"`
	// Error is set when this contract's lookups failed while the rest of the
	// comparison succeeded. One bad contract never fails the whole request.
	Error string `json:"error,omitempty"`
}

// CompareResponse mirrors GET /api/v1/compare.
type CompareResponse struct {
	Window    string                 `json:"window"`
	Contracts []CompareContractEntry `json:"contracts"`
}

// InvocationWindowStats aggregates invocation outcomes for one window.
type InvocationWindowStats struct {
	InvocationCount   int64   `json:"invocation_count"`
	FailedInvocations int64   `json:"failed_invocations"`
	FailureRate       float64 `json:"failure_rate"`
	AvgFee            float64 `json:"avg_fee"`
	P95Fee            float64 `json:"p95_fee"`
	AvgCPU            float64 `json:"avg_cpu"`
	P95CPU            float64 `json:"p95_cpu"`
}

// ContractInvocationStats mirrors GET /api/v1/contracts/{id}/invocations/stats.
type ContractInvocationStats struct {
	Windows map[string]InvocationWindowStats `json:"windows"`
}

// ContractSnapshotExport mirrors the portable contract snapshot export document.
type ContractSnapshotExport struct {
	SchemaVersion int            `json:"schema_version"`
	ContractID    string         `json:"contract_id"`
	Network       string         `json:"network"`
	Ledger        uint32         `json:"ledger"`
	Metadata      Contract       `json:"metadata"`
	Storage       []StorageEntry `json:"storage"`
	Events        []Event        `json:"events"`
	Summary       any            `json:"summary"`
}
