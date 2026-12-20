package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sorolens/sorolens/apps/api/internal/store"
)

const historyContractID = "CABCDEFGHIJKLMNOPQRSTUVWXYZ234567ABCDEFGHIJKLMNOPQRSTUVWX"

type historySLAStore struct {
	*store.MockStore
	checks  []store.HealthCheck
	alerts  []store.ContractAlert
	gotFrom time.Time
	gotTo   time.Time
	calls   int
}

func inRange(ts, from, to time.Time) bool {
	return !ts.Before(from) && ts.Before(to)
}

func (s *historySLAStore) ListHealthChecksInRange(_ context.Context, contractID string, from, to time.Time) ([]store.HealthCheck, error) {
	s.calls++
	s.gotFrom, s.gotTo = from, to
	out := make([]store.HealthCheck, 0)
	for _, c := range s.checks {
		if c.ContractID == contractID && inRange(c.Timestamp, from, to) {
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *historySLAStore) ListAlertsInRange(_ context.Context, contractID string, from, to time.Time) ([]store.ContractAlert, error) {
	out := make([]store.ContractAlert, 0)
	for _, a := range s.alerts {
		if a.ContractID == contractID && inRange(a.Timestamp, from, to) {
			out = append(out, a)
		}
	}
	return out, nil
}

func TestReportHistoryThroughMonthCrossesYearAndExcludesLaterMonths(t *testing.T) {
	fs := &historySLAStore{
		MockStore: store.NewMockStore(),
		checks: []store.HealthCheck{
			{ContractID: historyContractID, Status: "Healthy", Timestamp: time.Date(2025, 11, 15, 12, 0, 0, 0, time.UTC)},
			// December has no checks: it must still appear as an empty bucket.
			{ContractID: historyContractID, Status: "Degraded", Timestamp: time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)},
			{ContractID: historyContractID, Status: "Healthy", Timestamp: time.Date(2026, 2, 5, 12, 0, 0, 0, time.UTC)},
		},
	}
	srv := newTestHandler(fs, true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/reports/"+historyContractID+"/history?months=3&through_month=2026-01", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if calls := fs.calls; calls != 1 {
		t.Fatalf("SLA store calls = %d, want 1", calls)
	}
	if want := time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC); !fs.gotFrom.Equal(want) {
		t.Errorf("from = %v, want %v", fs.gotFrom, want)
	}
	if want := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC); !fs.gotTo.Equal(want) {
		t.Errorf("to = %v, want %v (February must be excluded)", fs.gotTo, want)
	}

	var resp struct {
		ContractID string             `json:"contract_id"`
		Months     []store.MonthlySLA `json:"months"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.ContractID != historyContractID {
		t.Errorf("contract_id = %q", resp.ContractID)
	}
	if len(resp.Months) != 3 {
		t.Fatalf("months = %d, want 3: %+v", len(resp.Months), resp.Months)
	}
	wantMonths := []string{"2025-11", "2025-12", "2026-01"}
	for i, want := range wantMonths {
		if resp.Months[i].Month != want {
			t.Errorf("months[%d] = %q, want %q", i, resp.Months[i].Month, want)
		}
	}
	if resp.Months[0].TotalChecks != 1 || resp.Months[1].TotalChecks != 0 || resp.Months[2].TotalChecks != 1 {
		t.Errorf("check counts = %d/%d/%d, want 1/0/1",
			resp.Months[0].TotalChecks, resp.Months[1].TotalChecks, resp.Months[2].TotalChecks)
	}
}

func TestReportHistoryRejectsInvalidThroughMonth(t *testing.T) {
	fs := &historySLAStore{MockStore: store.NewMockStore()}
	srv := newTestHandler(fs, true, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/reports/"+historyContractID+"/history?through_month=2026-1", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if fs.calls != 0 {
		t.Fatalf("SLA store was called %d times for an invalid month", fs.calls)
	}
}
