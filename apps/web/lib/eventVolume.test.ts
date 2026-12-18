import { describe, expect, it } from "vitest";
import { compareEventVolume } from "./eventVolume";

const point = (date: string, count: number) => ({ date, count, ledger: 1 });

describe("event interval comparisons", () => {
  it("sorts chronologically, preserves zero and signs increases and decreases", () => {
    const input = [
      point("2026-07-03", 2),
      point("2026-07-01", 0),
      point("2026-07-02", 5),
    ];
    expect(
      compareEventVolume(input).map(({ previousCount, difference }) => [
        previousCount,
        difference,
      ])
    ).toEqual([
      [null, null],
      [0, 5],
      [5, -3],
    ]);
    expect(input[0].date).toBe("2026-07-03");
  });

  it("does not compare across missing daily or hourly buckets", () => {
    expect(
      compareEventVolume([point("2026-07-01", 5), point("2026-07-03", 10)])[1]
        .difference
    ).toBeNull();
    const result = compareEventVolume([
      point("2026-07-01 00:00", 2),
      point("2026-07-01 02:00", 0),
      point("2026-07-01 03:00", 0),
    ]);
    expect(result.map(({ difference }) => difference)).toEqual([null, null, 0]);
    expect(result[2].previousCount).toBe(0);
  });

  it("does not invent a comparison for an unknown interval or first point", () => {
    expect(compareEventVolume([point("unknown", 5)])[0].difference).toBeNull();
    expect(
      compareEventVolume([point("2026-07-01", 5)])[0].previousCount
    ).toBeNull();
  });
});
