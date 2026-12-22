"use client";

import { type KeyboardEvent, useLayoutEffect, useRef, useState } from "react";
import type { TraceNode } from "@/lib/types";

interface TraceFlameGraphProps {
  root: TraceNode;
  hasEdges?: boolean;
  truncated?: boolean;
}

/**
 * The metric the frame widths are proportional to. CPU instructions are used
 * when the host emitted core_metrics for any frame (consistent units across the
 * tree); otherwise the fee each top-level frame was charged. When neither is
 * known every frame gets an equal-width bar.
 */
type Metric = "cpu" | "fee_share" | "none";

function hasPositive(node: TraceNode, key: "cpu" | "fee_share"): boolean {
  if (node[key] > 0) return true;
  return node.children.some((child) => hasPositive(child, key));
}

function pickMetric(root: TraceNode): Metric {
  if (hasPositive(root, "cpu")) return "cpu";
  if (hasPositive(root, "fee_share")) return "fee_share";
  return "none";
}

function metricValue(node: TraceNode, metric: Metric): number {
  if (metric === "cpu") return node.cpu;
  if (metric === "fee_share") return node.fee_share;
  return 1;
}

function maxMetric(node: TraceNode, metric: Metric): number {
  return node.children.reduce(
    (max, child) => Math.max(max, maxMetric(child, metric)),
    metricValue(node, metric)
  );
}

function frameLabel(node: TraceNode): string {
  if (node.function_name) return node.function_name;
  if (node.contract_id) return "contract call";
  return node.span_id === "0" ? "transaction" : "call";
}

function metricLabel(node: TraceNode, metric: Metric): string {
  if (metric === "cpu" && node.cpu > 0) {
    return `${node.cpu.toLocaleString()} cpu`;
  }
  if (metric === "fee_share" && node.fee_share > 0) {
    return `${node.fee_share.toLocaleString()} fee`;
  }
  return "";
}

// Warm palette, one shade per depth, so nested frames read like a flame graph.
const DEPTH_COLORS = [
  "bg-[var(--color-chart-3)]",
  "bg-[var(--color-chart-6)]",
  "bg-[var(--color-chart-5)]",
  "bg-[var(--color-chart-1)]",
  "bg-[var(--color-chart-4)]",
  "bg-[var(--color-chart-7)]",
];

/** Frames in the order they are drawn, each with its caller. */
function flatten(
  node: TraceNode,
  parent: TraceNode | null = null
): { node: TraceNode; parent: TraceNode | null }[] {
  return [
    { node, parent },
    ...node.children.flatMap((child) => flatten(child, node)),
  ];
}

function describeFrame(
  node: TraceNode,
  parent: TraceNode | null,
  metric: Metric
): string {
  return [
    `${frameLabel(node)}, span ${node.span_id}`,
    node.contract_id && `contract ${node.contract_id}`,
    metricLabel(node, metric),
    parent
      ? `called by ${frameLabel(parent)}, span ${parent.span_id}`
      : "root frame",
  ]
    .filter(Boolean)
    .join(", ");
}

function FlameFrame({
  node,
  metric,
  max,
  parent,
  activeId,
  onActivate,
}: {
  node: TraceNode;
  metric: Metric;
  max: number;
  parent: TraceNode | null;
  activeId: string;
  onActivate: (spanId: string) => void;
}) {
  const value = metricValue(node, metric);
  // Keep a floor so a frame with zero attributed resources is still visible.
  const width =
    max > 0 && value > 0 ? Math.max(8, Math.round((value / max) * 100)) : 100;
  const color = DEPTH_COLORS[node.depth % DEPTH_COLORS.length];
  const label = metricLabel(node, metric);
  const isRoot = node.depth === 0;

  return (
    <div
      data-testid="trace-frame"
      data-span-id={node.span_id}
      data-depth={node.depth}
    >
      <div
        className="flex items-center"
        style={{ paddingLeft: `${node.depth * 16}px` }}
      >
        <div
          role="treeitem"
          aria-level={node.depth + 1}
          aria-selected={node.span_id === activeId}
          aria-label={describeFrame(node, parent, metric)}
          tabIndex={node.span_id === activeId ? 0 : -1}
          data-frame={node.span_id}
          onFocus={() => onActivate(node.span_id)}
          className={`focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--color-accent)] flex h-8 items-center gap-2 overflow-hidden rounded px-2 text-xs ${color} ${
            isRoot ? "ring-1 ring-[var(--color-warning)]/60" : ""
          }`}
          style={{ width: `${width}%` }}
          title={`${frameLabel(node)} (${node.span_id})`}
        >
          <span className="truncate font-medium text-[var(--color-chart-foreground)]">
            {frameLabel(node)}
          </span>
          {node.contract_id && (
            <span className="truncate font-mono text-[10px] text-[var(--color-chart-foreground)]/80">
              {node.contract_id.slice(0, 8)}…{node.contract_id.slice(-4)}
            </span>
          )}
          {label && (
            <span className="ml-auto shrink-0 font-mono text-[10px] text-[var(--color-chart-foreground)]/90">
              {label}
            </span>
          )}
        </div>
      </div>
      {node.children.map((child) => (
        <FlameFrame
          key={child.span_id}
          node={child}
          metric={metric}
          max={max}
          parent={node}
          activeId={activeId}
          onActivate={onActivate}
        />
      ))}
    </div>
  );
}

