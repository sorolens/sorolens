/**
 * Tests for components/compare/CompareView.tsx
 *
 * vitest + @testing-library/react. next/navigation and @/lib/api are mocked so
 * the component can be driven with deterministic data; recharts is stubbed to
 * plain elements because jsdom has no layout engine.
 */

import * as matchers from "@testing-library/jest-dom/matchers";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mockReplace = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace: mockReplace, push: vi.fn(), prefetch: vi.fn() }),
}));

const mockListContractsAll = vi.fn();
const mockGetCompare = vi.fn();
const mockGetCompareAllEntries = vi.fn();

vi.mock("@/lib/api", () => ({
  listContractsAll: (...args: unknown[]) => mockListContractsAll(...args),
  getCompare: (...args: unknown[]) => mockGetCompare(...args),
}));

vi.mock("@/lib/compareAll", () => ({
  getCompareAllEntries: (...args: unknown[]) =>
    mockGetCompareAllEntries(...args),
}));

vi.mock("recharts", () => ({
  ResponsiveContainer: ({ children }: { children?: React.ReactNode }) => (
    <div data-testid="recharts-container">{children}</div>
  ),
  AreaChart: ({ children }: { children?: React.ReactNode }) => (
    <div>{children}</div>
  ),
  Area: () => <div data-testid="recharts-area" />,
}));

import { CompareView } from "./CompareView";
import type { CompareContractEntry, ContractSummary } from "@/lib/types";

expect.extend(matchers);

const ID_A = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA";
const ID_B = "CBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB";
const ID_C = "CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC";

function contract(id: string, label: string, network: string): ContractSummary {
  return {
    id,
    network,
    label,
    status: "active",
    wasm_hash: null,
    added_at: "2026-09-01T00:00:00Z",
    last_activity_at: null,
  };
}

const CONTRACTS = [
  contract(ID_A, "Alpha", "testnet"),
  contract(ID_B, "Beta", "mainnet"),
  contract(ID_C, "Gamma", "futurenet"),
];

function entry(overrides: Partial<CompareContractEntry>): CompareContractEntry {
  return {
    id: ID_A,
    network: "testnet",
    label: "Alpha",
    status: "active",
    tracked: true,
    has_data: true,
    event_count: 100,
    invocation_count: 50,
    avg_cpu: 1000,
    avg_fee: 200,
    health_score: 90,
    last_synced_ledger: 10,
    event_volume: [{ timestamp: "2026-09-25T00:00:00Z", count: 5 }],
    ...overrides,
  };
}

