package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/sorolens/sorolens/apps/api/internal/cursor"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sorolens/sorolens/apps/api/failurecategory"
	"github.com/sorolens/sorolens/apps/api/internal/forecast"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

// ---- response types ---------------------------------------------------------

type contractResponse struct {
	ID                 string     `json:"id"`
	Network            string     `json:"network"`
	Label              string     `json:"label"`
	WasmHash           string     `json:"wasm_hash"`
	CreatedAtLedger    int64      `json:"created_at_ledger"`
	BackfillCompleteAt *time.Time `json:"backfill_complete_at"`
	Status             string     `json:"status"`
	AddedAt            time.Time  `json:"added_at"`
	Tags               []string   `json:"tags"`
	// TrackingPreset is the preset type applied when the contract was tracked
	// (e.g. "dex", "lending", "stablecoin"). Empty when no preset was selected.
	TrackingPreset string `json:"tracking_preset,omitempty"`
	// Backfill reports new-contract backfill progress on the detail endpoint.
	// It is absent until the indexer has started the backfill.
	Backfill *contractBackfillResponse `json:"backfill,omitempty"`
	// Token is enriched token metadata for Stellar Asset Contracts (SAC) or tokens.
	Token *tokenMetadataResponse `json:"token,omitempty"`
}

type tokenMetadataResponse struct {
	AssetCode string `json:"asset_code"`
	Issuer    string `json:"issuer"`
	Decimals  uint32 `json:"decimals"`
	Symbol    string `json:"symbol"`
	Name      string `json:"name"`
}

func tokenMetadataFromStore(t *store.TokenMetadata) *tokenMetadataResponse {
	if t == nil {
		return nil
	}
	return &tokenMetadataResponse{
		AssetCode: t.AssetCode,
		Issuer:    t.Issuer,
		Decimals:  t.Decimals,
		Symbol:    t.Symbol,
		Name:      t.Name,
	}
}

