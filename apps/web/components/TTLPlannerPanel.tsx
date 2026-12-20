"use client";

import { useEffect, useRef, useState } from "react";
import type { StorageEntry } from "@/lib/types";

interface TTLPlannerPanelProps {
  entries: StorageEntry[];
  currentLedger: number;
  network: string;
}

const WARNING_THRESHOLD_LEDGERS = 34560; // ~2 days at 5s/ledger

interface PlanResult {
  cli_command: string;
  entry_count: number;
  /** The inputs the command was generated for; see planInputKey. */
  inputKey: string;
}

/**
 * Identifies the inputs a plan describes: the selected keys, the network and
 * the extension length. A result is only shown while this still matches.
 */
function planInputKey(
  keys: string[],
  network: string,
  extensionLedgers: number
): string {
  return JSON.stringify({ keys, network, extensionLedgers });
}

export function TTLPlannerPanel({
  entries,
  currentLedger,
  network,
}: TTLPlannerPanelProps) {
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [extensionLedgers, setExtensionLedgers] = useState(120960); // ~7 days
  const [result, setResult] = useState<PlanResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // Bumped whenever the inputs change, so a response to an older request is
  // recognised as late and dropped.
  const requestSeq = useRef(0);

  const nearExpiry = entries.filter(
    (e) =>
      e.ledgers_until_expiry != null &&
      e.ledgers_until_expiry < WARNING_THRESHOLD_LEDGERS
  );
  const listedKeys = nearExpiry.map((e) => e.key_xdr);
  const listedSignature = listedKeys.join("\n");
  // A selected key that a refresh no longer lists is not part of the plan.
  const selectedKeys = listedKeys.filter((key) => selected.has(key)).sort();
  const inputKey = planInputKey(selectedKeys, network, extensionLedgers);

  useEffect(() => {
    const listed = new Set(listedSignature ? listedSignature.split("\n") : []);
    setSelected((prev) => {
      const kept = new Set(Array.from(prev).filter((key) => listed.has(key)));
      return kept.size === prev.size ? prev : kept;
    });
  }, [listedSignature]);

  useEffect(() => {
    requestSeq.current += 1;
    setResult(null);
    setError(null);
    setLoading(false);
  }, [inputKey]);

  if (nearExpiry.length === 0) return null;

  // Checked on render too, so a stale command is never shown even for the
  // render before the effect above clears it.
  const currentResult = result?.inputKey === inputKey ? result : null;

  const toggleEntry = (keyXdr: string) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(keyXdr)) next.delete(keyXdr);
      else next.add(keyXdr);
      return next;
    });
  };

  const toggleAll = () => {
    if (selectedKeys.length === nearExpiry.length) {
      setSelected(new Set());
    } else {
      setSelected(new Set(nearExpiry.map((e) => e.key_xdr)));
    }
  };

  const plan = async () => {
    const seq = ++requestSeq.current;
    const requestKey = inputKey;
    setLoading(true);
    setError(null);
    setResult(null);
    try {
      const keys = selectedKeys;
      const newLiveUntilLedger = currentLedger + extensionLedgers;
      const res = await fetch("/api/ttl-planner", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ keys, newLiveUntilLedger, network }),
      });
      if (!res.ok) {
        const text = await res.text();
        throw new Error(text || `HTTP ${res.status}`);
      }
      const body = await res.json();
      if (seq !== requestSeq.current) return;
      setResult({ ...body, inputKey: requestKey });
    } catch (e) {
      if (seq !== requestSeq.current) return;
      setError(String(e));
    } finally {
      if (seq === requestSeq.current) setLoading(false);
    }
  };

  return (
    <section className="rounded-lg border border-[var(--color-border)] p-4">
      <h3 className="mb-2 text-sm font-semibold">TTL Extension Planner</h3>
      <p className="mb-3 text-xs text-[var(--color-text-muted)]">
        {nearExpiry.length} entr{nearExpiry.length === 1 ? "y" : "ies"} expiring
        within 2 days. Select entries and generate an unsigned extension
        command.
      </p>

      <ul className="mb-3 max-h-40 space-y-1 overflow-y-auto text-xs">
        {nearExpiry.map((e) => (
          <li key={e.key_xdr} className="flex items-center gap-2">
            <input
              type="checkbox"
              checked={selected.has(e.key_xdr)}
              onChange={() => toggleEntry(e.key_xdr)}
              aria-label={`Select entry ${e.key_xdr.slice(0, 12)}`}
            />
            <span className="font-mono">
              {e.key_xdr.length > 24 ? e.key_xdr.slice(0, 24) + "…" : e.key_xdr}
            </span>
            <span className="ml-auto text-[var(--color-danger)]">
              {e.ledgers_until_expiry} ledgers
            </span>
          </li>
        ))}
      </ul>

      <div className="mb-3 flex flex-wrap items-center gap-3">
        <button onClick={toggleAll} className="text-xs underline" type="button">
          {selectedKeys.length === nearExpiry.length
            ? "Deselect all"
            : "Select all expiring"}
        </button>
        <label className="flex items-center gap-1 text-xs">
          Extend by
          <input
            type="number"
            value={extensionLedgers}
            min={1}
            onChange={(e) => setExtensionLedgers(Number(e.target.value))}
            className="w-20 rounded border px-1 text-xs"
            aria-label="Extension ledgers"
          />
          ledgers (~{Math.round((extensionLedgers * 5) / 86400)}d)
        </label>
      </div>

      <button
        onClick={plan}
        disabled={selectedKeys.length === 0 || loading}
        type="button"
        className="rounded bg-[var(--color-primary)] px-3 py-1 text-xs text-white disabled:opacity-50"
      >
        {loading ? "Planning…" : "Generate CLI Command"}
      </button>

      {error && (
        <p className="mt-2 text-xs text-[var(--color-danger)]">{error}</p>
      )}

      {currentResult && (
        <div className="mt-3">
          <p className="mb-1 text-xs text-[var(--color-text-muted)]">
            {currentResult.entry_count === 1
              ? "1 entry"
              : `${currentResult.entry_count} entries`}{" "}
            · no private key needed
          </p>
          <pre className="overflow-x-auto rounded bg-[var(--color-surface-elevated)] p-2 text-xs">
            {currentResult.cli_command}
          </pre>
          <button
            onClick={() =>
              navigator.clipboard.writeText(currentResult.cli_command)
            }
            type="button"
            className="mt-1 text-xs underline"
          >
            Copy to clipboard
          </button>
        </div>
      )}
    </section>
  );
}
