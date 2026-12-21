"use client";

import { useEffect, useState } from "react";
import { useLastUpdated } from "@/hooks/useLastUpdated";
import { useLocale } from "@/lib/i18n";
import { formatRelativeTime } from "@/lib/lastUpdated";

/**
 * Footer line telling users when the data on the current page was last
 * refreshed, so they can spot stale views.
 *
 * The timestamp is written by `fetchJson` on every successful API response, so
 * it advances on its own as pages refetch (navigation, network switch, the
 * events polling fallback). Rendering is hydration-safe: the server snapshot is
 * "never fetched", so the placeholder markup is reused on the client's first
 * render and the timestamp appears immediately after mount.
 */
export function LastUpdated() {
  const { timestamp, resource } = useLastUpdated();
  const { formatDateTime } = useLocale();
  const [now, setNow] = useState(() => Date.now());

  const validTimestamp =
    timestamp !== null &&
    Number.isFinite(timestamp) &&
    !Number.isNaN(new Date(timestamp).getTime())
      ? timestamp
      : null;

  // Keep the "x minutes ago" part honest while a page sits idle.
  useEffect(() => {
    if (validTimestamp === null) return;
    const id = setInterval(() => setNow(Date.now()), 30_000);
    return () => clearInterval(id);
  }, [validTimestamp]);

  if (validTimestamp === null) {
    return (
      <p
        data-testid="last-updated"
        data-state="pending"
        aria-live="polite"
        className="tabular-nums"
      >
        Last updated: no data yet
      </p>
    );
  }

  const iso = new Date(validTimestamp).toISOString();
  const absolute = formatDateTime(validTimestamp, {
    dateStyle: "medium",
    timeStyle: "medium",
  });

  return (
    <p
      data-testid="last-updated"
      data-state="ready"
      aria-live="polite"
      className="tabular-nums"
    >
      Last updated{" "}
      <time dateTime={iso} title={absolute}>
        {absolute}
      </time>{" "}
      <span className="text-[var(--color-text-secondary)]">
        ({formatRelativeTime(validTimestamp, now)})
      </span>
      {resource ? (
        <span className="text-[var(--color-text-secondary)]">
          {" "}
          · {resource}
        </span>
      ) : null}
    </p>
  );
}
