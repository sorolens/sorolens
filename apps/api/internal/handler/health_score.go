package handler

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

type contractHealthScoreResponse struct {
	ContractID string                     `json:"contract_id"`
	Score      int32                      `json:"score"`
	Components healthComponents           `json:"components"`
	ComputedAt string                     `json:"computed_at"` // RFC3339 UTC
	History    *[]store.HealthScoreSample `json:"history,omitempty"`
}

type healthComponents struct {
	Uptime      int32 `json:"uptime"`
	ErrorRate   int32 `json:"error_rate"`
	Performance int32 `json:"performance"`
	StorageTTL  int32 `json:"storage_ttl"`
}

func contractHealthScoreFromStore(h store.ContractHealthScore) contractHealthScoreResponse {
	return contractHealthScoreResponse{
		ContractID: h.ContractID,
		Score:      h.Score,
		Components: healthComponents{
			Uptime:      h.ComponentUptime,
			ErrorRate:   h.ComponentErrorRate,
			Performance: h.ComponentPerformance,
			StorageTTL:  h.ComponentStorageTTL,
		},
		ComputedAt: h.ComputedAt.UTC().Format(time.RFC3339),
	}
}

// GetContractHealthScore returns the last cached composite health score
// (issue #137) for a contract alongside its four component scores. The value
// is recomputed on every indexer poll; the API serves the cache, it does not
// re-derive the score.
func (h *Handler) GetContractHealthScore(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")

	query := r.URL.Query()
	var since *time.Time
	if query.Has("history_since") {
		value, err := time.Parse(time.RFC3339, query.Get("history_since"))
		if err != nil {
			writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "history_since must be an RFC 3339 timestamp")
			return
		}
		since = &value
	}
	limit := 24
	if query.Has("history_limit") {
		value, err := strconv.Atoi(query.Get("history_limit"))
		if err != nil || value < 1 || value > 720 {
			writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "history_limit must be an integer between 1 and 720")
			return
		}
		limit = value
	}

	if _, err := h.Store.GetContract(r.Context(), contractID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, CodeNotFound, "contract not found")
			return
		}
		h.Logger.Error("get contract for health score", "err", err, "contract_id", contractID)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to load contract")
		return
	}

	health, err := h.Store.GetContractHealthScore(r.Context(), contractID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, CodeNotFound, "health score not yet computed")
			return
		}
		h.Logger.Error("get contract health score", "err", err, "contract_id", contractID)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to load health score")
		return
	}

	response := contractHealthScoreFromStore(health)

	if query.Has("history_limit") || since != nil {
		samples, err := h.Store.ListContractHealthScoreHistory(r.Context(), contractID, limit, since)
		if err != nil {
			h.Logger.Error("get contract health score history", "err", err, "contract_id", contractID)
			writeError(w, r, http.StatusInternalServerError, CodeInternal,
				"failed to load health score history")
			return
		}
		response.History = &samples
	}

	writeJSON(w, http.StatusOK, response)
}
