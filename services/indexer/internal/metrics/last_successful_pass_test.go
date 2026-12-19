package metrics

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestRecorderLastSuccessfulPassTimestamp(t *testing.T) {
	t.Parallel()

	r := New()
	want := time.Unix(1700000000, 0)
	r.RecordSuccessfulPass(want)

	if got := testutil.ToFloat64(r.lastSuccessfulPassTimestamp); got != float64(want.Unix()) {
		t.Fatalf("timestamp = %v, want %v", got, want.Unix())
	}

	// The gauge carries no labels (no contract ID).
	req := newMetricsRequest(t, r)
	body := req
	if strings.Contains(body, "contract_id") {
		t.Fatalf("metric unexpectedly carries a contract_id label:\n%s", body)
	}
	if !strings.Contains(body, "sorolens_indexer_last_successful_pass_timestamp_seconds") {
		t.Fatalf("metric name missing from exposition:\n%s", body)
	}
}

func newMetricsRequest(t *testing.T, r *Recorder) string {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/metrics", nil)
	r.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	return rec.Body.String()
}