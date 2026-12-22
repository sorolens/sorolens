"use client";

import { useMemo, useState } from "react";
import type {
  RuleCatalogResponse,
  RulePreview,
  RuleValidation,
} from "@/lib/types";
import { RULE_AGGREGATIONS, RULE_METRICS, RULE_UNITS } from "@/lib/ruleSyntax";
import { SUPPORTED_OPERATORS, type VisualRuleTree } from "@/lib/ruleTree";

interface SampleObservation {
  id: string;
  label: string;
  value: number;
  unit?: string;
}

interface VisualRuleBuilderProps {
  value: VisualRuleTree;
  onChange: (next: VisualRuleTree) => void;
  catalog?: RuleCatalogResponse | null;
  validation?: RuleValidation | null;
  preview?: RulePreview | null;
  previewing?: boolean;
  sampleObservations?: readonly SampleObservation[];
}

type CanonicalUnit =
  | "xlm"
  | "stroops"
  | "%"
  | "ratio"
  | "instructions"
  | "bytes"
  | "ledgers"
  | "count"
  | "score";

interface UnitSpec {
  dimension: string;
  toBase: (value: number) => number;
  fromBase: (baseValue: number) => number;
  display: string;
}

const STROOPS_PER_XLM = 10_000_000;

const UNIT_SPECS: Record<CanonicalUnit, UnitSpec> = {
  xlm: {
    dimension: "fee",
    toBase: (v) => v * STROOPS_PER_XLM,
    fromBase: (b) => b / STROOPS_PER_XLM,
    display: "XLM",
  },
  stroops: {
    dimension: "fee",
    toBase: (v) => v,
    fromBase: (b) => b,
    display: "stroops",
  },
  "%": {
    dimension: "ratio",
    toBase: (v) => v / 100,
    fromBase: (b) => b * 100,
    display: "%",
  },
  ratio: {
    dimension: "ratio",
    toBase: (v) => v,
    fromBase: (b) => b,
    display: "ratio",
  },
  instructions: {
    dimension: "instructions",
    toBase: (v) => v,
    fromBase: (b) => b,
    display: "instructions",
  },
  bytes: {
    dimension: "bytes",
    toBase: (v) => v,
    fromBase: (b) => b,
    display: "bytes",
  },
  ledgers: {
    dimension: "ledgers",
    toBase: (v) => v,
    fromBase: (b) => b,
    display: "ledgers",
  },
  count: {
    dimension: "count",
    toBase: (v) => v,
    fromBase: (b) => b,
    display: "count",
  },
  score: {
    dimension: "score",
    toBase: (v) => v,
    fromBase: (b) => b,
    display: "score",
  },
};

const UNIT_ALIASES: Record<string, CanonicalUnit> = {
  xlm: "xlm",
  stroop: "stroops",
  stroops: "stroops",
  "%": "%",
  percent: "%",
  ratio: "ratio",
  instruction: "instructions",
  instructions: "instructions",
  byte: "bytes",
  bytes: "bytes",
  b: "bytes",
  ledger: "ledgers",
  ledgers: "ledgers",
  count: "count",
  score: "score",
};

const DEFAULT_METRIC_UNITS: Record<string, CanonicalUnit> = {
  invocations: "count",
  events: "count",
  failed_invocations: "count",
  error_rate: "ratio",
  uptime: "ratio",
  fee_per_invocation: "xlm",
  total_fee: "xlm",
  fee_per_invocation_stroops: "stroops",
  cpu_insn_per_invocation: "instructions",
  cpu_insn_total: "instructions",
  mem_byte_per_invocation: "bytes",
  ledger_read_bytes: "bytes",
  ledger_write_bytes: "bytes",
  storage_entries: "count",
  expiring_storage_entries: "count",
  min_storage_ttl_ledgers: "ledgers",
  health_score: "score",
  resource_utilisation: "ratio",
};

const DIMENSION_UNITS: Record<string, readonly CanonicalUnit[]> = {
  fee: ["xlm", "stroops"],
  ratio: ["ratio", "%"],
};

const SUPPORTED_PREVIEW_AGGREGATIONS = new Set(["avg", "max", "min", "sum"]);

type SupportedOperator = (typeof SUPPORTED_OPERATORS)[number];

