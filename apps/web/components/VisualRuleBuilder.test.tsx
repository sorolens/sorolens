/**
 * Tests for apps/web/components/VisualRuleBuilder.tsx (issue #979)
 */

import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { VisualRuleBuilder } from "./VisualRuleBuilder";
import type { VisualRuleTree } from "@/lib/ruleTree";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("VisualRuleBuilder local sample preview (#979)", () => {
  let fetchSpy: ReturnType<typeof vi.fn>;
  let setItemSpy: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    fetchSpy = vi.fn();
    vi.stubGlobal("fetch", fetchSpy);
    setItemSpy = vi.spyOn(Storage.prototype, "setItem");
  });

  it("evaluates below, equal, and above threshold samples across operators without mutating or persisting the draft", () => {
    const draft: VisualRuleTree = Object.freeze({
      metric: "fee_per_invocation",
      operator: ">",
      threshold: 0.5,
      unit: "XLM",
      duration: "5m",
    });
    const draftSnapshot = structuredClone(draft);
    const onChange = vi.fn();

    const samples = [
      { id: "below", label: "Below threshold", value: 0.25, unit: "XLM" },
      { id: "equal", label: "Equal to threshold", value: 0.5, unit: "XLM" },
      { id: "above", label: "Above threshold", value: 0.75, unit: "XLM" },
    ] as const;

    const { rerender } = render(
      <VisualRuleBuilder
        value={draft}
        onChange={onChange}
        sampleObservations={samples}
      />
    );

    const section = screen.getByRole("region", {
      name: "Sample observations preview",
    });
    expect(
      within(section).getByText("1 of 3 samples match")
    ).toBeInTheDocument();

    const rows = within(section).getAllByRole("listitem");
    expect(rows).toHaveLength(3);
    expect(within(rows[0]).getByText("No match")).toBeInTheDocument();
    expect(within(rows[1]).getByText("No match")).toBeInTheDocument();
    expect(within(rows[2]).getByText("Match")).toBeInTheDocument();

    // Flipping threshold direction to ">=" should include the equal sample.
    const gteDraft: VisualRuleTree = Object.freeze({
      ...draft,
      operator: ">=",
    });
    rerender(
      <VisualRuleBuilder
        value={gteDraft}
        onChange={onChange}
        sampleObservations={samples}
      />
    );
    expect(
      within(section).getByText("2 of 3 samples match")
    ).toBeInTheDocument();
    const gteRows = within(section).getAllByRole("listitem");
    expect(within(gteRows[0]).getByText("No match")).toBeInTheDocument();
    expect(within(gteRows[1]).getByText("Match")).toBeInTheDocument();
    expect(within(gteRows[2]).getByText("Match")).toBeInTheDocument();

    // Flipping threshold direction to "<=" should match below and equal.
    const lteDraft: VisualRuleTree = Object.freeze({
      ...draft,
      operator: "<=",
    });
    rerender(
      <VisualRuleBuilder
        value={lteDraft}
        onChange={onChange}
        sampleObservations={samples}
      />
    );
    expect(
      within(section).getByText("2 of 3 samples match")
    ).toBeInTheDocument();
    const lteRows = within(section).getAllByRole("listitem");
    expect(within(lteRows[0]).getByText("Match")).toBeInTheDocument();
    expect(within(lteRows[1]).getByText("Match")).toBeInTheDocument();
    expect(within(lteRows[2]).getByText("No match")).toBeInTheDocument();

    // Equality operator matches only the exact threshold observation.
    const eqDraft: VisualRuleTree = Object.freeze({ ...draft, operator: "==" });
    rerender(
      <VisualRuleBuilder
        value={eqDraft}
        onChange={onChange}
        sampleObservations={samples}
      />
    );
    expect(
      within(section).getByText("1 of 3 samples match")
    ).toBeInTheDocument();
    const eqRows = within(section).getAllByRole("listitem");
    expect(within(eqRows[0]).getByText("No match")).toBeInTheDocument();
    expect(within(eqRows[1]).getByText("Match")).toBeInTheDocument();
    expect(within(eqRows[2]).getByText("No match")).toBeInTheDocument();

    // Strict "<" matches only below threshold; "!=" matches below and above.
    const ltDraft: VisualRuleTree = Object.freeze({ ...draft, operator: "<" });
    rerender(
      <VisualRuleBuilder
        value={ltDraft}
        onChange={onChange}
        sampleObservations={samples}
      />
    );
    expect(
      within(section).getByText("1 of 3 samples match")
    ).toBeInTheDocument();
    const ltRows = within(section).getAllByRole("listitem");
    expect(within(ltRows[0]).getByText("Match")).toBeInTheDocument();
    expect(within(ltRows[1]).getByText("No match")).toBeInTheDocument();
    expect(within(ltRows[2]).getByText("No match")).toBeInTheDocument();

    const neDraft: VisualRuleTree = Object.freeze({ ...draft, operator: "!=" });
    rerender(
      <VisualRuleBuilder
        value={neDraft}
        onChange={onChange}
        sampleObservations={samples}
      />
    );
    expect(
      within(section).getByText("2 of 3 samples match")
    ).toBeInTheDocument();
    const neRows = within(section).getAllByRole("listitem");
    expect(within(neRows[0]).getByText("Match")).toBeInTheDocument();
    expect(within(neRows[1]).getByText("No match")).toBeInTheDocument();
    expect(within(neRows[2]).getByText("Match")).toBeInTheDocument();

    // Supported numeric aggregation (avg) evaluates over converted samples.
    const avgDraft: VisualRuleTree = Object.freeze({
      ...draft,
      aggregation: "avg",
      operator: ">",
    });
    rerender(
      <VisualRuleBuilder
        value={avgDraft}
        onChange={onChange}
        sampleObservations={samples}
      />
    );
    expect(within(section).getByText(/Aggregate \(avg\):/)).toHaveTextContent(
      "0.5 XLM"
    );

    expect(draft).toEqual(draftSnapshot);
    expect(onChange).not.toHaveBeenCalled();
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(setItemSpy).not.toHaveBeenCalled();
  });

  it("converts stroops observations to XLM and ratio observations to percentage", () => {
    const onChange = vi.fn();

    const xlmDraft: VisualRuleTree = Object.freeze({
      metric: "fee_per_invocation",
      operator: ">=",
      threshold: 0.5,
      unit: "XLM",
    });

    const { rerender } = render(
      <VisualRuleBuilder
        value={xlmDraft}
        onChange={onChange}
        sampleObservations={[
          {
            id: "below-stroops",
            label: "Low fee (stroops)",
            value: 2_500_000,
            unit: "stroops",
          },
          {
            id: "equal-stroops",
            label: "Exact boundary (stroops)",
            value: 5_000_000,
            unit: "stroops",
          },
          {
            id: "above-stroops",
            label: "High fee (stroops)",
            value: 7_500_000,
            unit: "stroops",
          },
        ]}
      />
    );

    const section = screen.getByRole("region", {
      name: "Sample observations preview",
    });
    expect(
      within(section).getByText("2 of 3 samples match")
    ).toBeInTheDocument();
    expect(
      within(section).getByText(/2,500,000 stroops → 0\.25 XLM/)
    ).toBeInTheDocument();
    expect(
      within(section).getByText(/5,000,000 stroops → 0\.5 XLM/)
    ).toBeInTheDocument();
    expect(
      within(section).getByText(/7,500,000 stroops → 0\.75 XLM/)
    ).toBeInTheDocument();

    const rows = within(section).getAllByRole("listitem");
    expect(within(rows[0]).getByText("No match")).toBeInTheDocument();
    expect(within(rows[1]).getByText("Match")).toBeInTheDocument();
    expect(within(rows[2]).getByText("Match")).toBeInTheDocument();

    // Ratio observations (0..1) compared against a percentage (%) threshold,
    // including 0.29 which produces IEEE-754 noise without precision cleaning.
    const ratioDraft: VisualRuleTree = Object.freeze({
      metric: "error_rate",
      operator: ">=",
      threshold: 29,
      unit: "%",
    });

    rerender(
      <VisualRuleBuilder
        value={ratioDraft}
        onChange={onChange}
        sampleObservations={[
          { id: "below-ratio", label: "Below", value: 0.2, unit: "ratio" },
          { id: "equal-ratio", label: "Boundary", value: 0.29, unit: "ratio" },
          { id: "above-ratio", label: "Above", value: 0.4, unit: "ratio" },
        ]}
      />
    );

    expect(
      within(section).getByText("2 of 3 samples match")
    ).toBeInTheDocument();
    expect(within(section).getByText(/0\.29 ratio → 29 %/)).toBeInTheDocument();
    const ratioRows = within(section).getAllByRole("listitem");
    expect(within(ratioRows[0]).getByText("No match")).toBeInTheDocument();
    expect(within(ratioRows[1]).getByText("Match")).toBeInTheDocument();
    expect(within(ratioRows[2]).getByText("Match")).toBeInTheDocument();

    expect(onChange).not.toHaveBeenCalled();
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(setItemSpy).not.toHaveBeenCalled();
  });

  it("switches built-in deterministic sample units locally without mutating the draft", () => {
    const draft: VisualRuleTree = Object.freeze({
      metric: "fee_per_invocation",
      operator: ">",
      threshold: 0.5,
      unit: "XLM",
    });
    const draftSnapshot = structuredClone(draft);
    const onChange = vi.fn();

    render(<VisualRuleBuilder value={draft} onChange={onChange} />);

    const section = screen.getByRole("region", {
      name: "Sample observations preview",
    });
    const sampleUnitSelect = within(section).getByLabelText("Sample unit");

    fireEvent.change(sampleUnitSelect, { target: { value: "stroops" } });

    expect(
      within(section).getByText(/2,500,000 stroops → 0\.25 XLM/)
    ).toBeInTheDocument();
    expect(
      within(section).getByText(/5,000,000 stroops → 0\.5 XLM/)
    ).toBeInTheDocument();
    expect(
      within(section).getByText(/7,500,000 stroops → 0\.75 XLM/)
    ).toBeInTheDocument();
    expect(
      within(section).getByText("1 of 3 samples match")
    ).toBeInTheDocument();

    expect(draft).toEqual(draftSnapshot);
    expect(onChange).not.toHaveBeenCalled();
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(setItemSpy).not.toHaveBeenCalled();
  });

  it("shows unsupported predicates explicitly and flags incompatible sample units", () => {
    const onChange = vi.fn();

    const { rerender } = render(
      <VisualRuleBuilder
        value={{
          metric: "fee_per_invocation",
          operator: "~=",
          threshold: 0.5,
          unit: "XLM",
        }}
        onChange={onChange}
      />
    );

    const section = screen.getByRole("region", {
      name: "Sample observations preview",
    });
    expect(within(section).getByRole("status")).toHaveTextContent(
      /Unsupported predicate: operator "~="/
    );

    // Unsupported aggregation
    rerender(
      <VisualRuleBuilder
        value={{
          aggregation: "rate",
          metric: "events",
          operator: ">",
          threshold: 10,
        }}
        onChange={onChange}
      />
    );
    expect(within(section).getByRole("status")).toHaveTextContent(
      /Unsupported predicate: aggregation "rate"/
    );

    // Incompatible unit for metric
    rerender(
      <VisualRuleBuilder
        value={{
          metric: "error_rate",
          operator: ">",
          threshold: 0.5,
          unit: "XLM",
        }}
        onChange={onChange}
      />
    );
    expect(within(section).getByRole("status")).toHaveTextContent(
      /Unsupported predicate: unit "XLM" is incompatible with metric "error_rate"/
    );

    // Non-finite threshold
    rerender(
      <VisualRuleBuilder
        value={{
          metric: "invocations",
          operator: ">",
          threshold: Number.NaN,
        }}
        onChange={onChange}
      />
    );
    expect(within(section).getByRole("status")).toHaveTextContent(
      /Unsupported predicate: threshold must be a finite numeric value/
    );

    // Incompatible sample observation unit alongside valid samples
    rerender(
      <VisualRuleBuilder
        value={{
          metric: "fee_per_invocation",
          operator: ">",
          threshold: 0.5,
          unit: "XLM",
        }}
        onChange={onChange}
        sampleObservations={[
          { id: "bad", label: "Byte sample", value: 1024, unit: "bytes" },
          { id: "good", label: "High fee", value: 1, unit: "XLM" },
        ]}
      />
    );
    const rows = within(section).getAllByRole("listitem");
    expect(within(rows[0]).getByText("Unsupported")).toBeInTheDocument();
    expect(
      within(rows[0]).getByText(/Sample unit "bytes" is incompatible/)
    ).toBeInTheDocument();
    expect(within(rows[1]).getByText("Match")).toBeInTheDocument();

    expect(onChange).not.toHaveBeenCalled();
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(setItemSpy).not.toHaveBeenCalled();
  });
});
