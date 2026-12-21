package handler

import (
	"github.com/sorolens/sorolens/apps/api/internal/cursor"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

// ---- response types ---------------------------------------------------------

type monitoredContractResponse struct {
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

type healthCheckResponse struct {
	ContractID string    `json:"contract_id"`
	Status     string    `json:"status"`
	Metadata   string    `json:"metadata"`
	Ledger     int64     `json:"ledger"`
	TxHash     string    `json:"tx_hash"`
	Timestamp  time.Time `json:"timestamp"`
}

type contractAlertResponse struct {
	ID                  int64      `json:"id,omitempty"`
	ContractID          string     `json:"contract_id"`
	Severity            string     `json:"severity"`
	Message             string     `json:"message"`
	Ledger              int64      `json:"ledger"`
	TxHash              string     `json:"tx_hash"`
	Timestamp           time.Time  `json:"timestamp"`
	State               string     `json:"state,omitempty"`
	AcknowledgedAt      *time.Time `json:"acknowledged_at,omitempty"`
	AcknowledgedBy      string     `json:"acknowledged_by,omitempty"`
	SnoozedUntil        *time.Time `json:"snoozed_until,omitempty"`
	SnoozedAt           *time.Time `json:"snoozed_at,omitempty"`
	SnoozedBy           string     `json:"snoozed_by,omitempty"`
	ResolvedAt          *time.Time `json:"resolved_at,omitempty"`
	ResolvedBy          string     `json:"resolved_by,omitempty"`
	MaintenanceWindowID *int64     `json:"maintenance_window_id,omitempty"`
}

type watchdogStatsResponse struct {
	TotalMonitored int64 `json:"total_monitored"`
	Healthy        int64 `json:"healthy"`
	Degraded       int64 `json:"degraded"`
	Unresponsive   int64 `json:"unresponsive"`
	TotalAlerts    int64 `json:"total_alerts"`
	CriticalAlerts int64 `json:"critical_alerts"`
}

// ---- converters -------------------------------------------------------------

func monitoredFromStore(m store.MonitoredContract) monitoredContractResponse {
	return monitoredContractResponse{
		ContractID:    m.ContractID,
		Network:       m.Network,
		Name:          m.Name,
		Owner:         m.Owner,
		Status:        m.Status,
		LastCheck:     m.LastCheck,
		CheckInterval: m.CheckInterval,
		RegisteredAt:  m.RegisteredAt,
		UpdatedAt:     m.UpdatedAt,
	}
}

func healthCheckFromStore(h store.HealthCheck) healthCheckResponse {
	return healthCheckResponse{
		ContractID: h.ContractID,
		Status:     h.Status,
		Metadata:   h.Metadata,
		Ledger:     h.Ledger,
		TxHash:     h.TxHash,
		Timestamp:  h.Timestamp,
	}
}

func alertFromStore(a store.ContractAlert) contractAlertResponse {
	return contractAlertResponse{
		ID:                  a.ID,
		ContractID:          a.ContractID,
		Severity:            a.Severity,
		Message:             a.Message,
		Ledger:              a.Ledger,
		TxHash:              a.TxHash,
		Timestamp:           a.Timestamp,
		State:               a.State,
		AcknowledgedAt:      a.AcknowledgedAt,
		AcknowledgedBy:      a.AcknowledgedBy,
		SnoozedUntil:        a.SnoozedUntil,
		SnoozedAt:           a.SnoozedAt,
		SnoozedBy:           a.SnoozedBy,
		ResolvedAt:          a.ResolvedAt,
		ResolvedBy:          a.ResolvedBy,
		MaintenanceWindowID: a.MaintenanceWindowID,
	}
}

// ---- handlers ---------------------------------------------------------------

// ListMonitoredContracts handles GET /api/v1/watchdog/contracts.
func (h *Handler) ListMonitoredContracts(w http.ResponseWriter, r *http.Request) {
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
	items, nextRaw, err := h.Store.ListMonitoredContracts(r.Context(), rawCursor, intQuery(r, "limit", 50), network)
	if err != nil {
		h.Logger.Error("list monitored contracts", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to list monitored contracts")
		return
	}
	resp := make([]monitoredContractResponse, len(items))
	for i, m := range items {
		resp[i] = monitoredFromStore(m)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contracts":   resp,
		"next_cursor": cursor.Encode(nextRaw),
	})
}

// GetMonitoredContract handles GET /api/v1/watchdog/contracts/{id}.
func (h *Handler) GetMonitoredContract(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	m, err := h.Store.GetMonitoredContract(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, CodeNotFound, "monitored contract not found")
		return
	}
	if err != nil {
		h.Logger.Error("get monitored contract", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch monitored contract")
		return
	}
	writeJSON(w, http.StatusOK, monitoredFromStore(m))
}

// ListHealthChecks handles GET /api/v1/watchdog/contracts/{id}/health.
func (h *Handler) ListHealthChecks(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	checks, err := h.Store.ListHealthChecks(r.Context(), id, pageLimitClamped(r, 100, 500))
	if err != nil {
		h.Logger.Error("list health checks", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to list health checks")
		return
	}
	resp := make([]healthCheckResponse, len(checks))
	for i, c := range checks {
		resp[i] = healthCheckFromStore(c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"health_checks": resp})
}

// ListWatchdogAlerts handles GET /api/v1/watchdog/contracts/{id}/alerts and
// GET /api/v1/watchdog/alerts.
//
// Pagination (issue #150): pass ?limit=<n>&cursor=<c> to continue from a
// previous page; the response carries next_cursor (empty when exhausted).
// The cursor is a base64 "timestamp|contract_id" keyset pair, so pages
// remain stable while new alerts arrive.
func (h *Handler) ListWatchdogAlerts(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	severity := strings.TrimSpace(r.URL.Query().Get("severity"))
	if severity != "" {
		canonical, ok := validAlertSeverities[strings.ToLower(severity)]
		if !ok {
			writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "severity must be one of: Info, Warning, Critical")
			return
		}
		severity = canonical
	}
	network, ok := networkParam(r)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "network must be one of: testnet, mainnet, futurenet, standalone")
		return
	}
	state := r.URL.Query().Get("state")
	alerts, next, err := h.Store.ListAlertsWithState(r.Context(), id, severity, network, state, r.URL.Query().Get("cursor"), intQuery(r, "limit", 100))
	if err != nil {
		if errors.Is(err, store.ErrInvalidCursor) {
			writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "invalid cursor")
			return
		}
		h.Logger.Error("list alerts", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to list alerts")
		return
	}
	resp := make([]contractAlertResponse, len(alerts))
	for i, a := range alerts {
		resp[i] = alertFromStore(a)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"alerts":      resp,
		"next_cursor": next,
	})
}

