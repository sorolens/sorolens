/**
 * Tests for apps/web/lib/resourceTrend.ts (issues #184, #600).
 *
 * The chart must load from the server aggregation endpoint in one request,
 * not by paging through raw invocations.
 */

import { describe, expect, it, vi, beforeEach } from "vitest";
import {
  getResourceTrend,
  resourceTrendWindow,
  resourceTrendCsv,
} from "./resourceTrend";

const mockGetContractResourceTrend = vi.fn();

vi.mock("@/lib/api", () => ({
  getContractResourceTrend: (...args: unknown[]) =>
    mockGetContractResourceTrend(...args),
}));

describe("getResourceTrend", () => {
  beforeEach(() => {
    mockGetContractResourceTrend.mockReset();
  });

  it("returns the server buckets from one request", async () => {
    mockGetContractResourceTrend.mockResolvedValue({
      days: 30,
      points: [
        {
          date: "2026-07-03",
          avg_cpu_insn: 2000,
          avg_mem_byte: 600,
          avg_fee: 150,
          count: 2,
        },
      ],
    });

    const points = await getResourceTrend("CCONTRACT", 30);

    expect(mockGetContractResourceTrend).toHaveBeenCalledTimes(1);
    expect(mockGetContractResourceTrend).toHaveBeenCalledWith("CCONTRACT", 30);
    expect(points).toEqual([
      {
        date: "2026-07-03",
        avg_cpu_insn: 2000,
        avg_mem_byte: 600,
        avg_fee: 150,
        count: 2,
      },
    ]);
  });

  it("defaults to a 30-day window", async () => {
    mockGetContractResourceTrend.mockResolvedValue({ days: 30, points: [] });

    await getResourceTrend("CCONTRACT");

    expect(mockGetContractResourceTrend).toHaveBeenCalledWith("CCONTRACT", 30);
  });
});

describe("resource CSV coverage", () => {
  it("uses UTC timestamps, explicit gaps and unit headers without losing real zeros", () => {
    const data = [
      {
        date: "2026-07-01",
        count: 1,
        avg_cpu_insn: 0,
        avg_mem_byte: 0,
        avg_fee: 0,
      },
      {
        date: "2026-07-03",
        count: 0,
        avg_cpu_insn: 0,
        avg_mem_byte: 0,
        avg_fee: 0,
      },
    ];
    expect(
      resourceTrendCsv(resourceTrendWindow(data, 7), [
        "avg_fee",
        "avg_cpu_insn",
      ])
    ).toBe(
      "timestamp_utc,invocations_count,sample_status,avg_cpu_instructions,avg_fee_stroops\r\n" +
        "2026-07-01T00:00:00.000Z,1,observed,0,0\r\n" +
        "2026-07-02T00:00:00.000Z,,missing,,\r\n" +
        "2026-07-03T00:00:00.000Z,0,no_invocations,,\r\n"
    );
  });

  it("uses a calendar window and ignores invalid dates", () => {
    const point = { count: 1, avg_cpu_insn: 1, avg_mem_byte: 2, avg_fee: 3 };
    const data = [
      { ...point, date: "2026-07-01" },
      { ...point, date: "2026-07-30" },
      { ...point, date: "2026-02-30" },
    ];
    expect(resourceTrendWindow(data, 7).map(({ date }) => date)).toEqual([
      "2026-07-24",
      "2026-07-25",
      "2026-07-26",
      "2026-07-27",
      "2026-07-28",
      "2026-07-29",
      "2026-07-30",
    ]);
    expect(resourceTrendWindow(data, 30)).toHaveLength(30);
  });
});
