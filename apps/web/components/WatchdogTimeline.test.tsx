import * as matchers from "@testing-library/jest-dom/matchers";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { WatchdogTimeline } from "./WatchdogTimeline";
import type { HealthCheck } from "@/lib/types";

expect.extend(matchers);

afterEach(cleanup);

function check(
  status: string,
  timestamp: string,
  ledger: number,
  tx: string
): HealthCheck {
  return {
    contract_id: "CAIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRCEIRDB3V",
    status,
    metadata: "",
    ledger,
    tx_hash: tx,
    timestamp,
  };
}

describe("WatchdogTimeline", () => {
  it("collapses repeated checks, opens a new run on recovery and marks ongoing", () => {
    render(
      <WatchdogTimeline
        checks={[
          check("Healthy", "2026-11-19T11:00:00Z", 100, "a"),
          check("Healthy", "2026-11-19T11:05:00Z", 101, "b"),
          check("Degraded", "2026-11-19T11:10:00Z", 102, "c"),
          check("Healthy", "2026-11-19T11:15:00Z", 103, "d"),
        ]}
      />
    );

    const entries = screen.getAllByTestId("timeline-status-entry");
    expect(entries).toHaveLength(3);
    expect(entries[0]).toHaveTextContent("Healthy");
    expect(entries[0]).toHaveTextContent("2 checks");
    expect(entries[1]).toHaveTextContent("Degraded");
    expect(entries[1]).toHaveTextContent("1 check");
    expect(entries[2]).toHaveTextContent("Healthy");
    expect(entries[2]).toHaveAttribute("data-ongoing", "true");
    expect(within(entries[2]).getByTestId("timeline-ongoing")).toHaveTextContent(
      "Ongoing"
    );
    expect(within(entries[0]).queryByTestId("timeline-ongoing")).toBeNull();
  });

  it("renders one readable entry for a single check", () => {
    render(
      <WatchdogTimeline
        checks={[check("Healthy", "2026-11-19T11:00:00Z", 100, "a")]}
      />
    );

    const entries = screen.getAllByTestId("timeline-status-entry");
    expect(entries).toHaveLength(1);
    expect(entries[0]).toHaveTextContent("Healthy");
    expect(entries[0]).toHaveTextContent("1 check");
    expect(entries[0]).toHaveTextContent("Ongoing");
  });
});
