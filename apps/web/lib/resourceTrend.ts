import { getContractResourceTrend } from "@/lib/api";
import type { ResourceTrendPoint } from "@/lib/types";

/**
 * Daily resource-usage trend for one contract (issue #184).
 *
 * The API aggregates CPU, memory and fee into one bucket per UTC day, so the
 * chart loads in a single request (issue #600). This replaces the previous
 * implementation, which paged through up to 2,000 raw invocations on every
 * contract page load.
 */
export async function getResourceTrend(
  id: string,
  days = 30
): Promise<ResourceTrendPoint[]> {
  const response = await getContractResourceTrend(id, days);
  return response.points;
}

export const RESOURCE_SERIES = [
  {
    key: "avg_cpu_insn",
    label: "Avg CPU (insn)",
    header: "avg_cpu_instructions",
    axis: "cpu",
    color: "var(--color-chart-1)",
  },
  {
    key: "avg_mem_byte",
    label: "Avg memory (bytes)",
    header: "avg_memory_bytes",
    axis: "mem",
    color: "var(--color-chart-2)",
  },
  {
    key: "avg_fee",
    label: "Avg fee (stroops)",
    header: "avg_fee_stroops",
    axis: "fee",
    color: "var(--color-chart-3)",
  },
] as const;

export type ResourceSeriesKey = (typeof RESOURCE_SERIES)[number]["key"];

interface ResourceSample {
  date: string;
  count: number | null;
  status: "observed" | "no_invocations" | "missing";
  avg_cpu_insn: number | null;
  avg_mem_byte: number | null;
  avg_fee: number | null;
}

const DAY_MS = 86_400_000;

/** One UTC calendar window shared by the chart and its export. */
export function resourceTrendWindow(
  data: ResourceTrendPoint[],
  days: 7 | 14 | 30
): ResourceSample[] {
  const byDay = new Map<number, ResourceTrendPoint>();
  for (const point of data) {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(point.date)) continue;
    const at = Date.parse(`${point.date}T00:00:00.000Z`);
    if (
      !Number.isFinite(at) ||
      new Date(at).toISOString().slice(0, 10) !== point.date
    )
      continue;
    byDay.set(at, point);
  }
  const dates = [...byDay.keys()].sort((a, b) => a - b);
  if (dates.length === 0) return [];
  const end = dates[dates.length - 1];
  const start = Math.max(dates[0], end - (days - 1) * DAY_MS);
  const samples: ResourceSample[] = [];
  for (let at = start; at <= end; at += DAY_MS) {
    const point = byDay.get(at);
    const value = (key: ResourceSeriesKey) =>
      point && point.count !== 0 && Number.isFinite(point[key])
        ? point[key]
        : null;
    samples.push({
      date: new Date(at).toISOString().slice(0, 10),
      count: point?.count ?? null,
      status: !point
        ? "missing"
        : point.count === 0
          ? "no_invocations"
          : "observed",
      avg_cpu_insn: value("avg_cpu_insn"),
      avg_mem_byte: value("avg_mem_byte"),
      avg_fee: value("avg_fee"),
    });
  }
  return samples;
}

/** Fixed ISO timestamps, numeric cells and explicit coverage preserve gaps and zeros. */
export function resourceTrendCsv(
  samples: ResourceSample[],
  selected: ResourceSeriesKey[]
): string {
  const series = RESOURCE_SERIES.filter((entry) =>
    selected.includes(entry.key)
  );
  const rows = [
    [
      "timestamp_utc",
      "invocations_count",
      "sample_status",
      ...series.map((entry) => entry.header),
    ],
    ...samples.map((sample) => [
      `${sample.date}T00:00:00.000Z`,
      sample.count,
      sample.status,
      ...series.map((entry) => sample[entry.key]),
    ]),
  ];
  // Every cell is a validated date, fixed label or number, never arbitrary text.
  return (
    rows.map((row) => row.map((value) => value ?? "").join(",")).join("\r\n") +
    "\r\n"
  );
}
