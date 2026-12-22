package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
)

// approximateTotalsHeader mirrors the "approximate" body field on successful
// global stats responses: "true" when totals are estimates, "false" when exact.
const approximateTotalsHeader = "X-Approximate-Totals"

type globalStatsResponse struct {
	TrackedContracts    int64 `json:"tracked_contracts"`
	TotalEvents         int64 `json:"total_events"`
	TotalInvocations    int64 `json:"total_invocations"`
	TotalStorageEntries int64 `json:"total_storage_entries"`
	Approximate         bool  `json:"approximate"`
}

// statsBodyRecorder holds back the status and body so a header derived from the
// body can still be set. Headers go straight to the wrapped writer.
type statsBodyRecorder struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (s *statsBodyRecorder) WriteHeader(status int)      { s.status = status }
func (s *statsBodyRecorder) Write(p []byte) (int, error) { return s.body.Write(p) }

// ApproximateTotals is middleware that sets X-Approximate-Totals on 200 global
// stats responses. It must wrap the response cache: the cache stores bodies
// only, so a header set by the handler itself would be lost on a cache HIT.
// Reading the flag from the body keeps the header and the JSON in agreement.
func ApproximateTotals(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statsBodyRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		if rec.status == http.StatusOK {
			var flag struct {
				Approximate *bool `json:"approximate"`
			}
			if err := json.Unmarshal(rec.body.Bytes(), &flag); err == nil && flag.Approximate != nil {
				w.Header().Set(approximateTotalsHeader, strconv.FormatBool(*flag.Approximate))
			}
		}
		w.WriteHeader(rec.status)
		_, _ = w.Write(rec.body.Bytes())
	})
}

// GlobalStats handles GET /api/v1/stats/global.
func (h *Handler) GlobalStats(w http.ResponseWriter, r *http.Request) {
	gs, err := h.Store.GetGlobalStats(r.Context())
	if err != nil {
		h.Logger.Error("get global stats", "err", err)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch stats")
		return
	}
	writeJSON(w, http.StatusOK, globalStatsResponse{
		TrackedContracts:    gs.TrackedContracts,
		TotalEvents:         gs.TotalEvents,
		TotalInvocations:    gs.TotalInvocations,
		TotalStorageEntries: gs.TotalStorageEntries,
		Approximate:         gs.Approximate,
	})
}
