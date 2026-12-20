"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { HealthScoreCard } from "@/components/HealthScoreCard";
import { listHealthChecks } from "@/lib/api";
import { formatRelativeTime } from "@/lib/lastUpdated";
import type { HealthCheck } from "@/lib/types";

interface Props {
  contractId: string;
}

/**
 * How many recent health checks the panel loads to find the most recent
 * healthy one. Matches the window the watchdog detail page loads.
 */
const HEALTH_CHECK_LIMIT = 50;

/** The most recent Healthy check, regardless of list order. */
function mostRecentHealthy(checks: HealthCheck[]): HealthCheck | null {
  let latest: HealthCheck | null = null;
  for (const check of checks) {
    if (check.status !== "Healthy") continue;
    const time = Date.parse(check.timestamp);
    if (!Number.isFinite(time)) continue;
    if (!latest || time > Date.parse(latest.timestamp)) latest = check;
  }
  return latest;
}

export function ContractWatchdogPanel({ contractId }: Props) {
  const [history, setHistory] = useState<HealthCheck[] | null>(null);
  const [historyError, setHistoryError] = useState(false);

  // One-shot load of the recent check history; no polling — the panel only
  // reports what the loaded window already contains.
  useEffect(() => {
    let cancelled = false;
    listHealthChecks(contractId, HEALTH_CHECK_LIMIT)
      .then((h) => {
        if (!cancelled) {
          setHistory(h.health_checks ?? []);
          setHistoryError(false);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setHistory(null);
          setHistoryError(true);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [contractId]);

  const lastHealthy = history ? mostRecentHealthy(history) : null;
  const lastHealthyTime = lastHealthy
    ? Date.parse(lastHealthy.timestamp)
    : NaN;

  return (
    <div data-testid="contract-watchdog-panel" className="space-y-6">
      <div className="flex flex-col gap-4 rounded-lg border border-[var(--color-border)] bg-[var(--color-bg-card)] p-6 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h3 className="text-base font-semibold text-[var(--color-text-primary)]">
            Watchdog Monitoring & Alerts
          </h3>
          <p className="mt-1 text-sm text-[var(--color-text-secondary)]">
            Configure automated health probes, anomaly detection, and alert
            rules for this contract.
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Link
            data-testid="watchdog-dashboard-link"
            href={`/watchdog?contract=${encodeURIComponent(contractId)}`}
            className="rounded-lg border border-[var(--color-border)] px-4 py-2 text-sm font-medium text-[var(--color-text-primary)] transition-colors hover:border-[var(--color-accent)]"
          >
            View Watchdog
          </Link>
          <Link
            data-testid="watchdog-new-rule-link"
            href={`/rules/new?contract=${encodeURIComponent(contractId)}`}
            className="rounded-lg bg-[var(--color-accent)] px-4 py-2 text-sm font-semibold text-[var(--color-bg-page)] transition-opacity hover:opacity-90"
          >
            + Create Rule
          </Link>
        </div>
      </div>

      <section
        data-testid="last-healthy-check"
        className="rounded-lg border border-[var(--color-border)] bg-[var(--color-bg-card)] p-4"
      >
        <h4 className="text-sm font-medium text-[var(--color-text-primary)]">
          Last healthy check
        </h4>
        {historyError ? (
          <p className="mt-1 text-sm text-[var(--color-text-secondary)]">
            Health check history is unavailable.
          </p>
        ) : history === null ? (
          <p className="mt-1 text-sm text-[var(--color-text-secondary)]">
            Loading check history…
          </p>
        ) : lastHealthy ? (
          <p className="mt-1 text-sm text-[var(--color-text-primary)]">
            <time dateTime={lastHealthy.timestamp}>
              {new Date(lastHealthy.timestamp).toLocaleString()}
            </time>{" "}
            <span className="text-[var(--color-text-secondary)]">
              ({formatRelativeTime(lastHealthyTime)})
            </span>
          </p>
        ) : (
          <p className="mt-1 text-sm text-[var(--color-text-secondary)]">
            No healthy check in the loaded history.
          </p>
        )}
        {history !== null && !historyError && (
          <p className="mt-2 text-xs text-[var(--color-text-secondary)]">
            {history.length === 0
              ? "No health checks are recorded for this contract yet."
              : history.length >= HEALTH_CHECK_LIMIT
                ? `Based on the ${HEALTH_CHECK_LIMIT} most recent checks loaded; an earlier healthy check may exist beyond this window.`
                : `Based on all ${history.length} recorded check${history.length === 1 ? "" : "s"} loaded.`}
          </p>
        )}
      </section>

      <section>
        <HealthScoreCard contractId={contractId} />
      </section>
    </div>
  );
}