// contractBackfillResponse is the progress of a contract's backfill, which the
// indexer scans from newest_ledger down to oldest_ledger.
type contractBackfillResponse struct {
	OldestLedger int64      `json:"oldest_ledger"`
	NewestLedger int64      `json:"newest_ledger"`
	NextLedger   int64      `json:"next_ledger"`
	LedgersTotal int64      `json:"ledgers_total"`
	LedgersDone  int64      `json:"ledgers_done"`
	Percent      float64    `json:"percent"`
	StartedAt    time.Time  `json:"started_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	CompletedAt  *time.Time `json:"completed_at"`
}

func contractBackfillFromStore(b *store.BackfillProgress) *contractBackfillResponse {
	if b == nil {
		return nil
	}
	return &contractBackfillResponse{
		OldestLedger: b.OldestLedger,
		NewestLedger: b.NewestLedger,
		NextLedger:   b.NextLedger,
		LedgersTotal: b.LedgersTotal(),
		LedgersDone:  b.LedgersDone(),
		Percent:      b.Percent(),
		StartedAt:    b.StartedAt,
		UpdatedAt:    b.UpdatedAt,
		CompletedAt:  b.CompletedAt,
	}
}

type contractTagsResponse struct {
	ContractID string   `json:"contract_id"`
	Tags       []string `json:"tags"`
}

type contractListResponse struct {
	ID             string     `json:"id"`
	Network        string     `json:"network"`
	Label          string     `json:"label"`
	WasmHash       string     `json:"wasm_hash"`
	Status         string     `json:"status"`
	AddedAt        time.Time  `json:"added_at"`
	LastActivityAt *time.Time `json:"last_activity_at"`
	// Always present, empty when the contract carries no tags, so a client
	// can render the list without a null check.
	Tags []string `json:"tags"`
	// TrackingPreset is the preset type applied when the contract was tracked.
	// Empty when no preset was selected.
	TrackingPreset string `json:"tracking_preset,omitempty"`
	// Token is enriched token metadata for Stellar Asset Contracts (SAC) or tokens.
	Token *tokenMetadataResponse `json:"token,omitempty"`
}

type eventResponse struct {
	ID               string    `json:"id"`
	ContractID       string    `json:"contract_id"`
	Network          string    `json:"network"`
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

type ResourceUtilisation struct {
	CPUInstructionsRatio float64 `json:"cpu_instructions_ratio"`
	MemoryBytesRatio     float64 `json:"memory_bytes_ratio"`
	LedgerReadByteRatio  float64 `json:"ledger_read_byte_ratio"`
	LedgerWriteByteRatio float64 `json:"ledger_write_byte_ratio"`
	MaxRatio             float64 `json:"max_ratio"`
	NearLimit            bool    `json:"near_limit"`
}

type invocationResponse struct {
	TxHash             string               `json:"tx_hash"`
	ContractID         string               `json:"contract_id"`
	Network            string               `json:"network"`
	Ledger             uint32               `json:"ledger"`
	LedgerClosedAt     time.Time            `json:"ledger_closed_at"`
	Status             string               `json:"status"`
	FunctionName       string               `json:"function_name"`
	ArgsDecoded        map[string]any       `json:"args_decoded"`
	ResultDecoded      any                  `json:"result_decoded"`
	ResultXDR          string               `json:"result_xdr"`
	ResourceFeeCharged int64                `json:"resource_fee_charged"`
	CPUInsn            int64                `json:"cpu_insn"`
	MemByte            int64                `json:"mem_byte"`
	LedgerReadByte     int64                `json:"ledger_read_byte"`
	LedgerWriteByte    int64                `json:"ledger_write_byte"`
	ApplicationOrder   int                  `json:"application_order"`
	Utilisation        *ResourceUtilisation `json:"utilisation,omitempty"`
	// FailureCategory and FailureCode are set only on classified FAILED
	// invocations (issue #806) and omitted otherwise.
	FailureCategory string `json:"failure_category,omitempty"`
	FailureCode     string `json:"failure_code,omitempty"`
	// Fee breakdown (issue #805). All fields are in stroops. Nil when the
	// indexer has not yet populated them (rows indexed before this feature).
	InclusionFee          *int64 `json:"inclusion_fee,omitempty"`
	ResourceFee           *int64 `json:"resource_fee,omitempty"`
	ResourceFeeRefundable *int64 `json:"resource_fee_refundable,omitempty"`
	FeeRefund             *int64 `json:"fee_refund,omitempty"`
}

type invocationDetailResponse struct {
	invocationResponse
	Events []eventResponse `json:"events"`
}

type storageEntryResponse struct {
	ContractID         string    `json:"contract_id"`
	Network            string    `json:"network"`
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

type contractStatsResponse struct {
	EventCount            int64  `json:"event_count"`
	InvocationCount       int64  `json:"invocation_count"`
	StorageCount          int64  `json:"storage_count"`
	LastSyncedLedger      uint32 `json:"last_synced_ledger"`
	WindowEventCount      int64  `json:"window_event_count"`
	WindowInvocationCount int64  `json:"window_invocation_count"`
	WindowDuration        string `json:"window_duration"`
}

type invocationWindowStatsResponse struct {
	InvocationCount   int64   `json:"invocation_count"`
	FailedInvocations int64   `json:"failed_invocations"`
	FailureRate       float64 `json:"failure_rate"`
	AvgFee            float64 `json:"avg_fee"`
	P95Fee            float64 `json:"p95_fee"`
	AvgCPU            float64 `json:"avg_cpu"`
	P95CPU            float64 `json:"p95_cpu"`
	// FailuresByCategory lists every failure category, zero included
	// (issue #806).
	FailuresByCategory map[string]int64 `json:"failures_by_category"`
	// Fee breakdown aggregates (issue #805). All values are in stroops.
	AvgInclusionFee float64 `json:"avg_inclusion_fee"`
	P95InclusionFee float64 `json:"p95_inclusion_fee"`
	AvgResourceFee  float64 `json:"avg_resource_fee"`
	P95ResourceFee  float64 `json:"p95_resource_fee"`
	TotalFeeRefund  float64 `json:"total_fee_refund"`
}

type contractInvocationStatsResponse struct {
	Windows map[string]invocationWindowStatsResponse `json:"windows"`
}

// ---- helpers ----------------------------------------------------------------

// MaxPageSize is the upper bound on page sizes for list endpoints (issue #776).
// Limits exceeding MaxPageSize are clamped to this value to prevent unbounded queries.
const MaxPageSize = 200

// DefaultPageSize is the default number of items returned by paginated list endpoints when ?limit is omitted.
const DefaultPageSize = 50

var validContractStatuses = map[string]bool{
	"pending":     true,
	"active":      true,
	"backfilling": true,
	"error":       true,
	"paused":      true,
}

var validInvocationStatuses = map[string]bool{
	"SUCCESS":   true,
	"FAILED":    true,
	"NOT_FOUND": true,
}

// failureCategoryParam parses the optional ?failure_category filter (issue
// #806). Matching is case-insensitive, like ?status. ok is false for a value
// outside failurecategory.All.
func failureCategoryParam(r *http.Request) (string, bool) {
	v := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("failure_category")))
	if v == "" {
		return "", true
	}
	c, ok := failurecategory.Parse(v)
	return string(c), ok
}

// failureCategoryError is the 422 message for an invalid ?failure_category.
func failureCategoryError() string {
	names := make([]string, 0, len(failurecategory.All()))
	for _, c := range failurecategory.All() {
		names = append(names, string(c))
	}
	return "failure_category must be one of: " + strings.Join(names, ", ")
}

var validDurabilities = map[string]bool{
	"temporary":  true,
	"persistent": true,
	"instance":   true,
}

var validStorageStatuses = map[string]bool{
	"live":     true,
	"archived": true,
	"deleted":  true,
}

var validAlertSeverities = map[string]string{
	"info":     "Info",
	"warning":  "Warning",
	"critical": "Critical",
}

// pageLimit reads the ?limit query parameter with def as the default,
// clamping to MaxPageSize.
func pageLimit(r *http.Request, def int) int {
	return pageLimitClamped(r, def, MaxPageSize)
}

// pageLimitClamped reads the ?limit query parameter with def as the default,
// clamping to max.
func pageLimitClamped(r *http.Request, def, max int) int {
	n := intQuery(r, "limit", def)
	if max > 0 && n > max {
		return max
	}
	return n
}

// parseLedgerParam reads an optional positive integer query parameter representing
// a ledger sequence. It returns ok=true when present and valid, or an error if malformed.
func parseLedgerParam(r *http.Request, key string) (uint32, bool, error) {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return 0, false, nil
	}
	n, err := strconv.ParseUint(v, 10, 32)
	if err != nil || n < 1 {
		return 0, true, fmt.Errorf("%s must be a positive integer", key)
	}
	return uint32(n), true, nil
}

func intQuery(r *http.Request, key string, def int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return def
	}
	return n
}

func uint32Query(r *http.Request, key string) uint32 {
	v := r.URL.Query().Get(key)
	if v == "" {
		return 0
	}
	n, _ := strconv.ParseUint(v, 10, 32)
	return uint32(n)
}

// networkParam reads the optional ?network= filter. It returns ("", true) when
// the parameter is absent or empty, and ok=false when the value is not a
// recognized network.
func networkParam(r *http.Request) (string, bool) {
	v := strings.TrimSpace(r.URL.Query().Get("network"))
	if v == "" || v == "all" {
		return "", true
	}
	if !validNetworks[v] {
		return "", false
	}
	return v, true
}

// contractSortParam reads the optional ?sort= and ?dir= filters for the
// contracts list. Unknown sort columns and directions are rejected so the
// handler can respond 422 instead of silently falling back to the default.
func contractSortParam(r *http.Request) (sort, dir string, ok bool) {
	sort = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort")))
	dir = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("dir")))
	if sort != "" && !store.ValidContractSort(sort) {
		return "", "", false
	}
	if dir != "" && dir != "asc" && dir != "desc" {
		return "", "", false
	}
	return sort, dir, true
}

func contractFromStore(c store.Contract) contractResponse {
	tags := c.Tags
	if tags == nil {
		tags = []string{}
	}
	return contractResponse{
		ID:                 c.ID,
		Network:            c.Network,
		Label:              c.Label,
		WasmHash:           c.WasmHash,
		CreatedAtLedger:    c.CreatedAtLedger,
		BackfillCompleteAt: c.BackfillCompleteAt,
		Status:             c.Status,
		AddedAt:            c.AddedAt,
		Tags:               tags,
		TrackingPreset:     c.TrackingPreset,
		Backfill:           contractBackfillFromStore(c.Backfill),
		Token:              tokenMetadataFromStore(c.Token),
	}
}

func contractListFromStore(c store.Contract) contractListResponse {
	tags := c.Tags
	if tags == nil {
		tags = []string{}
	}
	return contractListResponse{
		ID:             c.ID,
		Network:        c.Network,
		Label:          c.Label,
		WasmHash:       c.WasmHash,
		Status:         c.Status,
		AddedAt:        c.AddedAt,
		LastActivityAt: c.LastActivityAt,
		Tags:           tags,
		TrackingPreset: c.TrackingPreset,
		Token:          tokenMetadataFromStore(c.Token),
	}
}

func eventFromStore(e store.Event) eventResponse {
	return eventResponse{
		ID:               e.ID,
		ContractID:       e.ContractID,
		Network:          e.Network,
		Ledger:           e.Ledger,
		LedgerClosedAt:   e.LedgerClosedAt,
		TxHash:           e.TxHash,
		Type:             e.Type,
		TopicXDR:         e.TopicXDR,
		ValueXDR:         e.ValueXDR,
		TopicDecoded:     e.TopicDecoded,
		ValueDecoded:     e.ValueDecoded,
		InSuccessfulCall: e.InSuccessfulCall,
	}
}

func computeInvocationUtilisation(cpu, mem, read, write int64) *ResourceUtilisation {
	const (
		maxCPU   = 100000000.0
		maxMem   = 41943040.0
		maxRead  = 200000.0
		maxWrite = 100000.0
	)
	cpuRatio := float64(cpu) / maxCPU
	memRatio := float64(mem) / maxMem
	readRatio := float64(read) / maxRead
	writeRatio := float64(write) / maxWrite

	maxRatio := cpuRatio
	if memRatio > maxRatio {
		maxRatio = memRatio
	}
	if readRatio > maxRatio {
		maxRatio = readRatio
	}
	if writeRatio > maxRatio {
		maxRatio = writeRatio
	}

	return &ResourceUtilisation{
		CPUInstructionsRatio: cpuRatio,
		MemoryBytesRatio:     memRatio,
		LedgerReadByteRatio:  readRatio,
		LedgerWriteByteRatio: writeRatio,
		MaxRatio:             maxRatio,
		NearLimit:            maxRatio >= 0.85,
	}
}

func invocationFromStore(inv store.Invocation) invocationResponse {
	return invocationResponse{
		TxHash:                inv.TxHash,
		ContractID:            inv.ContractID,
		Network:               inv.Network,
		Ledger:                inv.Ledger,
		LedgerClosedAt:        inv.LedgerClosedAt,
		Status:                inv.Status,
		FunctionName:          inv.FunctionName,
		ArgsDecoded:           inv.ArgsDecoded,
		ResultDecoded:         inv.ResultDecoded,
		ResultXDR:             inv.ResultXDR,
		ResourceFeeCharged:    inv.ResourceFeeCharged,
		CPUInsn:               inv.CPUInsn,
		MemByte:               inv.MemByte,
		LedgerReadByte:        inv.LedgerReadByte,
		LedgerWriteByte:       inv.LedgerWriteByte,
		ApplicationOrder:      inv.ApplicationOrder,
		Utilisation:           computeInvocationUtilisation(inv.CPUInsn, inv.MemByte, inv.LedgerReadByte, inv.LedgerWriteByte),
		FailureCategory:       inv.FailureCategory,
		FailureCode:           inv.FailureCode,
		InclusionFee:          inv.InclusionFee,
		ResourceFee:           inv.ResourceFee,
		ResourceFeeRefundable: inv.ResourceFeeRefundable,
		FeeRefund:             inv.FeeRefund,
	}
}

func storageEntryFromStore(se store.StorageEntry) storageEntryResponse {
	return storageEntryResponse{
		ContractID:         se.ContractID,
		Network:            se.Network,
		KeyXDR:             se.KeyXDR,
		KeyDecoded:         se.KeyDecoded,
		ValueXDR:           se.ValueXDR,
		ValueDecoded:       se.ValueDecoded,
		Durability:         se.Durability,
		LiveUntilLedger:    se.LiveUntilLedger,
		LastModifiedLedger: se.LastModifiedLedger,
		Status:             se.Status,
		LastSeenAt:         se.LastSeenAt,
	}
}

var validNetworks = map[string]bool{
	"testnet":    true,
	"mainnet":    true,
	"futurenet":  true,
	"standalone": true,
}

// maxTagLength bounds a user-defined tag. Tags are lowercased and limited to a
// conservative charset so they render predictably and cannot be used to smuggle
// arbitrary text into the dashboard.
const maxTagLength = 32

// invalidTagMessage is the shared 422 message for a malformed tag.
const invalidTagMessage = "tag must be 1-32 characters: lowercase letters, digits, hyphen, or underscore, starting with a letter or digit"

var tagRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// normalizeTag trims surrounding whitespace and lowercases a tag so that
// "Prod" and " prod " are stored and matched as "prod".
func normalizeTag(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// validTag reports whether t is a non-empty, well-formed tag.
func validTag(t string) bool {
	return t != "" && len(t) <= maxTagLength && tagRe.MatchString(t)
}

func validateContractID(id string) bool {
	return len(id) == 56 && strings.HasPrefix(id, "C")
}

// ---- handlers ---------------------------------------------------------------

type registerRequest struct {
	ID      string `json:"id"`
	Network string `json:"network"`
	Label   string `json:"label"`
	Preset  string `json:"preset,omitempty"`
}

// validPresets is the set of preset types the API accepts. It mirrors
// cli/internal/presets.BuiltInPresets but lives here so the API can validate
// without importing the CLI package.
var validPresets = map[string]bool{
	"dex":        true,
	"lending":    true,
	"stablecoin": true,
}

// RegisterContract handles POST /api/v1/contracts.
// When preset is non-empty it must be one of the built-in preset types
// (dex, lending, stablecoin). The preset is stored on the contract row and
// returned in the response so the dashboard and CLI can render type-specific
// filters, function-name chips, and labels.
func (h *Handler) RegisterContract(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "invalid JSON body")
		return
	}
	if !validateContractID(req.ID) {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "id must be a 56-character string starting with 'C'")
		return
	}
	if !validNetworks[req.Network] {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "network must be one of: testnet, mainnet, futurenet, standalone")
		return
	}
	if req.Preset != "" && !validPresets[req.Preset] {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "preset must be one of: dex, lending, stablecoin")
		return
	}

	c := store.Contract{
		ID:             req.ID,
		Network:        req.Network,
		Label:          req.Label,
		TrackingPreset: req.Preset,
		Status:         "pending",
		AddedAt:        time.Now().UTC(),
	}
	if err := h.Store.UpsertContract(r.Context(), c); err != nil {
		h.Logger.Error("upsert contract", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to register contract")
		return
	}
	writeJSON(w, http.StatusCreated, contractFromStore(c))
}

// ListContracts handles GET /api/v1/contracts.
//
// Query params: cursor, limit, network (testnet|mainnet|futurenet), status,
// sort (id|label|network|status|added_at), dir (asc|desc).
func (h *Handler) ListContracts(w http.ResponseWriter, r *http.Request) {
	rawCursor, ok := cursor.Decode(r.URL.Query().Get("cursor"))
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "invalid cursor")
		return
	}
	network, ok := networkParam(r)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "network must be one of: testnet, mainnet, futurenet, standalone")
		return
	}
	sort, dir, ok := contractSortParam(r)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "sort must be one of: id, label, network, status, added_at; dir must be asc or desc")
		return
	}
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && !validContractStatuses[status] {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "status must be one of: pending, active, backfilling, error, paused")
		return
	}
	limit := pageLimit(r, DefaultPageSize)
	tag := normalizeTag(r.URL.Query().Get("tag"))
	if tag != "" && !validTag(tag) {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, invalidTagMessage)
		return
	}
	f := store.ContractFilters{
		Network: network,
		Status:  status,
		Tag:     tag,
		Sort:    sort,
		SortDir: dir,
	}

	contracts, nextRaw, err := h.Store.ListContracts(r.Context(), rawCursor, limit, f)
	if err != nil {
		h.Logger.Error("list contracts", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to list contracts")
		return
	}

	resp := make([]contractListResponse, len(contracts))
	for i, c := range contracts {
		resp[i] = contractListFromStore(c)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contracts":   resp,
		"next_cursor": cursor.Encode(nextRaw),
	})
}

// GetContract handles GET /api/v1/contracts/{id}.
func (h *Handler) GetContract(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	c, err := h.Store.GetContract(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, CodeNotFound, "contract not found")
		return
	}
	if err != nil {
		h.Logger.Error("get contract", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch contract")
		return
	}
	writeJSON(w, http.StatusOK, contractFromStore(c))
}

// DeleteContract handles DELETE /api/v1/contracts/{id}.
//
// Untracking is a soft delete by policy: the contract status flips to
// "paused" while the row and all indexed history are retained. The indexer
// only polls contracts whose status is pending, backfilling or active, so a
// paused contract stops being indexed. Re-registering the contract flips the
// status back to "pending" and resumes tracking. Deleting a contract that is
// already paused is a no-op success; deleting one that was never registered
// returns 404.
func (h *Handler) DeleteContract(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.Store.UntrackContract(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, CodeNotFound, "contract not found")
		return
	} else if err != nil {
		h.Logger.Error("untrack contract", "err", err, "contract_id", id)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to untrack contract")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AddContractTag handles POST /api/v1/contracts/{id}/tags.
//
// Body: {"tag": "prod"}. Adding a tag that is already present is idempotent.
// Tags are normalized to lowercase before being stored.
func (h *Handler) AddContractTag(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Tag string `json:"tag"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "invalid JSON body")
		return
	}
	tag := normalizeTag(req.Tag)
	if !validTag(tag) {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, invalidTagMessage)
		return
	}
	if _, err := h.Store.GetContract(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, CodeNotFound, "contract not found")
		return
	} else if err != nil {
		h.Logger.Error("get contract for tag", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch contract")
		return
	}
	if err := h.Store.AddContractTag(r.Context(), id, tag); err != nil {
		h.Logger.Error("add contract tag", "err", err, "contract_id", id)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to add tag")
		return
	}
	tags, err := h.Store.ListContractTags(r.Context(), id)
	if err != nil {
		h.Logger.Error("list contract tags", "err", err, "contract_id", id)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to add tag")
		return
	}
	if tags == nil {
		tags = []string{}
	}
	writeJSON(w, http.StatusOK, contractTagsResponse{ContractID: id, Tags: tags})
}