function cleanFloat(value: number): number {
  if (!Number.isFinite(value)) return value;
  return Number(value.toPrecision(12));
}

function normalizeUnit(unit?: string): CanonicalUnit | null {
  if (!unit) return null;
  return UNIT_ALIASES[unit.trim().toLowerCase()] ?? null;
}

function convertUnit(
  value: number,
  fromUnit: CanonicalUnit,
  toUnit: CanonicalUnit
): number | null {
  if (fromUnit === toUnit) return cleanFloat(value);
  const fromSpec = UNIT_SPECS[fromUnit];
  const toSpec = UNIT_SPECS[toUnit];
  if (fromSpec.dimension !== toSpec.dimension) return null;
  return cleanFloat(toSpec.fromBase(fromSpec.toBase(value)));
}

function compareNumeric(
  operator: SupportedOperator,
  lhs: number,
  rhs: number
): boolean {
  switch (operator) {
    case ">":
      return lhs > rhs;
    case ">=":
      return lhs >= rhs;
    case "<":
      return lhs < rhs;
    case "<=":
      return lhs <= rhs;
    case "==":
      return lhs === rhs;
    case "!=":
      return lhs !== rhs;
  }
}

function buildDeterministicValues(threshold: number): {
  below: number;
  equal: number;
  above: number;
} {
  if (threshold > 0) {
    return {
      below: cleanFloat(threshold * 0.5),
      equal: cleanFloat(threshold),
      above: cleanFloat(threshold * 1.5),
    };
  }
  if (threshold < 0) {
    return {
      below: cleanFloat(threshold * 1.5),
      equal: cleanFloat(threshold),
      above: cleanFloat(threshold * 0.5),
    };
  }
  return { below: -1, equal: 0, above: 1 };
}

function formatPreviewNumber(value: number): string {
  if (!Number.isFinite(value)) return String(value);
  return cleanFloat(value).toLocaleString("en-US", {
    maximumFractionDigits: 7,
  });
}

type SampleRowEvaluation =
  | {
      id: string;
      label: string;
      supported: true;
      rawValue: number;
      rawUnitDisplay: string;
      convertedValue: number;
      ruleUnitDisplay: string;
      converted: boolean;
      matched: boolean;
    }
  | {
      id: string;
      label: string;
      supported: false;
      rawValue: number;
      rawUnitDisplay: string;
      reason: string;
    };

type LocalPreviewEvaluation =
  | {
      supported: false;
      reason: string;
    }
  | {
      supported: true;
      metricName: string;
      metricUnit: CanonicalUnit;
      ruleUnit: CanonicalUnit;
      ruleUnitDisplay: string;
      operator: SupportedOperator;
      threshold: number;
      aggregation?: string;
      availableSampleUnits: readonly CanonicalUnit[];
      effectiveSampleUnit: CanonicalUnit;
      rows: SampleRowEvaluation[];
      matchedCount: number;
      supportedRowCount: number;
      aggregateResult?: {
        value: number;
        matched: boolean;
      };
    };

