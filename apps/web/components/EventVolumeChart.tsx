"use client";

import { useMemo } from "react";
import {
  AreaChart,
  Area,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
} from "recharts";
import type { VolumePoint } from "@/lib/types";
import { compareEventVolume } from "@/lib/eventVolume";

interface EventVolumeChartProps {
  data: VolumePoint[];
}

export function EventVolumeChart({ data }: EventVolumeChartProps) {
  const comparisons = useMemo(() => compareEventVolume(data), [data]);
  if (data.length === 0) {
    return (
      <div className="flex h-64 items-center justify-center text-sm text-[var(--color-text-secondary)]">
        No event volume data
      </div>
    );
  }

  return (
    <ResponsiveContainer width="100%" height={256}>
      <AreaChart
        data={comparisons}
        margin={{ top: 8, right: 8, left: 0, bottom: 0 }}
      >
        <defs>
          <linearGradient id="eventVolumeGradient" x1="0" y1="0" x2="0" y2="1">
            <stop
              offset="5%"
              stopColor="var(--color-chart-1)"
              stopOpacity={0.3}
            />
            <stop
              offset="95%"
              stopColor="var(--color-chart-1)"
              stopOpacity={0}
            />
          </linearGradient>
        </defs>
        <CartesianGrid strokeDasharray="3 3" stroke="var(--color-chart-grid)" />
        <XAxis
          dataKey="date"
          tick={{ fontSize: 11, fill: "var(--color-chart-axis)" }}
          tickLine={false}
          axisLine={false}
        />
        <YAxis
          tick={{ fontSize: 11, fill: "var(--color-chart-axis)" }}
          tickLine={false}
          axisLine={false}
          width={40}
        />
        <Tooltip
          content={({ active, payload }) => {
            const point = payload?.[0]?.payload as
              (typeof comparisons)[number] | undefined;
            if (!active || !point) return null;
            return (
              <div className="rounded-lg border border-[var(--color-chart-tooltip-border)] bg-[var(--color-chart-tooltip-bg)] p-3 text-xs text-[var(--color-text-primary)]">
                <p className="mb-2 font-medium">{point.date}</p>
                <dl>
                  <dt>Events</dt>
                  <dd>{point.count.toLocaleString()}</dd>
                  <dt>Previous interval</dt>
                  <dd>
                    {point.previousCount === null
                      ? "Not available"
                      : point.previousCount.toLocaleString()}
                  </dd>
                  <dt>Change</dt>
                  <dd>
                    {point.difference === null
                      ? "Not available"
                      : `${point.difference > 0 ? "+" : ""}${point.difference.toLocaleString()}`}
                  </dd>
                </dl>
              </div>
            );
          }}
          contentStyle={{
            background: "var(--color-chart-tooltip-bg)",
            border: "1px solid var(--color-chart-tooltip-border)",
            borderRadius: "0.5rem",
            fontSize: "0.875rem",
            color: "var(--color-text-primary)",
          }}
        />
        <Area
          type="monotone"
          dataKey="count"
          stroke="var(--color-chart-1)"
          fill="url(#eventVolumeGradient)"
          strokeWidth={2}
        />
      </AreaChart>
    </ResponsiveContainer>
  );
}
