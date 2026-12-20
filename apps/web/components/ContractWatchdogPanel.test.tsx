/**
 * Regression tests for issue #987: the panel derives the most recent healthy
 * observation from the loaded checks and shows its timestamp and elapsed age,
 * explains the loaded history boundary, handles unsorted checks, no healthy
 * samples and a newly recovered contract — all without extra polling.
 */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import type { AnchorHTMLAttributes, ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ContractWatchdogPanel } from "./ContractWatchdogPanel";
import type { HealthCheck } from "@/lib/types";

const listHealthChecks = vi.fn();

vi.mock("@/lib/api", () => ({
  listHealthChecks: (...args: unknown[]) => listHealthChecks(...args),
}));

// The health-score card has its own fetch and test suite; stub it here so the
// panel tests stay focused on the last-healthy derivation.
vi.mock("@/components/HealthScoreCard", () => ({
  HealthScoreCard: () => null,
}));

vi.mock("next/link", () => ({
  default: ({
    children,
    href,
    ...rest
  }: {
    children: ReactNode;
    href: string;
  } & AnchorHTMLAttributes<HTMLAnchorElement>) => (
    <a href={href} {...rest}>
      {children}
    </a>
  ),
}));

function check(status: string, timestamp: string, tx = "tx"): HealthCheck {
  return {
    contract_id: "C1",
    status,
    metadata: "",
    ledger: 1,
    tx_hash: tx,
    timestamp,
  } as HealthCheck;
}

afterEach(() => {
  cleanup();
  listHealthChecks.mockReset();
  vi.useRealTimers();
});

describe("ContractWatchdogPanel last healthy check", () => {
  it("shows the timestamp and elapsed age of the most recent healthy check", async () => {
    vi.setSystemTime(new Date("2026-12-20T12:00:00Z"));
    listHealthChecks.mockResolvedValue({
      health_checks: [
        check("Unresponsive", "2026-12-20T11:00:00Z", "t3"),
        check("Healthy", "2026-12-20T10:00:00Z", "t2"),
      ],
    });
    render(<ContractWatchdogPanel contractId="C1" />);

    const time = await screen.findByRole("time");
    expect(time).toHaveAttribute("dateTime", "2026-12-20T10:00:00Z");
    expect(
      screen.getByText(/\(2h ago\)/)
    ).toBeInTheDocument();
  });

  it("handles unsorted checks by picking the newest healthy sample", async () => {
    vi.setSystemTime(new Date("2026-12-20T12:00:00Z"));
    listHealthChecks.mockResolvedValue({
      health_checks: [
        check("Healthy", "2026-12-20T11:30:00Z", "t-newest"),
        check("Degraded", "2026-12-20T11:59:00Z", "t-degraded"),
        check("Healthy", "2026-12-20T09:00:00Z", "t-oldest"),
      ],
    });
    render(<ContractWatchdogPanel contractId="C1" />);

    const time = await screen.findByRole("time");
    expect(time).toHaveAttribute("dateTime", "2026-12-20T11:30:00Z");
    expect(screen.getByText(/\(30m ago\)/)).toBeInTheDocument();
  });

  it("reports a newly recovered contract as just healthy", async () => {
    vi.setSystemTime(new Date("2026-12-20T12:00:00Z"));
    listHealthChecks.mockResolvedValue({
      health_checks: [
        check("Degraded", "2026-12-20T10:00:00Z", "t1"),
        check("Healthy", "2026-12-20T11:59:40Z", "t2"),
      ],
    });
    render(<ContractWatchdogPanel contractId="C1" />);

    const time = await screen.findByRole("time");
    expect(time).toHaveAttribute("dateTime", "2026-12-20T11:59:40Z");
    expect(screen.getByText(/\(just now\)/)).toBeInTheDocument();
  });

  it("explains when no healthy sample exists in the loaded history", async () => {
    listHealthChecks.mockResolvedValue({
      health_checks: [
        check("Degraded", "2026-12-20T11:00:00Z", "t1"),
        check("Unresponsive", "2026-12-20T11:30:00Z", "t2"),
      ],
    });
    render(<ContractWatchdogPanel contractId="C1" />);

    expect(
      await screen.findByText(/no healthy check in the loaded history/i)
    ).toBeInTheDocument();
    expect(screen.queryByRole("time")).not.toBeInTheDocument();
    expect(
      screen.getByText(/all 2 recorded checks loaded/i)
    ).toBeInTheDocument();
  });

  it("states the loaded history boundary when the window is capped", async () => {
    const checks = Array.from({ length: 50 }, (_, i) =>
      check(
        i === 10 ? "Healthy" : "Degraded",
        new Date(Date.UTC(2026, 11, 20, 10, i)).toISOString(),
        `t${i}`
      )
    );
    listHealthChecks.mockResolvedValue({ health_checks: checks });
    render(<ContractWatchdogPanel contractId="C1" />);

    expect(
      await screen.findByText(/50 most recent checks loaded/i)
    ).toBeInTheDocument();
    expect(
      screen.getByText(/earlier healthy check may exist/i)
    ).toBeInTheDocument();
  });

  it("handles contracts with no recorded checks", async () => {
    listHealthChecks.mockResolvedValue({ health_checks: [] });
    render(<ContractWatchdogPanel contractId="C1" />);

    expect(
      await screen.findByText(/no health checks are recorded/i)
    ).toBeInTheDocument();
  });

  it("fetches the check history once without polling", async () => {
    listHealthChecks.mockResolvedValue({ health_checks: [] });
    render(<ContractWatchdogPanel contractId="C1" />);

    await screen.findByText(/no health checks are recorded/i);
    expect(listHealthChecks).toHaveBeenCalledTimes(1);
    expect(listHealthChecks).toHaveBeenCalledWith("C1", 50);
  });

  it("shows an unavailable message when the history fetch fails", async () => {
    listHealthChecks.mockRejectedValue(new Error("boom"));
    render(<ContractWatchdogPanel contractId="C1" />);

    expect(
      await screen.findByText(/history is unavailable/i)
    ).toBeInTheDocument();
  });
});
