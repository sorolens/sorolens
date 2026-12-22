"use client";

import {
  createContext,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { decode, type DecodedScVal, type DecodedMapEntry } from "@sorolens/xdr";

interface ScValTreeProps {
  label: string;
  xdr?: string;
  decoded?: DecodedScVal | unknown;
  path: string;
  defaultExpanded?: boolean;
}

function getTypeColor(type: string): string {
  switch (type.toLowerCase()) {
    case "symbol":
      return "bg-[var(--color-warning-bg)] text-[var(--color-warning-text)] border-[var(--color-warning-border)]";
    case "string":
      return "bg-[var(--color-warning-bg)] text-[var(--color-warning-text)] border-[var(--color-warning-border)]";
    case "address":
      return "bg-[var(--color-safe-bg)] text-[var(--color-safe)] border-[var(--color-safe-border)]";
    case "vec":
      return "bg-[var(--color-info-bg)] text-[var(--color-info-text)] border-[var(--color-info-border)]";
    case "map":
      return "bg-[var(--color-accent-bg)] text-[var(--color-accent-text)] border-[var(--color-accent-border)]";
    case "i128":
    case "u128":
    case "i64":
    case "u64":
    case "i32":
    case "u32":
      return "bg-[var(--color-info-bg)] text-[var(--color-info-text)] border-[var(--color-info-border)]";
    case "bytes":
      return "bg-[var(--color-accent-bg)] text-[var(--color-accent-text)] border-[var(--color-accent-border)]";
    case "bool":
      return "bg-[var(--color-danger-bg)] text-[var(--color-danger-text)] border-[var(--color-danger-border)]";
    case "error":
      return "bg-[var(--color-danger-bg)] text-[var(--color-danger-text)] border-[var(--color-danger)]";
    default:
      return "bg-[var(--color-bg-card)] text-[var(--color-text-secondary)] border-[var(--color-border)]";
  }
}

/** Decodes a node's input the same way for rendering and for search. */
function resolveScVal(
  xdr: string | undefined,
  initialDecoded: unknown
): { scVal: DecodedScVal; isDecodeError: boolean } {
  if (xdr) {
    try {
      const scVal = decode(xdr);
      return { scVal, isDecodeError: scVal.type === "error" };
    } catch {
      return {
        scVal: { type: "error", value: null, human: "<decode_error>" },
        isDecodeError: true,
      };
    }
  }
  if (
    initialDecoded &&
    typeof initialDecoded === "object" &&
    "type" in initialDecoded
  ) {
    const scVal = initialDecoded as DecodedScVal;
    return { scVal, isDecodeError: scVal.type === "error" };
  }
  return {
    scVal: {
      type: typeof initialDecoded,
      value: initialDecoded,
      human: String(initialDecoded ?? ""),
    },
    isDecodeError: false,
  };
}

function vecItemsOf(scVal: DecodedScVal): DecodedScVal[] {
  return scVal.type === "vec" && Array.isArray(scVal.value)
    ? (scVal.value as DecodedScVal[])
    : [];
}

function mapEntriesOf(scVal: DecodedScVal): DecodedMapEntry[] {
  return scVal.type === "map" && Array.isArray(scVal.value)
    ? (scVal.value as DecodedMapEntry[])
    : [];
}

interface SearchMatch {
  /** Path of the matching scalar node (a map key or any other leaf). */
  path: string;
  /** Paths of the containers that must be open for the match to show. */
  ancestors: string[];
}

/**
 * Every scalar whose value contains the query (case-insensitive), in the order
 * the tree renders them. Map keys are scalars too, so this finds keys and
 * values alike, and two equal values at different paths are separate matches.
 */
function findMatches(
  scVal: DecodedScVal,
  path: string,
  query: string,
  ancestors: string[] = [],
  out: SearchMatch[] = []
): SearchMatch[] {
  if (scVal.type === "vec" || scVal.type === "map") {
    const inside = [...ancestors, path];
    vecItemsOf(scVal).forEach((item, idx) =>
      findMatches(item, `${path}[${idx}]`, query, inside, out)
    );
    mapEntriesOf(scVal).forEach((entry, idx) => {
      findMatches(entry.key, `${path}[${idx}].key`, query, inside, out);
      findMatches(entry.value, `${path}[${idx}].value`, query, inside, out);
    });
  } else if (
    String(scVal.human ?? "")
      .toLowerCase()
      .includes(query)
  ) {
    out.push({ path, ancestors });
  }
  return out;
}

interface TreeState {
  isExpanded: (path: string, fallback: boolean) => boolean;
  toggle: (path: string, fallback: boolean) => void;
  matchPaths: Set<string>;
  activePath: string | null;
}

const TreeContext = createContext<TreeState | null>(null);

/**
 * A decoded ScVal tree. The root owns the expansion state of every node and a
 * local search over keys and scalar values: matches are stepped through with
 * next and previous, their ancestors are opened while the query is set, and
 * clearing the query restores the expansion the user had chosen by hand.
 */
export function ScValTree({
  label,
  xdr,
  decoded,
  path,
  defaultExpanded = true,
}: ScValTreeProps) {
  const parent = useContext(TreeContext);
  // Manual expansion by path. A path with no entry uses its default.
  const [manual, setManual] = useState<Map<string, boolean>>(new Map());
  const [query, setQuery] = useState("");
  const [activeIndex, setActiveIndex] = useState(0);

  const { scVal, isDecodeError } = useMemo(
    () => resolveScVal(xdr, decoded),
    [xdr, decoded]
  );
  const normalizedQuery = query.trim().toLowerCase();
  const matches = useMemo(
    () =>
      normalizedQuery && !isDecodeError
        ? findMatches(scVal, path, normalizedQuery)
        : [],
    [scVal, path, normalizedQuery, isDecodeError]
  );
  const active = matches.length
    ? matches[Math.min(activeIndex, matches.length - 1)]
    : null;

  // Nested trees join the root's state instead of starting their own.
  if (parent) {
    return (
      <ScValNode
        label={label}
        xdr={xdr}
        scVal={scVal}
        isDecodeError={isDecodeError}
        path={path}
        defaultExpanded={defaultExpanded}
      />
    );
  }

  const forced = new Set(matches.flatMap((match) => match.ancestors));
  const state: TreeState = {
    isExpanded: (nodePath, fallback) =>
      forced.has(nodePath) || (manual.get(nodePath) ?? fallback),
    toggle: (nodePath, fallback) =>
      setManual((prev) => {
        const next = new Map(prev);
        next.set(nodePath, !(prev.get(nodePath) ?? fallback));
        return next;
      }),
    matchPaths: new Set(matches.map((match) => match.path)),
    activePath: active?.path ?? null,
  };

  const step = (delta: number) => {
    if (!matches.length) return;
    setActiveIndex(
      (current) =>
        (Math.min(current, matches.length - 1) + delta + matches.length) %
        matches.length
    );
  };
  const searchable =
    !isDecodeError && (scVal.type === "vec" || scVal.type === "map");

  return (
    <TreeContext.Provider value={state}>
      {searchable && (
        <div
          role="search"
          className="mb-2 flex items-center gap-2 font-mono text-xs"
        >
          <input
            type="search"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setActiveIndex(0);
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                step(e.shiftKey ? -1 : 1);
              }
            }}
            placeholder="Search keys and values"
            aria-label={`Search ${label}`}
            className="min-w-0 flex-1 rounded border border-[var(--color-border)] bg-[var(--color-bg)] px-2 py-1"
          />
          <span
            aria-live="polite"
            className="shrink-0 text-[11px] text-[var(--color-text-muted)]"
          >
            {normalizedQuery
              ? matches.length
                ? `${matches.indexOf(active!) + 1} of ${matches.length}`
                : "No matches"
              : ""}
          </span>
          <button
            type="button"
            onClick={() => step(-1)}
            disabled={matches.length === 0}
            aria-label="Previous match"
            className="rounded px-1.5 py-0.5 disabled:opacity-40"
          >
            ↑
          </button>
          <button
            type="button"
            onClick={() => step(1)}
            disabled={matches.length === 0}
            aria-label="Next match"
            className="rounded px-1.5 py-0.5 disabled:opacity-40"
          >
            ↓
          </button>
        </div>
      )}
      <ScValNode
        label={label}
        xdr={xdr}
        scVal={scVal}
        isDecodeError={isDecodeError}
        path={path}
        defaultExpanded={defaultExpanded}
      />
    </TreeContext.Provider>
  );
}

