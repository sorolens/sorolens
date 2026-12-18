package anomaly

import (
	"testing"
	"time"
)

func spikeEvents(t *testing.T, samples []Sample) Anomaly {
	t.Helper()
	anoms := Detect(samples, Config{})
	for _, a := range anoms {
		if a.Metric == "events" {
			return a
		}
	}
	t.Fatalf("expected an events anomaly, got %+v", anoms)
	return Anomaly{}
}

func TestAnomalyReportsBaselineCoverage(t *testing.T) {
	base := steadySeries(15, 100, 0)
	trailing := base[len(base)-1]
	trailing.Events = 10000
	history := base[:len(base)-1]

	t.Run("complete window", func(t *testing.T) {
		samples := append(append([]Sample{}, history...), trailing)
		a := spikeEvents(t, samples)
		if a.ObservedHours != 14 || a.ExpectedHours != 14 {
			t.Fatalf("coverage = %d/%d, want 14/14", a.ObservedHours, a.ExpectedHours)
		}
	})

	t.Run("duplicate hour counts once", func(t *testing.T) {
		samples := append([]Sample{}, history...)
		samples = append(samples, history[5])
		samples = append(samples, trailing)
		a := spikeEvents(t, samples)
		if a.ObservedHours != 14 || a.ExpectedHours != 14 {
			t.Fatalf("coverage = %d/%d, want 14/14", a.ObservedHours, a.ExpectedHours)
		}
	})

	t.Run("missing hour lowers coverage", func(t *testing.T) {
		samples := append([]Sample{}, history[:5]...)
		samples = append(samples, history[6:]...)
		samples = append(samples, trailing)
		a := spikeEvents(t, samples)
		if a.ObservedHours != 13 || a.ExpectedHours != 14 {
			t.Fatalf("coverage = %d/%d, want 13/14", a.ObservedHours, a.ExpectedHours)
		}
	})

	t.Run("observed zero counts as present", func(t *testing.T) {
		samples := append([]Sample{}, history...)
		h := samples[5].At
		samples[5] = Sample{At: h}
		samples = append(samples, trailing)
		a := spikeEvents(t, samples)
		if a.ObservedHours != 14 || a.ExpectedHours != 14 {
			t.Fatalf("coverage = %d/%d, want 14/14", a.ObservedHours, a.ExpectedHours)
		}
	})
}

func TestBaselineCoverageMissingLastHourBeforeTrailing(t *testing.T) {
	history := steadySeries(14, 100, 0)[:13]
	trailing := Sample{At: history[len(history)-1].At.Add(2 * time.Hour), Events: 10000}
	observed, expected := baselineCoverage(history, trailing.At)
	if observed != 13 || expected != 14 {
		t.Fatalf("coverage = %d/%d, want 13/14", observed, expected)
	}
}
