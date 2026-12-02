package handler

import (
	"net/http"
	"strings"
)

type requeueParkedResponse struct {
	Network  string `json:"network,omitempty"`
	Requeued int64  `json:"requeued"`
	Parked   int64  `json:"parked"`
}

// RequeueParkedTransactions handles POST /api/v1/indexer/parked/requeue
// (issue #780). It flags parked transactions so the indexer retries them on
// its next pass; ?network= limits the requeue to one network.
func (h *Handler) RequeueParkedTransactions(w http.ResponseWriter, r *http.Request) {
	network := strings.TrimSpace(r.URL.Query().Get("network"))
	n, err := h.Store.RequeueParkedTransactions(r.Context(), network)
	if err != nil {
		h.Logger.Error("requeue parked transactions", "err", err, "network", network)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to requeue parked transactions")
		return
	}
	parked, err := h.Store.CountParkedTransactions(r.Context(), network)
	if err != nil {
		h.Logger.Error("count parked transactions", "err", err, "network", network)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to count parked transactions")
		return
	}
	writeJSON(w, http.StatusOK, requeueParkedResponse{Network: network, Requeued: n, Parked: parked})
}