// RemoveContractTag handles DELETE /api/v1/contracts/{id}/tags/{tag}.
//
// Removing a tag that is not present is a no-op (idempotent).
func (h *Handler) RemoveContractTag(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	tag := normalizeTag(chi.URLParam(r, "tag"))
	if !validTag(tag) {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, invalidTagMessage)
		return
	}
	if _, err := h.Store.GetContract(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, CodeNotFound, "contract not found")
		return
	} else if err != nil {
		h.Logger.Error("get contract for tag", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch contract")
		return
	}
	if err := h.Store.RemoveContractTag(r.Context(), id, tag); err != nil {
		h.Logger.Error("remove contract tag", "err", err, "contract_id", id)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to remove tag")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListEvents handles GET /api/v1/contracts/{id}/events.
func (h *Handler) ListEvents(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")
	rawCursor, ok := cursor.Decode(r.URL.Query().Get("cursor"))
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "invalid cursor")
		return
	}
	network, ok := networkParam(r)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "network must be one of: testnet, mainnet, futurenet, standalone")
		return
	}
	eventType := strings.TrimSpace(r.URL.Query().Get("type"))
	from, hasFrom, err := parseLedgerParam(r, "from")
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, err.Error())
		return
	}
	to, hasTo, err := parseLedgerParam(r, "to")
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, err.Error())
		return
	}
	if hasFrom && hasTo && from > to {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "from must not exceed to")
		return
	}
	var inSuccess *bool
	if param := r.URL.Query().Get("in_successful_call"); param != "" {
		if param == "true" {
			v := true
			inSuccess = &v
		} else if param == "false" {
			v := false
			inSuccess = &v
		} else {
			writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "in_successful_call must be true or false")
			return
		}
	}
	limit := pageLimit(r, DefaultPageSize)
	f := store.EventFilters{
		Type:             eventType,
		Network:          network,
		Topic:            strings.TrimSpace(r.URL.Query().Get("topic")),
		From:             from,
		To:               to,
		InSuccessfulCall: inSuccess,
	}
	events, nextRaw, err := h.Store.ListEvents(r.Context(), contractID, rawCursor, limit, f)
	if err != nil {
		h.Logger.Error("list events", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to list events")
		return
	}

	// Cold-storage fallback (issue #146): if the hot store has nothing for a
	// ledger range that starts at `from`, the rows may have been archived to
	// Parquet. Serve them transparently so old ledgers stay queryable. The
	// first page is fetched from the archive with the same ordering the
	// Postgres path uses; archive-backed pages are not cursor-paginated, so
	// next_cursor stays empty.
	if len(events) == 0 && h.Cold != nil && f.From > 0 && rawCursor == "" {
		archived, coldErr := h.Cold.Events(r.Context(), contractID, f.From, f.To, limit)
		if coldErr != nil {
			h.Logger.Error("list archived events", "err", coldErr, "contract_id", contractID)
		} else if len(archived) > 0 {
			events = archived
		}
	}

	resp := make([]eventResponse, len(events))
	for i, e := range events {
		resp[i] = eventFromStore(e)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events":      resp,
		"next_cursor": cursor.Encode(nextRaw),
	})
}