interface ScValNodeProps {
  label: string;
  xdr?: string;
  scVal: DecodedScVal;
  isDecodeError: boolean;
  path: string;
  defaultExpanded: boolean;
}

function ScValNode({
  label,
  xdr,
  scVal,
  isDecodeError,
  path,
  defaultExpanded,
}: ScValNodeProps) {
  const tree = useContext(TreeContext)!;
  const expanded = tree.isExpanded(path, defaultExpanded);
  const isMatch = tree.matchPaths.has(path);
  const isActive = tree.activePath === path;
  const [copiedPath, setCopiedPath] = useState(false);
  const [copiedValue, setCopiedValue] = useState(false);
  const rowRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (isActive) rowRef.current?.scrollIntoView?.({ block: "nearest" });
  }, [isActive]);

  const handleCopyPath = (e: React.MouseEvent) => {
    e.stopPropagation();
    navigator.clipboard.writeText(path);
    setCopiedPath(true);
    setTimeout(() => setCopiedPath(false), 1500);
  };

  const handleCopyValue = (e: React.MouseEvent) => {
    e.stopPropagation();
    const textToCopy =
      typeof scVal.value === "object"
        ? JSON.stringify(scVal.value, null, 2)
        : String(scVal.human || scVal.value);
    navigator.clipboard.writeText(textToCopy);
    setCopiedValue(true);
    setTimeout(() => setCopiedValue(false), 1500);
  };

  if (isDecodeError) {
    return (
      <div
        data-testid={`scval-node-${path}`}
        className="my-1 rounded border border-[var(--color-danger-border)] bg-[var(--color-danger-bg)] p-2.5 font-mono text-xs text-[var(--color-danger-text)]"
      >
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <span className="font-semibold text-[var(--color-danger-text)]">
              {label}:
            </span>
            <span className="rounded border border-[var(--color-danger)] bg-[var(--color-danger-bg)] px-1.5 py-0.5 text-[10px] font-bold uppercase tracking-wider text-[var(--color-danger-text)]">
              Decode Error
            </span>
          </div>
          <button
            type="button"
            onClick={handleCopyPath}
            title="Copy path"
            className="rounded px-1.5 py-0.5 text-[10px] text-[var(--color-danger-text)] hover:bg-[var(--color-danger-bg)]"
          >
            {copiedPath ? "Copied Path!" : path}
          </button>
        </div>
        <p className="mt-1 text-[11px] text-[var(--color-danger-text)]/80">
          Failed to decode ScVal XDR payload. The XDR data may be corrupted or
          non-standard.
        </p>
        {xdr && (
          <div className="mt-1.5 flex items-center gap-2 rounded bg-[var(--color-bg)] p-1.5">
            <span className="truncate text-[var(--color-danger-text)]">
              {xdr}
            </span>
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                if (xdr) {
                  navigator.clipboard.writeText(xdr);
                  setCopiedValue(true);
                  setTimeout(() => setCopiedValue(false), 1500);
                }
              }}
              className="ml-auto shrink-0 text-[10px] text-[var(--color-danger-text)] hover:underline"
            >
              {copiedValue ? "Copied Raw!" : "Copy Raw XDR"}
            </button>
          </div>
        )}
      </div>
    );
  }

  const isContainer = scVal.type === "vec" || scVal.type === "map";
  const vecItems = vecItemsOf(scVal);
  const mapEntries = mapEntriesOf(scVal);

  return (
    <div
      data-testid={`scval-node-${path}`}
      className="font-mono text-xs leading-relaxed"
    >
      <div
        ref={rowRef}
        data-match={isMatch ? (isActive ? "active" : "match") : undefined}
        aria-current={isActive ? "true" : undefined}
        className={`group flex items-center gap-2 rounded px-2 py-1 transition-colors hover:bg-white/5 ${
          isContainer ? "cursor-pointer" : ""
        } ${
          isActive
            ? "bg-[var(--color-warning-bg)] ring-1 ring-[var(--color-warning-border)]"
            : isMatch
              ? "bg-[var(--color-warning-bg)]/50"
              : ""
        }`}
        onClick={() => isContainer && tree.toggle(path, defaultExpanded)}
      >
        {isContainer ? (
          <span
            className="w-3 text-center text-[var(--color-text-secondary)] transition-transform select-none"
            aria-hidden="true"
          >
            {expanded ? "▼" : "▶"}
          </span>
        ) : (
          <span
            className="w-3 text-[var(--color-text-muted)]"
            aria-hidden="true"
          >
            •
          </span>
        )}

        <span className="font-medium text-[var(--color-text-primary)]">
          {label}:
        </span>

        <span
          className={`rounded border px-1.5 py-0.2 text-[10px] font-semibold uppercase tracking-wider ${getTypeColor(
            scVal.type
          )}`}
        >
          {scVal.type}
        </span>

        {!isContainer && (
          <span
            className="truncate text-[var(--color-text-secondary)] select-all"
            title={scVal.human}
          >
            {scVal.human}
          </span>
        )}

        {isContainer && (
          <span className="text-[var(--color-text-muted)] text-[11px]">
            {scVal.type === "vec"
              ? `[${vecItems.length} items]`
              : `{${mapEntries.length} entries}`}
          </span>
        )}

        <div className="ml-auto flex items-center gap-1 opacity-0 group-hover:opacity-100 transition-opacity">
          <button
            type="button"
            onClick={handleCopyPath}
            title={`Copy path: ${path}`}
            className="rounded bg-[var(--color-bg-hover)] px-1.5 py-0.5 text-[10px] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-hover)] hover:text-[var(--color-text-primary)]"
          >
            {copiedPath ? "Copied Path!" : "Path"}
          </button>
          <button
            type="button"
            onClick={handleCopyValue}
            title="Copy value"
            className="rounded bg-[var(--color-bg-hover)] px-1.5 py-0.5 text-[10px] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-hover)] hover:text-[var(--color-text-primary)]"
          >
            {copiedValue ? "Copied!" : "Copy"}
          </button>
        </div>
      </div>

      {isContainer && expanded && (
        <div className="ml-4 border-l border-[var(--color-border)] pl-2">
          {scVal.type === "vec" &&
            vecItems.map((item, idx) => (
              <ScValTree
                key={idx}
                label={`[${idx}]`}
                decoded={item}
                path={`${path}[${idx}]`}
                defaultExpanded={false}
              />
            ))}

          {scVal.type === "map" &&
            mapEntries.map((entry, idx) => (
              <div key={idx} className="my-0.5 border-b border-white/5 pb-0.5">
                <ScValTree
                  label={`key`}
                  decoded={entry.key}
                  path={`${path}[${idx}].key`}
                  defaultExpanded={false}
                />
                <ScValTree
                  label={`value`}
                  decoded={entry.value}
                  path={`${path}[${idx}].value`}
                  defaultExpanded={false}
                />
              </div>
            ))}
        </div>
      )}
    </div>
  );
}
