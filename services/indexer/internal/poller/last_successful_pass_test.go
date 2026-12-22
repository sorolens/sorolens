package poller

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sorolens/sorolens/services/indexer/internal/metrics"
)

func gatherLastSuccessfulPass(t *testing.T, r *metrics.Recorder) float64 {
	t.Helper()
	mfs, err := r.Registry().Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	for _, mf := range mfs {
		if mf.GetName() != "sorolens_indexer_last_successful_pass_timestamp_seconds" {
			continue
		}
		if len(mf.GetMetric()) == 0 {
			return 0
		}
		return mf.GetMetric()[0].GetGauge().GetValue()
	}
	return 0
}

func TestPoller_LastSuccessfulPassTimestamp_RecordedOnSuccessOnly(t *testing.T) {
	t.Parallel()

	store := newFakeStore(nil)
	rec := metrics.New()
	rec.RecordSuccessfulPass(time.Unix(123, 0))

	p := New(&fakeRPC{}, store, newFakeRedis(), testConfig(), testLogger())
	p.SetMetrics(rec)

	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error on success: %v", err)
	}
	if got := gatherLastSuccessfulPass(t, rec); got <= 123 {
		t.Fatalf("successful pass did not advance timestamp gauge: got %v", got)
	}

	prior := gatherLastSuccessfulPass(t, rec)
	failingStore := newFakeStore(nil)
	failingStore.listErr = errors.New("boom")
	p2 := New(&fakeRPC{}, failingStore, newFakeRedis(), testConfig(), testLogger())
	p2.SetMetrics(rec)
	if err := p2.Run(context.Background(), "once"); err == nil {
		t.Fatal("expected error on failing pass")
	}
	if got := gatherLastSuccessfulPass(t, rec); got != prior {
		t.Fatalf("failed pass changed timestamp: got %v, want %v", got, prior)
	}
}

func TestPoller_LastSuccessfulPassTimestamp_NilMetricsNoPanic(t *testing.T) {
	t.Parallel()
	p := New(&fakeRPC{}, newFakeStore(nil), newFakeRedis(), testConfig(), testLogger())
	if err := p.Run(context.Background(), "once"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}