// WatchdogStats handles GET /api/v1/watchdog/stats.
func (h *Handler) WatchdogStats(w http.ResponseWriter, r *http.Request) {
	network, ok := networkParam(r)
	if !ok {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "network must be one of: testnet, mainnet, futurenet, standalone")
		return
	}
	s, err := h.Store.GetWatchdogStats(r.Context(), network)
	if err != nil {
		h.Logger.Error("watchdog stats", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch watchdog stats")
		return
	}
	writeJSON(w, http.StatusOK, watchdogStatsResponse{
		TotalMonitored: s.TotalMonitored,
		Healthy:        s.Healthy,
		Degraded:       s.Degraded,
		Unresponsive:   s.Unresponsive,
		TotalAlerts:    s.TotalAlerts,
		CriticalAlerts: s.CriticalAlerts,
	})
}

// GetContractUptime handles GET /api/v1/watchdog/contracts/{id}/uptime.
// Query params: window=24h|7d|30d (defaults to 24h), as_of=<RFC3339 UTC timestamp>.
// Response: { "contract_id": "...", "window": "24h", "uptime_pct": 99.98 }
func (h *Handler) GetContractUptime(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	window := r.URL.Query().Get("window")
	if window == "" {
		window = "24h"
	}
	switch window {
	case "24h", "7d", "30d":
		// valid
	default:
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "window must be one of: 24h, 7d, 30d")
		return
	}

	var asOf time.Time
	hasAsOf := r.URL.Query().Has("as_of")
	if hasAsOf {
		rawAsOf := strings.TrimSpace(r.URL.Query().Get("as_of"))
		if rawAsOf == "" {
			writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "as_of must be an RFC 3339 timestamp")
			return
		}
		parsed, err := time.Parse(time.RFC3339Nano, rawAsOf)
		if err != nil {
			writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "as_of must be an RFC 3339 timestamp")
			return
		}
		asOf = parsed.UTC()
	}

	var (
		result store.UptimeResult
		err    error
	)
	if hasAsOf {
		result, err = h.Store.GetContractUptime(r.Context(), id, window, asOf)
	} else {
		result, err = h.Store.GetContractUptime(r.Context(), id, window)
	}
	if err != nil {
		h.Logger.Error("get contract uptime", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to compute contract uptime")
		return
	}
	resp := map[string]any{
		"contract_id": result.ContractID,
		"window":      result.Window,
		"uptime_pct":  result.Uptime,
	}
	if result.AsOf != nil {
		resp["as_of"] = result.AsOf.UTC().Format(time.RFC3339Nano)
	}
	writeJSON(w, http.StatusOK, resp)
}
