package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

// contractSpecResponse is the GET /api/v1/contracts/:id/spec body. Spec is a
// json.RawMessage so the parsed interface tree is embedded as-is rather than
// being re-encoded through an intermediate Go type. It is omitted from the
// opt-in metadata-only projection (?metadata=true), which keeps the contract
// ID, Wasm hash and parse time without the spec tree.
type contractSpecResponse struct {
	ContractID string          `json:"contract_id"`
	WasmHash   string          `json:"wasm_hash,omitempty"`
	ParsedAt   time.Time       `json:"parsed_at"`
	Spec       json.RawMessage `json:"spec,omitempty"`
}

// GetContractSpec returns the cached SEP-48 interface spec for a contract: a
// JSON tree of callable functions with their argument and return types.
// ?metadata=true returns the metadata-only projection (contract_id,
// wasm_hash, parsed_at) and omits the raw spec.
//
// It answers 404 both for an untracked contract and for a tracked contract
// whose spec has not been parsed yet. The two cases are distinguished by the
// message so an operator can tell "wrong id" from "wait for the next pass".
func (h *Handler) GetContractSpec(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")

	metadataOnly := false
	if raw := r.URL.Query().Get("metadata"); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, CodeInvalidInput, "metadata must be true or false")
			return
		}
		metadataOnly = parsed
	}

	spec, err := h.Store.GetContractSpec(r.Context(), contractID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// Confirm the contract itself exists so the error is actionable.
			if _, cErr := h.Store.GetContract(r.Context(), contractID); errors.Is(cErr, store.ErrNotFound) {
				writeError(w, r, http.StatusNotFound, CodeNotFound, "contract not found")
				return
			}
			writeError(w, r, http.StatusNotFound, CodeNotFound,
				"no parsed interface spec is available for this contract yet")
			return
		}
		h.Logger.Error("get contract spec", "err", err, "contract_id", contractID)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to load contract spec")
		return
	}

	resp := contractSpecResponse{
		ContractID: spec.ContractID,
		WasmHash:   spec.WasmHash,
		ParsedAt:   spec.ParsedAt,
		Spec:       spec.Spec,
	}
	if metadataOnly {
		resp.Spec = nil
	}
	writeJSON(w, http.StatusOK, resp)
}
