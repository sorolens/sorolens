import { describe, expect, it } from "vitest";
import {
  COMPARE_METRICS,
  bestFor,
  deltaTone,
  differenceFromBaseline,
  formatSignedDifference,
  metricValue,
  worsePercent,
} from "./compare";
import type { CompareContractEntry } from "./types";

function entry(overrides: Partial<CompareContractEntry>): CompareContractEntry {
  return {
    id: "C1",
    network: "testnet",
    label: "",
    status: "active",
    tracked: true,
    has_data: true,
    event_count: 0,
    invocation_count: 0,
    avg_cpu: 0,
    avg_fee: 0,
    health_score: null,
    last_synced_ledger: 0,
    event_volume: [],
    ...overrides,
  };
}

const eventSpec = COMPARE_METRICS.find((m) => m.key === "event_count")!;
const cpuSpec = COMPARE_METRICS.find((m) => m.key === "avg_cpu")!;
const healthSpec = COMPARE_METRICS.find((m) => m.key === "health_score")!;

describe("deltaTone (higher is better)", () => {
  it("flags >20% worse as warning and >50% worse as danger", () => {
    expect(deltaTone(100, 100, true)).toBe("neutral");
    expect(deltaTone(85, 100, true)).toBe("neutral"); // 15% worse
    expect(deltaTone(79, 100, true)).toBe("warning"); // 21% worse
    expect(deltaTone(75, 100, true)).toBe("warning"); // 25% worse
    expect(deltaTone(49, 100, true)).toBe("danger"); // 51% worse
  });
});

describe("deltaTone (lower is better)", () => {
  it("treats a higher value as worse", () => {
    expect(deltaTone(100, 100, false)).toBe("neutral");
    expect(deltaTone(110, 100, false)).toBe("neutral"); // 10% worse
    expect(deltaTone(125, 100, false)).toBe("warning"); // 25% worse
    expect(deltaTone(160, 100, false)).toBe("danger"); // 60% worse
  });
});

describe("deltaTone edge cases", () => {
  it("is neutral when the best value is missing or non-positive", () => {
    expect(deltaTone(10, null, true)).toBe("neutral");
    expect(deltaTone(null, 100, true)).toBe("neutral");
    expect(deltaTone(5, 0, true)).toBe("neutral");
  });
});

describe("worsePercent", () => {
  it("returns the ratio only when the value is actually worse", () => {
    expect(worsePercent(50, 100, true)).toBeCloseTo(0.5);
    expect(worsePercent(120, 100, false)).toBeCloseTo(0.2);
    expect(worsePercent(100, 100, true)).toBeNull();
    expect(worsePercent(150, 100, true)).toBeNull(); // better, not worse
    expect(worsePercent(null, 100, true)).toBeNull();
  });
});

describe("bestFor", () => {
  const entries = [
    entry({ id: "a", event_count: 5, avg_cpu: 300 }),
    entry({ id: "b", event_count: 40, avg_cpu: 100 }),
    entry({ id: "c", has_data: false, event_count: 0, avg_cpu: 0 }),
  ];

  it("picks the max for higher-is-better metrics", () => {
    expect(bestFor(eventSpec, entries)).toBe(40);
  });

  it("picks the min for lower-is-better metrics", () => {
    expect(bestFor(cpuSpec, entries)).toBe(100);
  });

  it("ignores contracts with no data", () => {
    const onlyNoData = [entry({ id: "x", has_data: false, event_count: 999 })];
    expect(bestFor(eventSpec, onlyNoData)).toBeNull();
  });
});

describe("metricValue", () => {
  it("returns null for a contract with no data", () => {
    expect(
      metricValue(entry({ has_data: false, event_count: 7 }), eventSpec)
    ).toBeNull();
  });

  it("returns null for an uncomputed health score", () => {
    expect(metricValue(entry({ health_score: null }), healthSpec)).toBeNull();
    expect(metricValue(entry({ health_score: 0 }), healthSpec)).toBe(0);
  });
});

