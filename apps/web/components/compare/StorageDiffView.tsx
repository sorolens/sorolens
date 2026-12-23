"use client";

import "./storage-diff.css";
import React, { useEffect, useState, useMemo } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import {
  useStorageDiff,
  formatStorageValue,
  type StorageDurability,
  type StorageDiffEntry,
  type StorageDiffChange,
} from "../../hooks/useStorageDiff";

function csvCell(value: string | number | undefined): string {
  if (value === undefined || value === "") return "";
  return `"${String(value).replace(/"/g, '""')}"`;
}

interface StorageDiffViewProps {
  contractId: string;
  initialFrom?: number;
  initialTo?: number;
  initialPrefix?: string;
  initialDurability?: StorageDurability | "";
}

const groups = ["created", "changed", "removed", "expired"] as const;

type GroupTab = "all" | "created" | "changed" | "removed" | "expired";

export function StorageDiffView({
  contractId,
  initialFrom = 1,
  initialTo = 100,
  initialPrefix = "",
  initialDurability = "",
}: StorageDiffViewProps) {
  const [fromLedger, setFromLedger] = useState<number>(initialFrom);
  const [toLedger, setToLedger] = useState<number>(initialTo);
  const [prefixFilter, setPrefixFilter] = useState<string>(initialPrefix);
  const [durabilityFilter, setDurabilityFilter] = useState<
    StorageDurability | ""
  >(initialDurability);
  const [activeTab, setActiveTab] = useState<GroupTab>("all");

  const { data, loading, error, refetch } = useStorageDiff({
    contractId,
    from: fromLedger,
    to: toLedger,
    prefix: prefixFilter,
    durability: durabilityFilter,
  });

  // Keep the URL in sync so the current view can be shared as a deep link
  // (?from=&to=&prefix=&durability=).
  useEffect(() => {
    if (typeof window === "undefined") return;
    const url = new URL(window.location.href);
    url.searchParams.set("from", String(fromLedger));
    url.searchParams.set("to", String(toLedger));
    if (prefixFilter) url.searchParams.set("prefix", prefixFilter);
    else url.searchParams.delete("prefix");
    if (durabilityFilter) url.searchParams.set("durability", durabilityFilter);
    else url.searchParams.delete("durability");
    window.history.replaceState(window.history.state, "", url.toString());
  }, [fromLedger, toLedger, prefixFilter, durabilityFilter]);

  const all = useMemo(() => {
    const rows: {
      type: (typeof groups)[number];
      item: StorageDiffEntry | StorageDiffChange;
    }[] = [];
    if (data)
      for (const type of groups) {
        for (const item of data[type]) rows.push({ type, item });
      }
    return rows;
  }, [data]);
  const rows =
    activeTab === "all" ? all : all.filter((r) => r.type === activeTab);
  const scroll = React.useRef<HTMLDivElement>(null);
  const list = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scroll.current,
    estimateSize: () => 72,
    overscan: 5,
  });
  const values = ({ type, item }: (typeof all)[number]) => {
    const change = item as StorageDiffChange;
    const entry = item as StorageDiffEntry;
    const value = formatStorageValue(entry.value_decoded, entry.value);
    return type === "changed"
      ? ([
          formatStorageValue(change.old_value_decoded, change.old_value),
          formatStorageValue(change.new_value_decoded, change.new_value),
          change.old_live_until,
          change.new_live_until,
        ] as const)
      : type === "created"
        ? (["", value, "", entry.live_until_ledger] as const)
        : ([value, "", entry.live_until_ledger, ""] as const);
  };
  function download(ext: string) {
    const csv = ext === "CSV";
    const body = csv
      ? [
          "Type,Key,Durability,Old Value,New Value,Old TTL,New TTL",
          ...all.map((row) =>
            [row.type, row.item.key, row.item.durability, ...values(row)]
              .map(csvCell)
              .join(",")
          ),
        ].join("\n") + "\n"
      : JSON.stringify(data, null, 2);
    const link = document.createElement("a");
    link.href = URL.createObjectURL(
      new Blob([body], { type: csv ? "text/csv" : "application/json" })
    );
    link.download = `storage-diff-${contractId}-${fromLedger}-${toLedger}.${ext.toLowerCase()}`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 1000);
  }
  return (
    <section className="storage-diff">
      <div>
        <label>
          From Ledger:{" "}
          <input
            type="number"
            value={fromLedger}
            onChange={(e) => setFromLedger(Number(e.target.value))}
          />
        </label>
        <label>
          To Ledger:{" "}
          <input
            type="number"
            value={toLedger}
            onChange={(e) => setToLedger(Number(e.target.value))}
          />
        </label>
        <input
          aria-label="Key prefix"
          placeholder="Key prefix..."
          value={prefixFilter}
          onChange={(e) => setPrefixFilter(e.target.value)}
        />
        <select
          aria-label="Durability"
          value={durabilityFilter}
          onChange={(e) =>
            setDurabilityFilter(e.target.value as StorageDurability | "")
          }
        >
          <option value="">All Durabilities</option>
          <option value="temporary">Temporary</option>
          <option value="persistent">Persistent</option>
          <option value="instance">Instance</option>
        </select>
        {["CSV", "JSON"].map((ext) => (
          <button
            key={ext}
            onClick={() => download(ext)}
            disabled={!data || loading}
          >
            Export {ext}
          </button>
        ))}
      </div>
      {loading ? (
        <p>Loading storage diff...</p>
      ) : error ? (
        <p role="alert">
          {error} <button onClick={() => refetch()}>Retry</button>
        </p>
      ) : (
        data && (
          <>
            <div>
              {(["all", ...groups] as const).map((group) => (
                <button
                  key={group}
                  aria-pressed={activeTab === group}
                  onClick={() => {
                    setActiveTab(group);
                    if (scroll.current) scroll.current.scrollTop = 0;
                  }}
                >
                  {group.charAt(0).toUpperCase() + group.slice(1)} (
                  {group === "all" ? all.length : data[group].length})
                </button>
              ))}
            </div>
            {data.truncated && (
              <p role="status">
                This diff was truncated. Narrow the range or filters.
              </p>
            )}
            {!rows.length ? (
              <p>
                No storage entry changes found between ledger {fromLedger} and{" "}
                {toLedger}.
              </p>
            ) : (
              <div className="overflow-auto h-[500px]" ref={scroll}>
                <div
                  className="relative"
                  style={{ height: list.getTotalSize() }}
                >
                  {list.getVirtualItems().map(({ index, start, size }) => {
                    const row = rows[index];
                    const [old, next, prevTTL, ttl] = values(row);
                    return (
                      <article
                        key={index}
                        style={{
                          height: size,
                          transform: `translateY(${start}px)`,
                        }}
                      >
                        <div>
                          <b>{row.type}</b> {row.item.durability}{" "}
                          <code>{row.item.key}</code>
                        </div>
                        {row.type === "changed" ? (
                          <>
                            <span>Old: {old || "(none)"}</span> →{" "}
                            <span>New: {next || "(none)"}</span>{" "}
                            <span>
                              TTL: {prevTTL ?? "-"} → {ttl ?? "-"}
                            </span>
                          </>
                        ) : (
                          <>
                            <span>Value: {old || next || "(none)"}</span>{" "}
                            <span>
                              TTL:{" "}
                              {(row.type === "created" ? ttl : prevTTL) ?? "-"}
                            </span>
                          </>
                        )}
                      </article>
                    );
                  })}
                </div>
              </div>
            )}
          </>
        )
      )}
    </section>
  );
}