// ListInvocations handles GET /api/v1/contracts/{id}/invocations.
func (h *Handler) ListInvocations(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")
	rawCursor, ok := cursor.Decode(r.URL.Query().Get("cursor"))
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "invalid cursor")
		return
	}
	network, ok := networkParam(r)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "network must be one of: testnet, mainnet, futurenet, standalone")
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" {
		statusUpper := strings.ToUpper(status)
		if !validInvocationStatuses[statusUpper] {
			writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "status must be one of: SUCCESS, FAILED, NOT_FOUND")
			return
		}
		status = statusUpper
	}
	from, hasFrom, err := parseLedgerParam(r, "from")
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, err.Error())
		return
	}
	to, hasTo, err := parseLedgerParam(r, "to")
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, err.Error())
		return
	}
	if hasFrom && hasTo && from > to {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "from must not exceed to")
		return
	}
	failureCategory, ok := failureCategoryParam(r)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, failureCategoryError())
		return
	}
	limit := pageLimit(r, DefaultPageSize)
	f := store.InvocationFilters{
		Status:          status,
		FunctionName:    r.URL.Query().Get("function_name"),
		Network:         network,
		From:            from,
		To:              to,
		FailureCategory: failureCategory,
	}
	invs, nextRaw, err := h.Store.ListInvocations(r.Context(), contractID, rawCursor, limit, f)
	if err != nil {
		h.Logger.Error("list invocations", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to list invocations")
		return
	}
	resp := make([]invocationResponse, len(invs))
	for i, inv := range invs {
		resp[i] = invocationFromStore(inv)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"invocations": resp,
		"next_cursor": cursor.Encode(nextRaw),
	})
}