describe("missing metrics versus genuine zeros", () => {
  // Mirrors the cell in CompareColumn: a null metric uses the "—" fallback,
  // anything else is a measurement rendered with the metric's formatter.
  const display = (
    e: CompareContractEntry,
    spec: (typeof COMPARE_METRICS)[number]
  ) => {
    const value = metricValue(e, spec);
    return value === null ? "—" : spec.format(value);
  };

  // Indexed contract that genuinely measured zero for every metric.
  const zeroActivity = entry({
    id: "zero",
    has_data: true,
    event_count: 0,
    invocation_count: 0,
    avg_cpu: 0,
    avg_fee: 0,
    health_score: 0,
  });
  // Indexed contract whose optional fields are absent (no health score yet).
  const absentOptional = entry({
    id: "absent",
    has_data: true,
    event_count: 12,
    invocation_count: 4,
    avg_cpu: 250,
    avg_fee: 100,
    health_score: null,
  });
  // "all" window: no sample window exists for the averages, so they are null.
  const noSampleWindow = entry({
    id: "no-window",
    has_data: true,
    event_count: 30,
    invocation_count: 9,
    avg_cpu: null,
    avg_fee: null,
    health_score: 80,
  });
  // Contract with nothing indexed at all.
  const noData = entry({ id: "empty", has_data: false });

  const fixtures = [zeroActivity, absentOptional, noSampleWindow, noData];

  it("displays a measured zero as a value, not the missing fallback", () => {
    for (const spec of COMPARE_METRICS) {
      expect(metricValue(zeroActivity, spec)).toBe(0);
      expect(display(zeroActivity, spec)).toBe("0");
    }
  });

  it("uses the fallback for an absent optional field and keeps the rest", () => {
    expect(metricValue(absentOptional, healthSpec)).toBeNull();
    expect(display(absentOptional, healthSpec)).toBe("—");
    expect(display(absentOptional, eventSpec)).toBe("12");
    expect(display(absentOptional, cpuSpec)).toBe("250");
  });

  it("uses the fallback for averages when there is no sample window", () => {
    const feeSpec = COMPARE_METRICS.find((m) => m.key === "avg_fee")!;
    expect(display(noSampleWindow, cpuSpec)).toBe("—");
    expect(display(noSampleWindow, feeSpec)).toBe("—");
    expect(display(noSampleWindow, eventSpec)).toBe("30");
    expect(display(noSampleWindow, healthSpec)).toBe("80");
  });

  it("uses the fallback for every metric when nothing is indexed", () => {
    for (const spec of COMPARE_METRICS) {
      expect(display(noData, spec)).toBe("—");
    }
  });

  it("lets a zero win best while missing values never do", () => {
    // Zero is the best (lowest) CPU; the null average is skipped, not read as 0.
    expect(
      bestFor(cpuSpec, [absentOptional, noSampleWindow, zeroActivity])
    ).toBe(0);
    expect(bestFor(cpuSpec, [noSampleWindow, noData])).toBeNull();
    // A measured zero is still a best when it is the only measurement.
    expect(bestFor(eventSpec, [zeroActivity, noData])).toBe(0);
    expect(bestFor(healthSpec, [absentOptional, noData])).toBeNull();
  });

  it("keeps a zero baseline's absolute difference and drops only the percent", () => {
    const difference = differenceFromBaseline(
      metricValue(absentOptional, eventSpec),
      metricValue(zeroActivity, eventSpec)
    );
    expect(difference).toEqual({ absolute: 12, percent: null });
    expect(formatSignedDifference(difference!, eventSpec)).toBe("+12");
    // Missing on either side has no difference at all.
    expect(
      differenceFromBaseline(
        metricValue(noSampleWindow, cpuSpec),
        metricValue(zeroActivity, cpuSpec)
      )
    ).toBeNull();
    expect(
      differenceFromBaseline(
        metricValue(zeroActivity, healthSpec),
        metricValue(absentOptional, healthSpec)
      )
    ).toBeNull();
  });

  it("never emits NaN for any metric, contract or baseline", () => {
    for (const spec of COMPARE_METRICS) {
      const best = bestFor(spec, fixtures);
      expect(Number.isNaN(best)).toBe(false);
      for (const e of fixtures) {
        const value = metricValue(e, spec);
        expect(display(e, spec)).not.toContain("NaN");
        expect(deltaTone(value, best, spec.higherIsBetter)).toMatch(
          /^(neutral|warning|danger)$/
        );
        const pct = worsePercent(value, best, spec.higherIsBetter);
        expect(Number.isNaN(pct)).toBe(false);
        for (const base of fixtures) {
          const difference = differenceFromBaseline(
            value,
            metricValue(base, spec)
          );
          if (difference === null) continue;
          expect(Number.isNaN(difference.absolute)).toBe(false);
          expect(Number.isNaN(difference.percent)).toBe(false);
          expect(formatSignedDifference(difference, spec)).not.toContain("NaN");
        }
      }
    }
  });
});
