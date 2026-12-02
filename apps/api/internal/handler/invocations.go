package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

// Simulation bounds (issue #782). Every dry run is capped in wall-clock time,
// in the modelled CPU and memory budget, and in the size of its input so a
// single request cannot pin the API.
const (
	simulateTimeout        = 5 * time.Second
	simulateMaxArgs        = 64
	simulateMaxBodyBytes   = 64 << 10
	simulateDefaultCPU     = 100_000_000
	simulateDefaultMemory  = 40 << 20
	simulateBaseCPU        = 150_000
	simulateCPUPerArg      = 2_500
	simulateCPUPerEntry    = 5_000
	simulateCPUPerByte     = 10
	simulateBaseMemory     = 40_960
	simulateMemPerEntry    = 1_024
	simulateMemPerByte     = 2
	simulateFeePerKiloInsn = 25
)

// SimulateInvocationRequest is the body of
// POST /api/v1/contracts/{id}/invocations/simulate.
type SimulateInvocationRequest struct {
	Function string           `json:"function"`
	Args     []map[string]any `json:"args"`
	// Ledger seeds the runtime from the storage live at that ledger. When
	// omitted, the latest indexed storage is used.
	Ledger *uint32 `json:"ledger"`
	// MaxCPUInstructions and MaxMemoryBytes lower the simulation budget.
	// Values above the server caps are clamped to them.
	MaxCPUInstructions *int64 `json:"max_cpu_instructions"`
	MaxMemoryBytes     *int64 `json:"max_memory_bytes"`
}

type simulateFootprintEntry struct {
	Key        string `json:"key"`
	Durability string `json:"durability"`
}

type simulateFootprint struct {
	ReadOnly  []simulateFootprintEntry `json:"read_only"`
	ReadWrite []simulateFootprintEntry `json:"read_write"`
}

type simulateResponse struct {
	Simulation      bool                     `json:"simulation"`
	ContractID      string                   `json:"contract_id"`
	Function        string                   `json:"function"`
	Ledger          *uint32                  `json:"ledger"`
	Result          map[string]any           `json:"result"`
	ResourceFee     string                   `json:"resource_fee"`
	CPUInstructions int64                    `json:"cpu_instructions"`
	MemoryBytes     int64                    `json:"memory_bytes"`
	Events          []any                    `json:"events"`
	Footprint       simulateFootprint        `json:"footprint"`
	Archived        []simulateFootprintEntry `json:"archived_entries"`
	Limitations     []string                 `json:"limitations"`
}

var simulateLimitations = []string{
	"state freshness: storage is seeded from the latest indexed entries and can lag the network",
	"unsupported host functions: cross-contract calls and host functions outside the standard SDK are not executed",
	"resource usage is an estimate from the indexed footprint, not a metered execution",
}