describe("CompareView", () => {
  beforeEach(() => {
    mockReplace.mockReset();
    mockListContractsAll.mockReset();
    mockGetCompare.mockReset();
    mockGetCompareAllEntries.mockReset();
    mockGetCompareAllEntries.mockResolvedValue([]);
    mockListContractsAll.mockResolvedValue({ contracts: CONTRACTS });
    mockGetCompare.mockResolvedValue({
      window: "7d",
      contracts: [
        entry({}),
        entry({
          id: ID_B,
          network: "mainnet",
          label: "Beta",
          event_count: 10,
          avg_cpu: 5000,
          avg_fee: 400,
          health_score: 40,
        }),
      ],
    });
  });

  afterEach(cleanup);
  it("shows a zero contribution and explains missing component data", async () => {
    mockGetCompare.mockResolvedValue({
      window: "7d",
      contracts: [
        entry({
          health_components: {
            uptime: 0,
            error_rate: 80,
            performance: 90,
            storage_ttl: 100,
          },
        }),
        entry({
          id: ID_B,
          label: "Beta",
          health_score: null,
        }),
      ],
    });

    render(<CompareView initialIds={[ID_A, ID_B]} initialWindow="7d" />);

    expect(await screen.findByText("0 of 40 points")).toBeVisible();
    expect(
      screen.getByText("Health score components unavailable.")
    ).toBeVisible();
  });

  it("fetches the comparison in one round-trip and renders both columns", async () => {
    render(<CompareView initialIds={[ID_A, ID_B]} initialWindow="7d" />);

    await waitFor(() =>
      expect(screen.getByText("90% worse")).toBeInTheDocument()
    );

    expect(mockGetCompare).toHaveBeenCalledWith([ID_A, ID_B], "7d");
    // Both columns rendered.
    expect(screen.getAllByText("Alpha").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Beta").length).toBeGreaterThan(0);
    // Both slots are filled in the picker.
    expect(screen.getAllByTestId("compare-slot-filled")).toHaveLength(2);
  });

  it("mirrors the selection into a shareable URL", async () => {
    render(<CompareView initialIds={[ID_A, ID_B]} initialWindow="7d" />);

    await waitFor(() =>
      expect(mockReplace).toHaveBeenCalledWith(`/compare?ids=${ID_A},${ID_B}`, {
        scroll: false,
      })
    );
  });

  it("renders a contract with no data yet without failing the comparison", async () => {
    mockListContractsAll.mockResolvedValue({ contracts: CONTRACTS });
    mockGetCompare.mockResolvedValue({
      window: "7d",
      contracts: [
        entry({}),
        entry({
          id: ID_C,
          network: "futurenet",
          label: "Gamma",
          tracked: true,
          has_data: false,
          event_count: 0,
          invocation_count: 0,
          avg_cpu: 0,
          avg_fee: 0,
          health_score: null,
          event_volume: [],
        }),
      ],
    });

    render(<CompareView initialIds={[ID_A, ID_C]} initialWindow="7d" />);

    await waitFor(() =>
      expect(
        screen.getByText("No data yet for this contract.")
      ).toBeInTheDocument()
    );
    expect(screen.getByTestId("sparkline-empty")).toBeInTheDocument();
  });

  it("offers every time window, including All", () => {
    render(<CompareView initialIds={[ID_A]} initialWindow="7d" />);
    for (const label of ["24h", "7d", "30d", "All"]) {
      expect(screen.getByRole("button", { name: label })).toBeInTheDocument();
    }
  });

  it("assembles the All window client-side instead of asking the API for it", async () => {
    mockGetCompareAllEntries.mockResolvedValue([
      entry({
        event_count: 9000,
        invocation_count: 4000,
        avg_cpu: null,
        avg_fee: null,
      }),
      entry({
        id: ID_B,
        network: "mainnet",
        label: "Beta",
        event_count: 800,
        invocation_count: 300,
        avg_cpu: null,
        avg_fee: null,
      }),
    ]);
    render(<CompareView initialIds={[ID_A, ID_B]} initialWindow="7d" />);

    fireEvent.click(screen.getByRole("button", { name: "All" }));

    await waitFor(() =>
      expect(mockGetCompareAllEntries).toHaveBeenCalledWith([ID_A, ID_B])
    );
    // The All window never hits /api/v1/compare, which would normalise it
    // to 24h and label 24h data as lifetime totals.
    expect(mockGetCompare).not.toHaveBeenCalledWith([ID_A, ID_B], "all");
    // Null lifetime averages render as em dashes, not zeros.
    await waitFor(() => expect(screen.getAllByText("—").length).toBe(4));
  });

  it("shows signed differences relative to the chosen baseline and clears them", async () => {
    render(<CompareView initialIds={[ID_A, ID_B]} initialWindow="7d" />);

    const baseline = await screen.findByLabelText("Baseline contract");
    expect(screen.queryByTestId("difference-event_count")).toBeNull();

    fireEvent.change(baseline, { target: { value: ID_A } });
    await waitFor(() =>
      expect(screen.getByTestId("difference-event_count")).toHaveTextContent(
        "-90 (-90%)"
      )
    );
    expect(screen.getAllByTestId("compare-baseline-badge")).toHaveLength(1);

    fireEvent.change(baseline, { target: { value: ID_B } });
    await waitFor(() =>
      expect(screen.getByTestId("difference-event_count")).toHaveTextContent(
        "+90 (+900%)"
      )
    );

    fireEvent.change(baseline, { target: { value: "" } });
    await waitFor(() =>
      expect(screen.queryByTestId("difference-event_count")).toBeNull()
    );
    expect(screen.queryByTestId("compare-baseline-badge")).toBeNull();
  });

  it("never renders NaN or infinity for missing or zero baseline values", async () => {
    mockGetCompare.mockResolvedValue({
      window: "7d",
      contracts: [
        entry({ avg_cpu: null, avg_fee: 0 }),
        entry({ id: ID_B, label: "Beta", avg_cpu: 100, avg_fee: 50 }),
      ],
    });
    const { container } = render(
      <CompareView initialIds={[ID_A, ID_B]} initialWindow="7d" />
    );
    const baseline = await screen.findByLabelText("Baseline contract");
    fireEvent.change(baseline, { target: { value: ID_A } });

    await waitFor(() =>
      expect(screen.getByTestId("difference-avg_fee")).toHaveTextContent(
        "+50"
      )
    );
    expect(screen.queryByTestId("difference-avg_cpu")).toBeNull();
    expect(container.textContent).not.toMatch(/NaN|Infinity/);
  });

  it("surfaces malformed ids from the URL instead of failing silently", () => {
    render(
      <CompareView
        initialIds={[ID_A, ID_B]}
        initialWindow="7d"
        droppedInvalid={2}
      />
    );
    const note = screen.getByTestId("compare-url-note");
    expect(note).toHaveTextContent("2 invalid contract IDs were ignored");
  });

  it("notes when more than four contracts were requested", () => {
    render(
      <CompareView
        initialIds={[ID_A, ID_B]}
        initialWindow="7d"
        truncatedExtra={1}
      />
    );
    expect(screen.getByTestId("compare-url-note")).toHaveTextContent(
      "1 more was dropped"
    );
  });
});