/**
 * Renders a transaction's cross-contract call tree as a flame-graph-style
 * stack: each frame is indented by call depth and its bar is proportional to
 * the frame's CPU (or fee) relative to the widest frame in the tree.
 */
export function TraceFlameGraph({
  root,
  hasEdges,
  truncated,
}: TraceFlameGraphProps) {
  const metric = pickMetric(root);
  const max = maxMetric(root, metric);

  // Roving tab stop: exactly one frame is tabbable. If the active span is not
  // in a new trace, the root takes over.
  const frames = flatten(root);
  const [selectedId, setSelectedId] = useState(root.span_id);
  const activeId = frames.some((f) => f.node.span_id === selectedId)
    ? selectedId
    : root.span_id;
  const tree = useRef<HTMLDivElement>(null);
  const hasFocus = useRef(false);

  function focusFrame(spanId: string) {
    Array.from(
      tree.current?.querySelectorAll<HTMLElement>("[data-frame]") ?? []
    )
      .find((el) => el.dataset.frame === spanId)
      ?.focus();
  }

  // A focused frame that disappears with the old trace drops focus to <body>.
  useLayoutEffect(() => {
    if (hasFocus.current && !tree.current?.contains(document.activeElement)) {
      focusFrame(activeId);
    }
  }, [root, activeId]);

  function handleKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    const index = frames.findIndex((f) => f.node.span_id === activeId);
    const { node, parent } = frames[index];
    const targets: Record<string, TraceNode | null | undefined> = {
      ArrowDown: frames[index + 1]?.node,
      ArrowUp: frames[index - 1]?.node,
      ArrowRight: node.children[0],
      ArrowLeft: parent,
      Home: frames[0].node,
      End: frames[frames.length - 1].node,
    };
    if (!(event.key in targets)) return;
    event.preventDefault();
    const target = targets[event.key];
    if (target) focusFrame(target.span_id);
  }

  return (
    <div className="rounded-lg bg-[var(--color-bg-card)] p-4">
      <div className="mb-3 flex flex-wrap items-center gap-3 text-xs text-[var(--color-text-secondary)]">
        <span data-testid="flamegraph-metric">
          {metric === "cpu"
            ? "Bar width ∝ CPU instructions"
            : metric === "fee_share"
              ? "Bar width ∝ fee share"
              : "Equal-width frames (no resource metrics)"}
        </span>
        {hasEdges === false && (
          <span data-testid="flamegraph-empty">
            No cross-contract calls recorded for this transaction
          </span>
        )}
        {truncated && (
          <span
            className="rounded-full bg-[var(--color-warning-bg)] px-2 py-0.5 font-medium text-[var(--color-warning-text)]"
            data-testid="flamegraph-truncated"
          >
            Truncated - some frames were dropped
          </span>
        )}
      </div>
      <div
        ref={tree}
        role="tree"
        aria-label="Call frames. Use arrow keys to move between frames."
        data-testid="trace-flamegraph"
        onKeyDown={handleKeyDown}
        onFocus={() => {
          hasFocus.current = true;
        }}
        onBlur={(event) => {
          if (!event.currentTarget.contains(event.relatedTarget)) {
            hasFocus.current = false;
          }
        }}
      >
        <FlameFrame
          node={root}
          metric={metric}
          max={max}
          parent={null}
          activeId={activeId}
          onActivate={setSelectedId}
        />
      </div>
    </div>
  );
}