function evaluateLocalSamplePreview(
  rule: VisualRuleTree,
  metricUnits: Map<string, CanonicalUnit>,
  sampleUnitOverride: string,
  customSamples?: readonly SampleObservation[]
): LocalPreviewEvaluation {
  const metricName = rule.metric.trim();
  const metricUnit = metricUnits.get(metricName.toLowerCase());
  if (!metricName || !metricUnit) {
    return {
      supported: false,
      reason: `Unsupported predicate: unknown metric "${metricName || "(empty)"}" cannot be evaluated locally.`,
    };
  }

  if (!SUPPORTED_OPERATORS.includes(rule.operator as SupportedOperator)) {
    return {
      supported: false,
      reason: `Unsupported predicate: operator "${rule.operator || "(empty)"}" is not a supported numeric comparison (${SUPPORTED_OPERATORS.join(", ")}).`,
    };
  }
  const operator = rule.operator as SupportedOperator;

  if (typeof rule.threshold !== "number" || !Number.isFinite(rule.threshold)) {
    return {
      supported: false,
      reason:
        "Unsupported predicate: threshold must be a finite numeric value.",
    };
  }

  const aggregation = rule.aggregation?.trim().toLowerCase() || undefined;
  if (aggregation && !SUPPORTED_PREVIEW_AGGREGATIONS.has(aggregation)) {
    return {
      supported: false,
      reason: `Unsupported predicate: aggregation "${rule.aggregation}" cannot be evaluated against isolated sample observations.`,
    };
  }

  let ruleUnit: CanonicalUnit = metricUnit;
  if (rule.unit && rule.unit.trim()) {
    const parsedUnit = normalizeUnit(rule.unit);
    if (!parsedUnit) {
      return {
        supported: false,
        reason: `Unsupported predicate: unknown unit "${rule.unit}".`,
      };
    }
    if (UNIT_SPECS[parsedUnit].dimension !== UNIT_SPECS[metricUnit].dimension) {
      return {
        supported: false,
        reason: `Unsupported predicate: unit "${rule.unit}" is incompatible with metric "${metricName}" (${UNIT_SPECS[metricUnit].display}).`,
      };
    }
    ruleUnit = parsedUnit;
  }

  const dimension = UNIT_SPECS[metricUnit].dimension;
  const availableSampleUnits = DIMENSION_UNITS[dimension] ?? [metricUnit];
  const normalizedOverride = normalizeUnit(sampleUnitOverride);
  const effectiveSampleUnit =
    normalizedOverride && UNIT_SPECS[normalizedOverride].dimension === dimension
      ? normalizedOverride
      : metricUnit;

  const thresholdInMetricUnit = convertUnit(
    rule.threshold,
    ruleUnit,
    metricUnit
  );
  if (thresholdInMetricUnit === null) {
    return {
      supported: false,
      reason: `Unsupported predicate: unable to convert threshold from "${ruleUnit}" to "${metricUnit}".`,
    };
  }

  const observations: readonly SampleObservation[] =
    customSamples ??
    (() => {
      const { below, equal, above } = buildDeterministicValues(
        thresholdInMetricUnit
      );
      return [
        {
          id: "below",
          label: "Below threshold",
          value: convertUnit(below, metricUnit, effectiveSampleUnit) ?? below,
          unit: effectiveSampleUnit,
        },
        {
          id: "equal",
          label: "Equal to threshold",
          value: convertUnit(equal, metricUnit, effectiveSampleUnit) ?? equal,
          unit: effectiveSampleUnit,
        },
        {
          id: "above",
          label: "Above threshold",
          value: convertUnit(above, metricUnit, effectiveSampleUnit) ?? above,
          unit: effectiveSampleUnit,
        },
      ];
    })();

  const ruleUnitDisplay = UNIT_SPECS[ruleUnit].display;
  const rows: SampleRowEvaluation[] = observations.map((obs) => {
    if (typeof obs.value !== "number" || !Number.isFinite(obs.value)) {
      return {
        id: obs.id,
        label: obs.label,
        supported: false,
        rawValue: obs.value,
        rawUnitDisplay: obs.unit?.trim() || UNIT_SPECS[metricUnit].display,
        reason: "Sample observation must have a finite numeric value.",
      };
    }

    const obsUnit = obs.unit?.trim() ? normalizeUnit(obs.unit) : metricUnit;
    if (!obsUnit) {
      return {
        id: obs.id,
        label: obs.label,
        supported: false,
        rawValue: obs.value,
        rawUnitDisplay: obs.unit ?? "",
        reason: `Unknown sample unit "${obs.unit}".`,
      };
    }

    const convertedValue = convertUnit(obs.value, obsUnit, ruleUnit);
    if (convertedValue === null) {
      return {
        id: obs.id,
        label: obs.label,
        supported: false,
        rawValue: obs.value,
        rawUnitDisplay: UNIT_SPECS[obsUnit].display,
        reason: `Sample unit "${UNIT_SPECS[obsUnit].display}" is incompatible with "${ruleUnitDisplay}".`,
      };
    }

    return {
      id: obs.id,
      label: obs.label,
      supported: true,
      rawValue: cleanFloat(obs.value),
      rawUnitDisplay: UNIT_SPECS[obsUnit].display,
      convertedValue,
      ruleUnitDisplay,
      converted: obsUnit !== ruleUnit,
      matched: compareNumeric(operator, convertedValue, rule.threshold),
    };
  });

  const supportedRows = rows.filter(
    (r): r is Extract<SampleRowEvaluation, { supported: true }> => r.supported
  );
  const matchedCount = supportedRows.filter((r) => r.matched).length;

  let aggregateResult: { value: number; matched: boolean } | undefined;
  if (aggregation && supportedRows.length > 0) {
    const values = supportedRows.map((r) => r.convertedValue);
    let aggVal = values[0];
    if (aggregation === "avg") {
      aggVal = values.reduce((acc, v) => acc + v, 0) / values.length;
    } else if (aggregation === "max") {
      aggVal = Math.max(...values);
    } else if (aggregation === "min") {
      aggVal = Math.min(...values);
    } else if (aggregation === "sum") {
      aggVal = values.reduce((acc, v) => acc + v, 0);
    }
    const cleanedAgg = cleanFloat(aggVal);
    aggregateResult = {
      value: cleanedAgg,
      matched: compareNumeric(operator, cleanedAgg, rule.threshold),
    };
  }

  return {
    supported: true,
    metricName,
    metricUnit,
    ruleUnit,
    ruleUnitDisplay,
    operator,
    threshold: cleanFloat(rule.threshold),
    aggregation,
    availableSampleUnits,
    effectiveSampleUnit,
    rows,
    matchedCount,
    supportedRowCount: supportedRows.length,
    aggregateResult,
  };
}

