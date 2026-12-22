"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { getCompare, listContractsAll } from "@/lib/api";
import { getCompareAllEntries } from "@/lib/compareAll";
import type {
  CompareContractEntry,
  ContractSummary,
  TimeWindow,
} from "@/lib/types";
import { ContractSelector } from "./ContractSelector";
import { CompareColumn } from "./CompareColumn";
import { WindowSelector } from "@/components/WindowSelector";

interface CompareViewProps {
  /** Valid contract IDs parsed from ?ids= on the server-rendered page. */
  initialIds: string[];
  initialWindow: TimeWindow;
  /** ?ids= entries the server dropped as malformed (issue #607). */
  droppedInvalid?: number;
  /** Valid ?ids= entries dropped because more than 4 were supplied. */
  truncatedExtra?: number;
}

/**
 * Client half of the /compare page. It owns the picker state, fetches the
 * unified comparison from GET /api/v1/compare in one round-trip, and mirrors
 * the selection into the URL with router.replace so the view is shareable.
 * The "all" window is assembled client-side (lib/compareAll) because the API
 * only aggregates 24h/7d/30d.
 */
export function CompareView({
  initialIds,
  initialWindow,
  droppedInvalid = 0,
  truncatedExtra = 0,
}: CompareViewProps) {
  const router = useRouter();
  const [contracts, setContracts] = useState<ContractSummary[]>([]);
  const [selectedIds, setSelectedIds] = useState<string[]>(initialIds);
  const [timeWindow, setTimeWindow] = useState<TimeWindow>(initialWindow);
  const [entries, setEntries] = useState<CompareContractEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [baselineId, setBaselineId] = useState("");

  // Tracked contracts that populate the picker.
  useEffect(() => {
    let cancelled = false;
    listContractsAll()
      .then((data) => {
        if (!cancelled) setContracts(data.contracts ?? []);
      })
      .catch(() => {
        if (!cancelled) setContracts([]);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  // Mirror the selection into the URL so a shared /compare?ids=A,B link stays
  // human-readable: URLSearchParams percent-encodes the comma separator to
  // %2C, so swap it back after serialising. The page parses both identically.
  useEffect(() => {
    const params = new URLSearchParams();
    if (selectedIds.length > 0) params.set("ids", selectedIds.join(","));
    if (timeWindow !== "7d") params.set("window", timeWindow);
    const qs = params.toString().replace(/%2C/g, ",");
    router.replace(qs ? `/compare?${qs}` : "/compare", { scroll: false });
  }, [selectedIds, timeWindow, router]);

  // One round-trip for every selected contract.
  useEffect(() => {
    if (selectedIds.length < 2) {
      setEntries([]);
      setError(null);
      return;
    }
    let cancelled = false;
    setLoading(true);
    const comparison =
      timeWindow === "all"
        ? getCompareAllEntries(selectedIds)
        : getCompare(selectedIds, timeWindow).then(
            (data) => data.contracts ?? []
          );
    comparison
      .then((entries) => {
        if (cancelled) return;
        setEntries(entries);
        setError(null);
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        setEntries([]);
        setError(
          err instanceof Error ? err.message : "Failed to load comparison"
        );
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [selectedIds, timeWindow]);

  const columns = entries;
  const baselineEntry =
    columns.find((entry) => entry.id === baselineId) ?? null;
  const activeBaselineId = baselineEntry ? baselineEntry.id : "";

  return (
    <div className="space-y-8">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 className="text-3xl font-bold tracking-tight">
            Compare Contracts
          </h1>
          <p className="mt-2 text-sm text-[var(--color-text-secondary)]">
            Compare up to 4 contracts side by side across networks. Metrics more
            than 20% worse than the best are highlighted amber, and more than
            50% worse in red.
          </p>
        </div>
        {/* WindowSelector defaults to the full TimeWindow set: 24h/7d/30d/all. */}
        <WindowSelector selected={timeWindow} onChange={setTimeWindow} />
      </div>

      {(droppedInvalid > 0 || truncatedExtra > 0) && (
        <div
          role="status"
          data-testid="compare-url-note"
          className="rounded-lg border border-[var(--color-warning)] bg-[var(--color-bg-card)] px-4 py-3 text-sm text-[var(--color-warning)]"
        >
          {droppedInvalid > 0 &&
            `${droppedInvalid} invalid contract ${
              droppedInvalid === 1 ? "ID was" : "IDs were"
            } ignored — contract IDs are 56 characters starting with "C". `}
          {truncatedExtra > 0 &&
            `A comparison holds 4 contracts, so ${truncatedExtra} more ${
              truncatedExtra === 1 ? "was" : "were"
            } dropped.`}
        </div>
      )}

      <ContractSelector
        selected={selectedIds}
        onSelect={setSelectedIds}
        contracts={contracts}
        max={4}
      />

      {error && (
        <div
          className="rounded-lg border border-[var(--color-danger)] bg-[var(--color-bg-card)] px-4 py-3 text-sm text-[var(--color-danger)]"
          role="alert"
        >
          {error}
        </div>
      )}

      {loading && (
        <div role="status" aria-busy="true" aria-label="Loading comparison">
          <span className="sr-only">Loading comparison</span>
          <div
            aria-hidden="true"
            className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4"
          >
            {[1, 2, 3, 4].map((i) => (
              <div
                key={i}
                className="h-72 animate-pulse rounded-xl bg-[var(--color-border)]"
              />
            ))}
          </div>
        </div>
      )}

      {!loading && selectedIds.length < 2 && (
        <div className="rounded-lg border border-dashed border-[var(--color-border)] bg-[var(--color-bg-card)] px-8 py-16 text-center">
          <p className="text-lg font-medium text-[var(--color-text-primary)]">
            Select at least 2 contracts to compare
          </p>
          <p className="mt-2 text-sm text-[var(--color-text-secondary)]">
            Pick from the tracked contracts above, or open a shared
            /compare?ids=A,B link directly.
          </p>
        </div>
      )}

      {!loading && !error && columns.length >= 2 && (
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <label
            htmlFor="compare-baseline"
            className="text-sm font-medium text-[var(--color-text-primary)]"
          >
            Baseline contract
          </label>
          <select
            id="compare-baseline"
            data-testid="compare-baseline-select"
            value={activeBaselineId}
            onChange={(event) => setBaselineId(event.target.value)}
            className="rounded-lg border border-[var(--color-border)] bg-[var(--color-bg-card)] px-3 py-1.5 text-sm text-[var(--color-text-primary)]"
          >
            <option value="">No baseline</option>
            {columns.map((entry) => (
              <option key={entry.id} value={entry.id}>
                {entry.label || entry.id}
              </option>
            ))}
          </select>
        </div>
      )}

      {!loading && !error && columns.length >= 2 && (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {columns.map((entry) => (
            <CompareColumn
              key={entry.id}
              entry={entry}
              entries={columns}
              baseline={baselineEntry}
              isBaseline={entry.id === activeBaselineId}
            />
          ))}
        </div>
      )}
    </div>
  );
}