// ContractInvocationStats handles GET /api/v1/contracts/{id}/invocations/stats.
func (h *Handler) ContractInvocationStats(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")
	stats, err := h.Store.GetContractInvocationStats(r.Context(), contractID)
	if err != nil {
		h.Logger.Error("get contract invocation stats", "err", err, "contract_id", contractID)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch invocation stats")
		return
	}

	writeJSON(w, http.StatusOK, contractInvocationStatsResponse{
		Windows: map[string]invocationWindowStatsResponse{
			"24h": invocationWindowStatsFromStore(stats.Last24Hours),
			"7d":  invocationWindowStatsFromStore(stats.Last7Days),
			"30d": invocationWindowStatsFromStore(stats.Last30Days),
		},
	})
}

func invocationWindowStatsFromStore(stats store.InvocationWindowStats) invocationWindowStatsResponse {
	return invocationWindowStatsResponse{
		InvocationCount:    stats.InvocationCount,
		FailedInvocations:  stats.FailedInvocations,
		FailureRate:        stats.FailureRate,
		AvgFee:             stats.AvgFee,
		P95Fee:             stats.P95Fee,
		AvgCPU:             stats.AvgCPU,
		P95CPU:             stats.P95CPU,
		FailuresByCategory: failuresByCategory(stats.FailuresByCategory),
		AvgInclusionFee:    stats.AvgInclusionFee,
		P95InclusionFee:    stats.P95InclusionFee,
		AvgResourceFee:     stats.AvgResourceFee,
		P95ResourceFee:     stats.P95ResourceFee,
		TotalFeeRefund:     stats.TotalFeeRefund,
	}
}