export function VisualRuleBuilder({
  value,
  onChange,
  catalog,
  validation,
  preview,
  previewing,
  sampleObservations,
}: VisualRuleBuilderProps) {
  const [sampleUnitOverride, setSampleUnitOverride] = useState<string>("auto");

  const metricsList = useMemo(() => {
    if (catalog?.metrics && catalog.metrics.length > 0) {
      return catalog.metrics.map((m) => m.name);
    }
    return Array.from(RULE_METRICS);
  }, [catalog]);

  const metricUnits = useMemo(() => {
    const map = new Map<string, CanonicalUnit>();
    for (const [name, unit] of Object.entries(DEFAULT_METRIC_UNITS)) {
      map.set(name, unit);
    }
    if (catalog?.metrics) {
      for (const m of catalog.metrics) {
        const normalized = normalizeUnit(m.unit);
        if (normalized) {
          map.set(m.name.toLowerCase(), normalized);
        }
      }
    }
    return map;
  }, [catalog]);

  const localPreview = useMemo(
    () =>
      evaluateLocalSamplePreview(
        value,
        metricUnits,
        sampleUnitOverride,
        sampleObservations
      ),
    [value, metricUnits, sampleUnitOverride, sampleObservations]
  );

  const selectUnitValue = useMemo(() => {
    if (!value.unit) return "";
    const lower = value.unit.toLowerCase();
    return RULE_UNITS.has(lower) ? lower : value.unit;
  }, [value.unit]);

  const update = (patch: Partial<VisualRuleTree>) => {
    onChange({
      ...value,
      ...patch,
    });
  };

  return (
    <div className="space-y-6">
      {/* Visual Rule Builder Form */}
      <div className="rounded-lg border border-[var(--color-border)] bg-[var(--color-bg-surface)] p-5 shadow-xs">
        <h3 className="mb-4 text-sm font-semibold tracking-wide text-[var(--color-text-secondary)] uppercase">
          Condition Builder
        </h3>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {/* Aggregation */}
          <div>
            <label
              htmlFor="rule-aggregation"
              className="mb-1 block text-xs font-medium text-[var(--color-text-secondary)]"
            >
              Aggregation (Optional)
            </label>
            <select
              id="rule-aggregation"
              className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-bg-base)] px-3 py-2 text-sm text-[var(--color-text-primary)] focus:border-[var(--color-accent)] focus:outline-hidden"
              value={value.aggregation || ""}
              onChange={(e) =>
                update({ aggregation: e.target.value || undefined })
              }
            >
              <option value="">(None - Raw Metric)</option>
              {Array.from(RULE_AGGREGATIONS).map((agg) => (
                <option key={agg} value={agg}>
                  {agg}
                </option>
              ))}
            </select>
          </div>

          {/* Metric */}
          <div>
            <label
              htmlFor="rule-metric"
              className="mb-1 block text-xs font-medium text-[var(--color-text-secondary)]"
            >
              Metric
            </label>
            <select
              id="rule-metric"
              className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-bg-base)] px-3 py-2 text-sm text-[var(--color-text-primary)] focus:border-[var(--color-accent)] focus:outline-hidden"
              value={value.metric}
              onChange={(e) => update({ metric: e.target.value })}
            >
              {metricsList.map((m) => (
                <option key={m} value={m}>
                  {m}
                </option>
              ))}
            </select>
          </div>

          {/* Operator */}
          <div>
            <label
              htmlFor="rule-operator"
              className="mb-1 block text-xs font-medium text-[var(--color-text-secondary)]"
            >
              Operator
            </label>
            <select
              id="rule-operator"
              className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-bg-base)] px-3 py-2 text-sm text-[var(--color-text-primary)] focus:border-[var(--color-accent)] focus:outline-hidden"
              value={value.operator}
              onChange={(e) => update({ operator: e.target.value })}
            >
              {SUPPORTED_OPERATORS.map((op) => (
                <option key={op} value={op}>
                  {op}
                </option>
              ))}
            </select>
          </div>

          {/* Threshold & Unit */}
          <div>
            <label
              htmlFor="rule-threshold"
              className="mb-1 block text-xs font-medium text-[var(--color-text-secondary)]"
            >
              Threshold & Unit
            </label>
            <div className="flex gap-2">
              <input
                id="rule-threshold"
                type="number"
                step="any"
                className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-bg-base)] px-3 py-2 text-sm text-[var(--color-text-primary)] focus:border-[var(--color-accent)] focus:outline-hidden"
                value={Number.isNaN(value.threshold) ? "" : value.threshold}
                onChange={(e) =>
                  update({ threshold: parseFloat(e.target.value) || 0 })
                }
              />
              <select
                aria-label="Unit"
                className="w-28 rounded-md border border-[var(--color-border)] bg-[var(--color-bg-base)] px-2 py-2 text-sm text-[var(--color-text-primary)] focus:border-[var(--color-accent)] focus:outline-hidden"
                value={selectUnitValue}
                onChange={(e) => update({ unit: e.target.value || undefined })}
              >
                <option value="">(None)</option>
                {Array.from(RULE_UNITS).map((u) => (
                  <option key={u} value={u}>
                    {u}
                  </option>
                ))}
              </select>
            </div>
          </div>
        </div>

        {/* Duration & Scoping */}
        <div className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-3">
          <div>
            <label
              htmlFor="rule-duration"
              className="mb-1 block text-xs font-medium text-[var(--color-text-secondary)]"
            >
              Duration (for)
            </label>
            <input
              id="rule-duration"
              type="text"
              placeholder="e.g. 5m, 1h"
              className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-bg-base)] px-3 py-2 text-sm text-[var(--color-text-primary)] focus:border-[var(--color-accent)] focus:outline-hidden"
              value={value.duration || ""}
              onChange={(e) =>
                update({ duration: e.target.value || undefined })
              }
            />
          </div>

          <div>
            <label
              htmlFor="rule-contract-id"
              className="mb-1 block text-xs font-medium text-[var(--color-text-secondary)]"
            >
              Contract ID Scope (Optional)
            </label>
            <input
              id="rule-contract-id"
              type="text"
              placeholder="e.g. CDLZFC3..."
              className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-bg-base)] px-3 py-2 text-sm text-[var(--color-text-primary)] focus:border-[var(--color-accent)] focus:outline-hidden"
              value={value.contractId || ""}
              onChange={(e) =>
                update({ contractId: e.target.value || undefined })
              }
            />
          </div>

          <div>
            <label
              htmlFor="rule-network"
              className="mb-1 block text-xs font-medium text-[var(--color-text-secondary)]"
            >
              Network Scope (Optional)
            </label>
            <select
              id="rule-network"
              className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-bg-base)] px-3 py-2 text-sm text-[var(--color-text-primary)] focus:border-[var(--color-accent)] focus:outline-hidden"
              value={value.network || ""}
              onChange={(e) => update({ network: e.target.value || undefined })}
            >
              <option value="">All Networks</option>
              <option value="testnet">testnet</option>
              <option value="mainnet">mainnet</option>
              <option value="futurenet">futurenet</option>
            </select>
          </div>
        </div>

        {/* Validation Feedback */}
        {validation?.errors && validation.errors.length > 0 && (
          <div className="mt-4 rounded-md border border-[var(--color-danger-border)] bg-[var(--color-danger-bg)] p-3">
            <h4 className="text-xs font-semibold text-[var(--color-danger-text)]">
              Validation Errors
            </h4>
            <ul className="mt-1 space-y-1 text-xs text-[var(--color-danger-text)]">
              {validation.errors.map((d, i) => (
                <li key={i}>{d.message}</li>
              ))}
            </ul>
          </div>
        )}
      </div>

      {/* Local Sample Observations Preview */}
      <section
        aria-label="Sample observations preview"
        className="rounded-lg border border-[var(--color-border)] bg-[var(--color-bg-surface)] p-5 shadow-xs"
      >
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <h3 className="text-sm font-semibold tracking-wide text-[var(--color-text-secondary)] uppercase">
              Sample Observations Preview
            </h3>
            <span className="rounded border border-[var(--color-border)] bg-[var(--color-bg-base)] px-2 py-0.5 text-[11px] font-medium text-[var(--color-text-secondary)]">
              Local only · No writes
            </span>
          </div>

          {!sampleObservations &&
            localPreview.supported &&
            localPreview.availableSampleUnits.length > 1 && (
              <label className="flex items-center gap-1.5 text-xs text-[var(--color-text-secondary)]">
                <span>Sample unit</span>
                <select
                  aria-label="Sample unit"
                  className="rounded border border-[var(--color-border)] bg-[var(--color-bg-base)] px-2 py-1 text-xs text-[var(--color-text-primary)] focus:border-[var(--color-accent)] focus:outline-hidden"
                  value={sampleUnitOverride}
                  onChange={(e) => setSampleUnitOverride(e.target.value)}
                >
                  <option value="auto">
                    Auto ({UNIT_SPECS[localPreview.metricUnit].display})
                  </option>
                  {localPreview.availableSampleUnits.map((u) => (
                    <option key={u} value={u}>
                      {UNIT_SPECS[u].display}
                    </option>
                  ))}
                </select>
              </label>
            )}
        </div>

        {!localPreview.supported ? (
          <div
            role="status"
            className="rounded-md border border-[var(--color-warning-border)] bg-[var(--color-warning-bg)] p-3 text-xs text-[var(--color-warning-text)]"
          >
            {localPreview.reason}
          </div>
        ) : (
          <div className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--color-text-secondary)]">
              <span>
                Predicate:{" "}
                <code className="font-mono text-[var(--color-text-primary)]">
                  {localPreview.aggregation
                    ? `${localPreview.aggregation}(${localPreview.metricName})`
                    : localPreview.metricName}{" "}
                  {localPreview.operator}{" "}
                  {formatPreviewNumber(localPreview.threshold)}{" "}
                  {localPreview.ruleUnitDisplay}
                </code>
              </span>
              <span>
                {localPreview.matchedCount} of {localPreview.supportedRowCount}{" "}
                samples match
              </span>
            </div>

            {localPreview.aggregateResult && (
              <div className="flex items-center justify-between rounded-md border border-[var(--color-border)] bg-[var(--color-bg-base)] px-3 py-2 text-xs">
                <span className="text-[var(--color-text-secondary)]">
                  Aggregate ({localPreview.aggregation}):{" "}
                  <strong className="font-mono text-[var(--color-text-primary)]">
                    {formatPreviewNumber(localPreview.aggregateResult.value)}{" "}
                    {localPreview.ruleUnitDisplay}
                  </strong>
                </span>
                <span
                  className={`inline-flex items-center rounded px-2 py-0.5 text-[11px] font-medium ${
                    localPreview.aggregateResult.matched
                      ? "border border-[var(--color-danger-border)] bg-[var(--color-danger-bg)] text-[var(--color-danger-text)]"
                      : "border border-[var(--color-safe-border)] bg-[var(--color-safe-bg)] text-[var(--color-safe)]"
                  }`}
                >
                  {localPreview.aggregateResult.matched ? "Match" : "No match"}
                </span>
              </div>
            )}

            <ul className="divide-y divide-[var(--color-border)]/50 rounded-md border border-[var(--color-border)] bg-[var(--color-bg-base)]">
              {localPreview.rows.map((row) => (
                <li
                  key={row.id}
                  className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-xs"
                >
                  <div className="min-w-0">
                    <span className="font-medium text-[var(--color-text-primary)]">
                      {row.label}
                    </span>
                    {row.supported ? (
                      <div className="mt-0.5 font-mono text-[11px] text-[var(--color-text-secondary)]">
                        {`${formatPreviewNumber(row.rawValue)} ${row.rawUnitDisplay}${
                          row.converted
                            ? ` → ${formatPreviewNumber(row.convertedValue)} ${row.ruleUnitDisplay}`
                            : ""
                        }`}
                      </div>
                    ) : (
                      <div className="mt-0.5 text-[11px] text-[var(--color-warning-text)]">
                        {row.reason}
                      </div>
                    )}
                  </div>

                  {row.supported ? (
                    <span
                      className={`inline-flex items-center rounded px-2 py-0.5 text-[11px] font-medium ${
                        row.matched
                          ? "border border-[var(--color-danger-border)] bg-[var(--color-danger-bg)] text-[var(--color-danger-text)]"
                          : "border border-[var(--color-safe-border)] bg-[var(--color-safe-bg)] text-[var(--color-safe)]"
                      }`}
                    >
                      {row.matched ? "Match" : "No match"}
                    </span>
                  ) : (
                    <span className="inline-flex items-center rounded border border-[var(--color-border)] px-2 py-0.5 text-[11px] font-medium text-[var(--color-text-secondary)]">
                      Unsupported
                    </span>
                  )}
                </li>
              ))}
            </ul>
          </div>
        )}
      </section>

      {/* Live Preview Panel */}
      <div className="rounded-lg border border-[var(--color-border)] bg-[var(--color-bg-surface)] p-5 shadow-xs">
        <div className="flex items-center justify-between mb-3">
          <h3 className="text-sm font-semibold tracking-wide text-[var(--color-text-secondary)] uppercase">
            Live Matches Preview
          </h3>
          {previewing && (
            <span className="text-xs text-[var(--color-text-secondary)] animate-pulse">
              Evaluating...
            </span>
          )}
        </div>

        {preview ? (
          <div>
            <div className="flex items-center gap-3 mb-2">
              <span
                className={`inline-flex items-center rounded px-2 py-0.5 text-xs font-medium ${preview.fired ? "bg-[var(--color-danger-bg)] text-[var(--color-danger-text)] border border-[var(--color-danger-border)]" : "bg-[var(--color-safe-bg)] text-[var(--color-safe)] border border-[var(--color-safe-border)]"}`}
              >
                {preview.fired
                  ? "Triggered (Rule Fired)"
                  : "Passing (Not Fired)"}
              </span>
              {preview.value !== null && preview.value !== undefined && (
                <span className="text-xs text-[var(--color-text-secondary)]">
                  Current Value:{" "}
                  <strong className="text-[var(--color-text-primary)]">
                    {preview.value}
                  </strong>
                </span>
              )}
              {preview.window && (
                <span className="text-xs text-[var(--color-text-secondary)]">
                  Window: {preview.window}
                </span>
              )}
            </div>

            {preview.points && preview.points.length > 0 ? (
              <div className="max-h-48 overflow-y-auto rounded-md border border-[var(--color-border)] bg-[var(--color-bg-base)] p-2">
                <ul className="space-y-1 text-xs">
                  {preview.points.map((p, i) => (
                    <li
                      key={i}
                      className="flex justify-between border-b border-[var(--color-border)]/50 pb-1 last:border-0"
                    >
                      <span className="font-mono text-[var(--color-text-secondary)]">
                        {p.at}
                      </span>
                      <span
                        className={
                          p.fired
                            ? "text-[var(--color-danger-text)] font-semibold"
                            : "text-[var(--color-text-primary)]"
                        }
                      >
                        {p.value !== null ? p.value : "null"}{" "}
                        {p.fired ? "(fired)" : ""}
                      </span>
                    </li>
                  ))}
                </ul>
              </div>
            ) : (
              <p className="text-xs text-[var(--color-text-secondary)] italic">
                {preview.reason || "Evaluated against latest indexer sample."}
              </p>
            )}
          </div>
        ) : (
          <p className="text-xs text-[var(--color-text-secondary)] italic">
            Enter a valid rule condition above to see live evaluation and
            matching points.
          </p>
        )}
      </div>
    </div>
  );
}
