package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

// GetContractReportHistory handles
// GET /api/v1/reports/{contract_id}/history?months=12&through_month=YYYY-MM.
//
// Backs the trend chart: one SLA bucket per calendar month, oldest first, so
// the UI renders a series rather than issuing a request per month. The optional
// through_month is inclusive and anchors the trailing window to that month.
func (h *Handler) GetContractReportHistory(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "contract_id")

	months := intQuery(r, "months", 12)
	if months < 1 || months > 24 {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "months must be between 1 and 24")
		return
	}

	throughMonth := strings.TrimSpace(r.URL.Query().Get("through_month"))
	_, _, nextMonth, err := reportMonth(throughMonth)
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "through_month must be formatted YYYY-MM")
		return
	}
	// Anchor inside the requested month so HistoryRange and
	// ComputeMonthlySLAHistory both treat it as the inclusive end month.
	anchor := nextMonth.Add(-time.Nanosecond)

	s, ok := h.slaStore()
	if !ok {
		writeError(w, r, http.StatusNotImplemented, CodeInternal, errSLANotSupported.Error())
		return
	}

	from, to := store.HistoryRange(months, anchor)

	checks, err := s.ListHealthChecksInRange(r.Context(), contractID, from, to)
	if err != nil {
		h.Logger.Error("report history: health checks", "contract_id", contractID, "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch health checks")
		return
	}
	alerts, err := s.ListAlertsInRange(r.Context(), contractID, from, to)
	if err != nil {
		h.Logger.Error("report history: alerts", "contract_id", contractID, "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch alerts")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"contract_id": contractID,
		"months":      store.ComputeMonthlySLAHistory(contractID, months, anchor, checks, alerts),
	})
}