// failuresByCategory returns counts for every category, filling zeros for any
// a store left out.
func failuresByCategory(in map[string]int64) map[string]int64 {
	out := store.NewFailureCounts()
	for cat, n := range in {
		store.AddFailureCount(out, cat, n)
	}
	return out
}

// GetInvocation handles GET /api/v1/contracts/{id}/invocations/{tx_hash}.
func (h *Handler) GetInvocation(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")
	txHash := chi.URLParam(r, "tx_hash")

	inv, events, err := h.Store.GetInvocationWithEvents(r.Context(), contractID, txHash)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, CodeNotFound, "invocation not found")
		return
	}
	if err != nil {
		h.Logger.Error("get invocation", "err", err, "contract_id", contractID, "tx_hash", txHash)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to get invocation")
		return
	}

	respEvents := make([]eventResponse, len(events))
	for i, e := range events {
		respEvents[i] = eventFromStore(e)
	}
	writeJSON(w, http.StatusOK, invocationDetailResponse{
		invocationResponse: invocationFromStore(inv),
		Events:             respEvents,
	})
}

// GetContractInvocation aliases GetInvocation for compatibility with OpenAPI operation naming.
func (h *Handler) GetContractInvocation(w http.ResponseWriter, r *http.Request) {
	h.GetInvocation(w, r)
}

// ---- global invocations -----------------------------------------------------

// timeParam parses an inclusive date or RFC3339 bound. A plain date is expanded
// to the start (or, when endOfDay is set, the end) of that UTC day so that
// ?since=2026-09-01&until=2026-09-30 covers the whole range.
func timeParam(r *http.Request, key string, endOfDay bool) (*time.Time, bool) {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return nil, true
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		t = t.UTC()
		return &t, true
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		if endOfDay {
			t = t.Add(24*time.Hour - time.Nanosecond)
		}
		return &t, true
	}
	return nil, false
}

// ListAllInvocations handles GET /api/v1/invocations: the global invocation
// explorer. It returns invocations across every tracked contract, newest
// first (ledger DESC, tx_hash DESC).
//
// Query params: cursor, limit, contract_id, fn, status, network, from/to
// (ledger bounds), and since/until (inclusive date or RFC3339 bounds on
// ledger_closed_at).
func (h *Handler) ListAllInvocations(w http.ResponseWriter, r *http.Request) {
	rawCursor, ok := cursor.Decode(r.URL.Query().Get("cursor"))
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "invalid cursor")
		return
	}
	cursorLedger, cursorTxHash, ok := cursor.ParseInvocation(rawCursor)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "invalid cursor")
		return
	}
	network, ok := networkParam(r)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "network must be one of: testnet, mainnet, futurenet, standalone")
		return
	}
	since, ok := timeParam(r, "since", false)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "since must be an RFC3339 timestamp or YYYY-MM-DD date")
		return
	}
	until, ok := timeParam(r, "until", true)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "until must be an RFC3339 timestamp or YYYY-MM-DD date")
		return
	}
	if since != nil && until != nil && until.Before(*since) {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "until must be after since")
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" {
		statusUpper := strings.ToUpper(status)
		if !validInvocationStatuses[statusUpper] {
			writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "status must be one of: SUCCESS, FAILED, NOT_FOUND")
			return
		}
		status = statusUpper
	}
	from, hasFrom, err := parseLedgerParam(r, "from")
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, err.Error())
		return
	}
	to, hasTo, err := parseLedgerParam(r, "to")
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, err.Error())
		return
	}
	if hasFrom && hasTo && from > to {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "from must not exceed to")
		return
	}

	failureCategory, ok := failureCategoryParam(r)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, failureCategoryError())
		return
	}

	limit := pageLimit(r, DefaultPageSize)
	f := store.InvocationFilters{
		ContractID:      strings.TrimSpace(r.URL.Query().Get("contract_id")),
		Status:          status,
		FunctionName:    r.URL.Query().Get("fn"),
		Network:         network,
		From:            from,
		To:              to,
		Since:           since,
		Until:           until,
		FailureCategory: failureCategory,
	}
	invs, nextLedger, nextTxHash, err := h.Store.ListAllInvocations(
		r.Context(), cursorLedger, cursorTxHash, limit, f,
	)
	if err != nil {
		h.Logger.Error("list all invocations", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to list invocations")
		return
	}

	resp := make([]invocationResponse, len(invs))
	for i, inv := range invs {
		resp[i] = invocationFromStore(inv)
	}
	nextRaw := ""
	if nextTxHash != "" {
		nextRaw = fmt.Sprintf("%d:%s", nextLedger, nextTxHash)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"invocations": resp,
		"next_cursor": cursor.Encode(nextRaw),
	})
}

