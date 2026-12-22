import { useRef } from "react";
import type { TimeWindow } from "@/lib/types";

const WINDOWS: { label: string; value: TimeWindow }[] = [
  { label: "24h", value: "24h" },
  { label: "7d", value: "7d" },
  { label: "30d", value: "30d" },
  { label: "All", value: "all" },
];

interface WindowSelectorProps {
  selected: TimeWindow;
  onChange: (window: TimeWindow) => void;
  /** Optional subset/order of windows to show. Defaults to all of them. */
  options?: TimeWindow[];
  /** Windows shown but not selectable, e.g. ranges with no data yet. */
  disabledOptions?: TimeWindow[];
}

export function WindowSelector({
  selected,
  onChange,
  options,
  disabledOptions = [],
}: WindowSelectorProps) {
  const buttonRefs = useRef(new Map<TimeWindow, HTMLButtonElement>());

  const windows = options
    ? options
        .map((value) => WINDOWS.find((w) => w.value === value))
        .filter((w): w is { label: string; value: TimeWindow } => Boolean(w))
    : WINDOWS;
  const enabled = windows.filter((w) => !disabledOptions.includes(w.value));

  // Home and End jump to the first and last window that can be chosen,
  // skipping disabled ones, and select it like a click would.
  const handleKeyDown = (e: React.KeyboardEvent<HTMLButtonElement>) => {
    if (e.key !== "Home" && e.key !== "End") return;
    const target = e.key === "Home" ? enabled[0] : enabled[enabled.length - 1];
    if (!target) return;
    e.preventDefault();
    buttonRefs.current.get(target.value)?.focus();
    if (target.value !== selected) onChange(target.value);
  };

  return (
    <div
      role="group"
      aria-label="Time window"
      className="flex gap-1 rounded-lg bg-[var(--color-bg-card)] p-1"
    >
      {windows.map((w) => {
        const isDisabled = disabledOptions.includes(w.value);
        return (
          <button
            key={w.value}
            ref={(el) => {
              if (el) buttonRefs.current.set(w.value, el);
              else buttonRefs.current.delete(w.value);
            }}
            type="button"
            aria-pressed={selected === w.value}
            disabled={isDisabled}
            onClick={() => onChange(w.value)}
            onKeyDown={handleKeyDown}
            className={`rounded-md px-3 py-1.5 text-sm font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50 ${
              selected === w.value
                ? "bg-[var(--color-accent)] text-[var(--color-bg-page)]"
                : "text-[var(--color-text-secondary)] hover:text-[var(--color-text-primary)]"
            }`}
          >
            {w.label}
          </button>
        );
      })}
    </div>
  );
}
