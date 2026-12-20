"use client";

import { useMemo, useState } from "react";
import {
  LineChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
} from "recharts";
import type { ResourceTrendPoint } from "@/lib/types";
import {
  RESOURCE_SERIES,
  resourceTrendWindow,
  resourceTrendCsv,
  type ResourceSeriesKey,
} from "@/lib/resourceTrend";

interface ResourceTrendChartProps {
  data: ResourceTrendPoint[];
}

/**
 * Avg CPU / memory / fee per invocation per day over the last 30 days.
 * Each series gets its own Y axis because the units differ by orders of
 * magnitude (instructions vs bytes vs stroops).
 */
export function ResourceTrendChart({ data }: ResourceTrendChartProps) {
  const [days, setDays] = useState<7 | 14 | 30>(30);
  const [selected, setSelected] = useState<ResourceSeriesKey[]>(
    RESOURCE_SERIES.map((series) => series.key)
  );
  const samples = useMemo(() => resourceTrendWindow(data, days), [data, days]);

  const download = () => {
    if (samples.length === 0 || selected.length === 0) return;
    const url = URL.createObjectURL(
      new Blob([resourceTrendCsv(samples, selected)], {
        type: "text/csv;charset=utf-8",
      })
    );
    const link = document.createElement("a");
    link.href = url;
    link.download = `resource-trend-${samples[0].date}-to-${samples[samples.length - 1].date}.csv`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
  };

  if (samples.length === 0) {
    return (
      <div className="flex h-64 items-center justify-center text-sm text-[var(--color-text-secondary)]">
        No resource usage data yet
      </div>
    );
  }

  return (
    <div>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
        <select
          aria-label="Resource trend window"
          value={days}
          onChange={(event) => {
            const value = Number(event.target.value);
            if (value === 7 || value === 14 || value === 30) setDays(value);
          }}
          className="rounded-md border border-[var(--color-border)] bg-[var(--color-bg-card)] px-3 py-1.5 text-sm"
        >
          <option value={7}>Last 7 days</option>
          <option value={14}>Last 14 days</option>
          <option value={30}>Last 30 days</option>
        </select>
        <button
          type="button"
          onClick={download}
          disabled={selected.length === 0}
          className="rounded-md border border-[var(--color-border)] px-3 py-1.5 text-sm disabled:opacity-50"
        >
          Export CSV
        </button>
      </div>
      <fieldset className="mb-3 flex flex-wrap gap-3 text-xs">
        <legend className="sr-only">Visible resource series</legend>
        {RESOURCE_SERIES.map((series) => (
          <label key={series.key} className="flex items-center gap-1.5">
            <input
              type="checkbox"
              checked={selected.includes(series.key)}
              onChange={(event) =>
                setSelected((previous) =>
                  event.target.checked
                    ? [...previous, series.key]
                    : previous.filter((key) => key !== series.key)
                )
              }
            />
            <span style={{ color: series.color }}>{series.label}</span>
          </label>
        ))}
      </fieldset>
      <ResponsiveContainer width="100%" height={288}>
        <LineChart
          data={samples}
          margin={{ top: 8, right: 8, left: 0, bottom: 0 }}
        >
          <CartesianGrid
            strokeDasharray="3 3"
            stroke="var(--color-chart-grid)"
          />
          <XAxis
            dataKey="date"
            tick={{ fontSize: 11, fill: "var(--color-chart-axis)" }}
            tickLine={false}
            axisLine={false}
          />
          <YAxis
            yAxisId="cpu"
            tick={{ fontSize: 11, fill: "var(--color-chart-axis)" }}
            tickLine={false}
            axisLine={false}
            width={48}
          />
          <YAxis yAxisId="mem" hide domain={["auto", "auto"]} />
          <YAxis yAxisId="fee" hide domain={["auto", "auto"]} />
          <Tooltip
            contentStyle={{
              background: "var(--color-chart-tooltip-bg)",
              border: "1px solid var(--color-chart-tooltip-border)",
              borderRadius: "0.5rem",
              fontSize: "0.875rem",
              color: "var(--color-text-primary)",
            }}
          />
          {RESOURCE_SERIES.filter((series) =>
            selected.includes(series.key)
          ).map((series) => (
            <Line
              key={series.key}
              yAxisId={series.axis}
              type="monotone"
              dataKey={series.key}
              name={series.label}
              stroke={series.color}
              strokeWidth={2}
              dot={false}
              connectNulls={false}
            />
          ))}
        </LineChart>
      </ResponsiveContainer>
    </div>
  );
}