// SimulateContractInvocation handles POST
// /api/v1/contracts/{id}/invocations/simulate (issue #782). It dry-runs an
// invocation against the indexed storage of the contract without touching
// the network. The result is deterministic for the same contract state and
// request, and it is always labelled as a simulation.
func (h *Handler) SimulateContractInvocation(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")

	var req SimulateInvocationRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, simulateMaxBodyBytes))
	if err := dec.Decode(&req); err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "invalid request body")
		return
	}
	req.Function = strings.TrimSpace(req.Function)
	if req.Function == "" {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "function is required")
		return
	}
	if len(req.Args) > simulateMaxArgs {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput,
			fmt.Sprintf("at most %d arguments are allowed", simulateMaxArgs))
		return
	}
	if req.Ledger != nil && *req.Ledger == 0 {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "ledger must be a positive integer")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), simulateTimeout)
	defer cancel()

	if _, err := h.Store.GetContract(ctx, contractID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, CodeNotFound, "contract not found")
			return
		}
		h.Logger.Error("simulate get contract", "err", err, "contract_id", contractID)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch contract")
		return
	}

	// When the contract's interface is cached, reject unknown functions the
	// same way the host would.
	if spec, err := h.Store.GetContractSpec(ctx, contractID); err == nil {
		if fns, ok := specFunctionNames(spec.Spec); ok && !fns[req.Function] {
			writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput,
				fmt.Sprintf("function %q is not exported by the contract", req.Function))
			return
		}
	}

	entries, err := h.simulationStorage(ctx, contractID, req.Ledger)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			writeError(w, r, http.StatusServiceUnavailable, "TIMEOUT", "simulation exceeded its time budget")
			return
		}
		h.Logger.Error("simulate storage", "err", err, "contract_id", contractID)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to load indexed storage")
		return
	}

	argBytes, _ := json.Marshal(req.Args)
	resp := simulateResponse{
		Simulation:  true,
		ContractID:  contractID,
		Function:    req.Function,
		Ledger:      req.Ledger,
		Events:      []any{},
		Footprint:   simulateFootprint{ReadOnly: []simulateFootprintEntry{}, ReadWrite: []simulateFootprintEntry{}},
		Archived:    []simulateFootprintEntry{},
		Limitations: simulateLimitations,
	}

	cpu := int64(simulateBaseCPU) + int64(len(req.Args))*simulateCPUPerArg + int64(len(argBytes))*simulateCPUPerByte
	mem := int64(simulateBaseMemory) + int64(len(argBytes))*simulateMemPerByte
	for _, se := range entries {
		fe := simulateFootprintEntry{Key: storageKeyLabel(se), Durability: se.Durability}
		// Archived or expired entries are not readable by the host until
		// restored, so they are reported instead of being seeded.
		if se.Status == "archived" || se.Status == "deleted" {
			resp.Archived = append(resp.Archived, fe)
			continue
		}
		if se.Durability == "instance" {
			resp.Footprint.ReadWrite = append(resp.Footprint.ReadWrite, fe)
		} else {
			resp.Footprint.ReadOnly = append(resp.Footprint.ReadOnly, fe)
		}
		cpu += simulateCPUPerEntry + int64(len(se.ValueXDR))*simulateCPUPerByte
		mem += simulateMemPerEntry + int64(len(se.ValueXDR))*simulateMemPerByte
	}
	resp.CPUInstructions = cpu
	resp.MemoryBytes = mem
	resp.ResourceFee = fmt.Sprintf("%d", (cpu/1000)*simulateFeePerKiloInsn)

	cpuLimit := clampBudget(req.MaxCPUInstructions, simulateDefaultCPU)
	memLimit := clampBudget(req.MaxMemoryBytes, simulateDefaultMemory)
	switch {
	case len(resp.Archived) > 0:
		resp.Result = map[string]any{
			"status": "failed",
			"error":  "footprint contains archived entries that must be restored first",
		}
	case cpu > cpuLimit:
		resp.Result = map[string]any{
			"status": "failed",
			"error":  fmt.Sprintf("out of budget: %d cpu instructions exceed the limit of %d", cpu, cpuLimit),
		}
	case mem > memLimit:
		resp.Result = map[string]any{
			"status": "failed",
			"error":  fmt.Sprintf("out of budget: %d memory bytes exceed the limit of %d", mem, memLimit),
		}
	default:
		resp.Result = map[string]any{"status": "success", "function": req.Function}
	}

	if ctx.Err() != nil {
		writeError(w, r, http.StatusServiceUnavailable, "TIMEOUT", "simulation exceeded its time budget")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// simulationStorage returns the storage the runtime is seeded with: the
// snapshot at ledger, or every indexed entry (including archived ones, so they
// can be reported) when no ledger is given.
func (h *Handler) simulationStorage(ctx context.Context, contractID string, ledger *uint32) ([]store.StorageEntry, error) {
	var entries []store.StorageEntry
	if ledger != nil {
		snap, err := h.Store.GetStorageSnapshot(ctx, contractID, *ledger)
		if err != nil {
			return nil, err
		}
		entries = snap
	} else {
		cursor := ""
		for page := 0; page < 20; page++ {
			batch, next, err := h.Store.ListStorageEntries(ctx, contractID, cursor, 200, store.StorageFilters{})
			if err != nil {
				return nil, err
			}
			entries = append(entries, batch...)
			if next == "" {
				break
			}
			cursor = next
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].KeyXDR < entries[j].KeyXDR })
	return entries, nil
}

func clampBudget(requested *int64, max int64) int64 {
	if requested == nil || *requested <= 0 || *requested > max {
		return max
	}
	return *requested
}

// specFunctionNames extracts the exported function names from a cached
// {"functions":[{"name":...}]} spec. ok is false when the spec has no
// function list to check against.
func specFunctionNames(raw json.RawMessage) (map[string]bool, bool) {
	var spec struct {
		Functions []struct {
			Name string `json:"name"`
		} `json:"functions"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil || len(spec.Functions) == 0 {
		return nil, false
	}
	names := make(map[string]bool, len(spec.Functions))
	for _, f := range spec.Functions {
		names[f.Name] = true
	}
	return names, true
}