// ListStorageEntries handles GET /api/v1/contracts/{id}/storage.
func (h *Handler) ListStorageEntries(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")
	rawCursor, ok := cursor.Decode(r.URL.Query().Get("cursor"))
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "invalid cursor")
		return
	}
	network, ok := networkParam(r)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "network must be one of: testnet, mainnet, futurenet, standalone")
		return
	}
	durability := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("durability")))
	if durability != "" && !validDurabilities[durability] {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "durability must be one of: temporary, persistent, instance")
		return
	}
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && !validStorageStatuses[status] {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "status must be one of: live, archived, deleted")
		return
	}
	var horizon *uint32
	if r.URL.Query().Has("expiring_within") {
		raw := r.URL.Query().Get("expiring_within")
		value, err := strconv.ParseUint(raw, 10, 32)
		if err != nil {
			writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "expiring_within must be a nonnegative 32-bit ledger horizon")
			return
		}
		parsed := uint32(value)
		horizon = &parsed
	}
	limit := pageLimit(r, DefaultPageSize)
	f := store.StorageFilters{
		Durability:     durability,
		Status:         status,
		Network:        network,
		ExpiringWithin: horizon,
	}
	entries, nextRaw, err := h.Store.ListStorageEntries(r.Context(), contractID, rawCursor, limit, f)
	if err != nil {
		h.Logger.Error("list storage entries", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to list storage entries")
		return
	}
	resp := make([]storageEntryResponse, len(entries))
	for i, se := range entries {
		resp[i] = storageEntryFromStore(se)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"storage":     resp,
		"next_cursor": cursor.Encode(nextRaw),
	})
}

// ---- resource trend ---------------------------------------------------------

type resourceTrendPointResponse struct {
	Date       string  `json:"date"`
	AvgCPUInsn float64 `json:"avg_cpu_insn"`
	AvgMemByte float64 `json:"avg_mem_byte"`
	AvgFee     float64 `json:"avg_fee"`
	Count      int64   `json:"count"`
}

