package resourcelimits_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sorolens/sorolens/services/indexer/internal/resourcelimits"
)

func TestCheckInvocationIdentifiesLimitingResourceAndAmounts(t *testing.T) {
	det := resourcelimits.NewDetector(nil, 0.85)
	ctx := context.Background()

	cpuAlert, cpuUtil := det.CheckInvocation(ctx, "C1", "tx-cpu", "testnet", resourcelimits.ResourceUsage{
		CPUInstructions: 90_000_000,
		MemoryBytes:     10_000_000,
	}, time.Now())
	if cpuAlert == nil {
		t.Fatal("expected CPU alert")
	}
	if cpuUtil.DominantResource != "cpu_instructions" || cpuUtil.DominantUsed != 90_000_000 || cpuUtil.DominantLimit != resourcelimits.DefaultMaxCPUInstructions {
		t.Fatalf("cpu utilisation = %+v", cpuUtil)
	}
	for _, want := range []string{"cpu_instructions", "90000000", "100000000"} {
		if !strings.Contains(cpuAlert.Message, want) {
			t.Errorf("CPU alert message missing %q: %s", want, cpuAlert.Message)
		}
	}

	memUsed := resourcelimits.DefaultMaxMemoryBytes * 88 / 100
	memAlert, memUtil := det.CheckInvocation(ctx, "C1", "tx-mem", "testnet", resourcelimits.ResourceUsage{
		CPUInstructions: 10_000_000,
		MemoryBytes:     memUsed,
	}, time.Now())
	if memAlert == nil {
		t.Fatal("expected memory alert")
	}
	if memUtil.DominantResource != "memory_bytes" || memUtil.DominantUsed != memUsed {
		t.Fatalf("memory utilisation = %+v", memUtil)
	}
	if !strings.Contains(memAlert.Message, "memory_bytes") || !strings.Contains(memAlert.Message, "41943040") {
		t.Errorf("memory alert message = %s", memAlert.Message)
	}
}

func TestComputeUtilisationTieIsDeterministic(t *testing.T) {
	limits := resourcelimits.NetworkLimits{
		MaxCPUInstructions: 1000,
		MaxMemoryBytes:     1000,
		MaxLedgerReadByte:  1000,
		MaxLedgerWriteByte: 1000,
	}
	u := resourcelimits.ComputeUtilisation(resourcelimits.ResourceUsage{
		CPUInstructions: 900,
		MemoryBytes:     900,
		LedgerReadByte:  900,
		LedgerWriteByte: 900,
	}, limits, 0.85)
	if u.DominantResource != "cpu_instructions" {
		t.Fatalf("tie dominant = %q, want cpu_instructions", u.DominantResource)
	}
	if u.DominantUsed != 900 || u.DominantLimit != 1000 {
		t.Fatalf("tie used/limit = %d/%d, want 900/1000", u.DominantUsed, u.DominantLimit)
	}
}

func TestComputeUtilisationIgnoresAbsentLimits(t *testing.T) {
	limits := resourcelimits.NetworkLimits{MaxCPUInstructions: 1000}
	u := resourcelimits.ComputeUtilisation(resourcelimits.ResourceUsage{
		CPUInstructions: 500,
		MemoryBytes:     1_000_000,
		LedgerReadByte:  1_000_000,
		LedgerWriteByte: 1_000_000,
	}, limits, 0.85)
	if u.DominantResource != "cpu_instructions" {
		t.Fatalf("dominant = %q, want cpu_instructions", u.DominantResource)
	}
	if u.MemoryBytesRatio != 0 || u.LedgerReadByteRatio != 0 || u.LedgerWriteByteRatio != 0 {
		t.Fatalf("absent limit ratios should be zero: %+v", u)
	}
	if u.NearLimit {
		t.Fatalf("unexpected near-limit for valid CPU ratio %.2f", u.MaxRatio)
	}

	allAbsent := resourcelimits.ComputeUtilisation(resourcelimits.ResourceUsage{CPUInstructions: 1_000_000}, resourcelimits.NetworkLimits{}, 0.85)
	if allAbsent.MaxRatio != 0 || allAbsent.NearLimit || allAbsent.DominantResource != "" {
		t.Fatalf("all-absent limits = %+v", allAbsent)
	}
	det := resourcelimits.NewDetector(nil, 0.85)
	cache := resourcelimits.NewLimitsCache()
	cache.SetLimits("empty", resourcelimits.NetworkLimits{})
	det = resourcelimits.NewDetector(cache, 0.85)
	alert, _ := det.CheckInvocation(context.Background(), "C1", "tx", "empty", resourcelimits.ResourceUsage{CPUInstructions: 1_000_000}, time.Now())
	if alert != nil {
		t.Fatalf("absent limits must not emit an alert: %+v", alert)
	}
}
