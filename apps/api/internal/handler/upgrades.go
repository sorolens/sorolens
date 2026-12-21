package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

// ---- response types ---------------------------------------------------------

type contractUpgradeResponse struct {
	ContractID string    `json:"contract_id"`
	FromHash   string    `json:"from_hash"`
	ToHash     string    `json:"to_hash"`
	Ledger     int64     `json:"ledger"`
	TxHash     string    `json:"tx_hash,omitempty"`
	At         time.Time `json:"at"`
}

// --- converters --------------------------------------------------------------

func contractUpgradeFromStore(u store.ContractUpgrade) contractUpgradeResponse {
	return contractUpgradeResponse{
		ContractID: u.ContractID,
		FromHash:   u.FromHash,
		ToHash:     u.ToHash,
		Ledger:     u.Ledger,
		TxHash:     u.TxHash,
		At:         u.At,
	}
}

// parseWasmHashFilter parses and normalizes an optional 64-character hex Wasm
// hash query parameter (?wasm_hash=...). When omitted it returns ("", true).
func parseWasmHashFilter(r *http.Request) (string, bool) {
	if !r.URL.Query().Has("wasm_hash") {
		return "", true
	}
	raw := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("wasm_hash")))
	if len(raw) != 64 {
		return "", false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return "", false
		}
	}
	return raw, true
}

// ListContractUpgrades returns the Wasm-hash upgrade history for a contract,
// newest first. An optional wasm_hash query parameter filters by the recorded
// new hash (to_hash). A 404 is returned when no contract with this ID is tracked.
func (h *Handler) ListContractUpgrades(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")
	wasmHash, ok := parseWasmHashFilter(r)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "wasm_hash must be a 64-character hex SHA-256 hash")
		return
	}

	if _, err := h.Store.GetContract(r.Context(), contractID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, CodeNotFound, "contract not found")
			return
		}
		h.Logger.Error("get contract", "err", err, "contract_id", contractID)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to load contract")
		return
	}

	upgrades, err := h.Store.ListContractUpgrades(r.Context(), contractID, pageLimit(r, DefaultPageSize), wasmHash)
	if err != nil {
		h.Logger.Error("list contract upgrades", "err", err, "contract_id", contractID)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to list contract upgrades")
		return
	}

	resp := make([]contractUpgradeResponse, len(upgrades))
	for i, u := range upgrades {
		resp[i] = contractUpgradeFromStore(u)
	}
	writeJSON(w, http.StatusOK, map[string]any{"upgrades": resp})
}