// ContractResourceTrend handles GET /api/v1/contracts/{id}/resource-trend.
// It returns daily buckets of averaged CPU, memory and fee in one request,
// replacing the dashboard's 10-page walk over raw invocations (issue #600).
func (h *Handler) ContractResourceTrend(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")
	days := intQuery(r, "days", 30)
	if days > 365 {
		days = 365
	}

	buckets, err := h.Store.GetResourceTrend(r.Context(), contractID, days)
	if err != nil {
		h.Logger.Error("get resource trend", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch resource trend")
		return
	}

	points := make([]resourceTrendPointResponse, len(buckets))
	for i, bucket := range buckets {
		points[i] = resourceTrendPointResponse{
			Date:       bucket.Day.UTC().Format("2006-01-02"),
			AvgCPUInsn: bucket.AvgCPUInsn,
			AvgMemByte: bucket.AvgMemByte,
			AvgFee:     bucket.AvgFee,
			Count:      bucket.Count,
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"days":   days,
		"points": points,
	})
}

// ContractStats handles GET /api/v1/contracts/{id}/stats.
func (h *Handler) ContractStats(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")
	window := r.URL.Query().Get("window")
	if window == "" {
		window = "24h"
	}

	cs, err := h.Store.GetContractStats(r.Context(), contractID, window)
	if err != nil {
		h.Logger.Error("get contract stats", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch stats")
		return
	}
	percentiles, err := h.Store.GetContractResourcePercentiles(r.Context(), contractID, window)
	if err != nil {
		h.Logger.Error("get contract resource percentiles", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch stats")
		return
	}
	writeJSON(w, http.StatusOK, contractStatsDetailResponse{
		contractStatsResponse: contractStatsResponse{
			EventCount:            cs.EventCount,
			InvocationCount:       cs.InvocationCount,
			StorageCount:          cs.StorageCount,
			LastSyncedLedger:      cs.LastSyncedLedger,
			WindowEventCount:      cs.WindowEventCount,
			WindowInvocationCount: cs.WindowInvocationCount,
			WindowDuration:        cs.WindowDuration,
		},
		ResourcePercentiles: resourcePercentilesFromStore(percentiles),
	})
}

// ---- cost forecasting -------------------------------------------------------

type forecastPointResponse struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
	Lower float64 `json:"lower"`
	Upper float64 `json:"upper"`
}

type forecastSeriesResponse struct {
	Metric     string                  `json:"metric"`
	Horizon    int                     `json:"horizon"`
	DailyCount int                     `json:"daily_count"`
	Points     []forecastPointResponse `json:"points"`
}

type forecastResponse struct {
	ContractID   string                   `json:"contract_id"`
	LookbackDays int                      `json:"lookback_days"`
	Series       []forecastSeriesResponse `json:"series"`
}

// ContractForecast returns projected fees, invocations, and event volume for
// the next N days (horizon, default 30d) by fitting a linear trend + weekly
// seasonality model over the last 90 days of daily aggregates.
func (h *Handler) ContractForecast(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")
	horizon := 30
	if hv := r.URL.Query().Get("horizon"); hv != "" {
		n, err := strconv.Atoi(strings.TrimSuffix(hv, "d"))
		if err != nil || n <= 0 {
			writeError(w, r, http.StatusBadRequest, CodeInvalidInput, "horizon must be a positive number of days, e.g. horizon=30d")
			return
		}
		horizon = n
	}
	if horizon > 365 {
		horizon = 365
	}

	const lookback = 90
	aggs, err := h.Store.DailyAggregates(r.Context(), contractID, lookback)
	if err != nil {
		h.Logger.Error("get daily aggregates", "err", err, "contract_id", contractID)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch daily aggregates")
		return
	}

	serieses := []struct {
		metric string
		pick   func(store.DailyAggregate) float64
	}{
		{"fees", func(a store.DailyAggregate) float64 { return a.Fee }},
		{"invocations", func(a store.DailyAggregate) float64 { return a.Invocations }},
		{"events", func(a store.DailyAggregate) float64 { return a.Events }},
	}

	resp := forecastResponse{
		ContractID:   contractID,
		LookbackDays: lookback,
		Series:       make([]forecastSeriesResponse, 0, len(serieses)),
	}
	for _, s := range serieses {
		history := make([]forecast.DayValue, 0, len(aggs))
		for _, a := range aggs {
			history = append(history, forecast.DayValue{Date: a.Day, Value: s.pick(a)})
		}
		preds := forecast.Fit(history, horizon)
		pts := make([]forecastPointResponse, 0, len(preds))
		for _, p := range preds {
			pts = append(pts, forecastPointResponse{
				Date:  p.Date.Format("2006-01-02"),
				Value: mathRound(p.Value),
				Lower: mathRound(p.Lower),
				Upper: mathRound(p.Upper),
			})
		}
		resp.Series = append(resp.Series, forecastSeriesResponse{
			Metric:     s.metric,
			Horizon:    horizon,
			DailyCount: len(pts),
			Points:     pts,
		})
	}
	writeJSON(w, http.StatusOK, resp)
}

func mathRound(v float64) float64 {
	if v > 1e-5 {
		return math.Round(v*100) / 100
	}
	return 0
}

// ---- snapshot / replay ------------------------------------------------------

type snapshotResponse struct {
	ContractID         string                 `json:"contract_id"`
	Network            string                 `json:"network"`
	Ledger             uint32                 `json:"ledger"`
	FirstTrackedLedger uint32                 `json:"first_tracked_ledger"`
	Storage            []storageEntryResponse `json:"storage"`
	LastEvent          *eventResponse         `json:"last_event"`
}

// ContractSnapshot handles GET /api/v1/contracts/{id}/snapshot?ledger=N.
//
// It replays the contract's storage state and last known event as they were
// at ledger N, so an operator can inspect "what did the contract look like
// immediately before?" without reading raw ledger data.
func (h *Handler) ContractSnapshot(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")

	ledgerStr := strings.TrimSpace(r.URL.Query().Get("ledger"))
	if ledgerStr == "" {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "ledger query parameter is required")
		return
	}
	ledgerU64, err := strconv.ParseUint(ledgerStr, 10, 32)
	if err != nil || ledgerU64 == 0 {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "ledger must be a positive integer")
		return
	}
	ledger := uint32(ledgerU64)

	contract, err := h.Store.GetContract(r.Context(), contractID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, CodeNotFound, "contract not found")
		return
	}
	if err != nil {
		h.Logger.Error("snapshot get contract", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch contract")
		return
	}

	first, err := h.Store.ContractFirstLedger(r.Context(), contractID)
	if err != nil {
		h.Logger.Error("snapshot first ledger", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to compute snapshot range")
		return
	}
	if first == 0 && contract.CreatedAtLedger > 0 && contract.CreatedAtLedger <= int64(^uint32(0)) {
		first = uint32(contract.CreatedAtLedger)
	}
	if first > 0 && ledger < first {
		writeError(w, r, http.StatusNotFound, CodeNotFound, fmt.Sprintf(
			"no snapshot for ledger %d: contract %s was first tracked at ledger %d",
			ledger, contractID, first))
		return
	}

	entries, err := h.Store.GetStorageSnapshot(r.Context(), contractID, ledger)
	if err != nil {
		h.Logger.Error("snapshot storage", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to build snapshot")
		return
	}

	var lastEvent *eventResponse
	if e, err := h.Store.LastEventAtOrBefore(r.Context(), contractID, ledger); err == nil {
		ev := eventFromStore(e)
		lastEvent = &ev
	} else if !errors.Is(err, store.ErrNotFound) {
		h.Logger.Error("snapshot last event", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to build snapshot")
		return
	}

	resp := make([]storageEntryResponse, len(entries))
	for i, se := range entries {
		resp[i] = storageEntryFromStore(se)
	}
	writeJSON(w, http.StatusOK, snapshotResponse{
		ContractID:         contractID,
		Network:            contract.Network,
		Ledger:             ledger,
		FirstTrackedLedger: first,
		Storage:            resp,
		LastEvent:          lastEvent,
	})
}

// StreamEvents handles GET /api/v1/contracts/{id}/stream.
// Returns the 20 most recent events. Vercel serverless functions do not support
// long-lived connections, so this endpoint uses polling instead of SSE.
func (h *Handler) StreamEvents(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")
	events, err := h.Store.RecentEvents(r.Context(), contractID, 20)
	if err != nil {
		h.Logger.Error("stream events", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch events")
		return
	}
	resp := make([]eventResponse, len(events))
	for i, e := range events {
		resp[i] = eventFromStore(e)
	}
	w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
	writeJSON(w, http.StatusOK, map[string]any{"events": resp})
}

// SearchContracts handles GET /api/v1/search?q=. It searches contracts by ID
// or label (issue #159).
func (h *Handler) SearchContracts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	limit := pageLimitClamped(r, 10, MaxPageSize)

	contracts, err := h.Store.SearchContracts(r.Context(), q, limit)
	if err != nil {
		h.Logger.Error("search contracts", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to search contracts")
		return
	}

	res := make([]contractResponse, len(contracts))
	for i, c := range contracts {
		res[i] = contractResponse{
			ID:                 c.ID,
			Network:            c.Network,
			Label:              c.Label,
			WasmHash:           c.WasmHash,
			CreatedAtLedger:    c.CreatedAtLedger,
			BackfillCompleteAt: c.BackfillCompleteAt,
			Status:             c.Status,
			AddedAt:            c.AddedAt,
			TrackingPreset:     c.TrackingPreset,
			Token:              tokenMetadataFromStore(c.Token),
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"items": res})
}
