import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ContractPicker } from "./ContractPicker";
import type { MonitoredContract } from "@/lib/types";

const mockListMonitoredContracts = vi.fn();

vi.mock("@/lib/api", () => ({
  listMonitoredContracts: (...args: unknown[]) =>
    mockListMonitoredContracts(...args),
}));

const contractA = "CA11111111111111111111111111111111111111111111111111111111";
const contractB = "CB22222222222222222222222222222222222222222222222222222222";

const monitoredContracts: MonitoredContract[] = [
  {
    contract_id: contractA,
    name: "Stellar Liquidity Pool",
    network: "testnet",
    owner: "G111",
    status: "Healthy",
    last_check: null,
    check_interval: 60,
    registered_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  },
  {
    contract_id: contractB,
    name: "Yield Optimizer Vault",
    network: "testnet",
    owner: "G222",
    status: "Healthy",
    last_check: null,
    check_interval: 60,
    registered_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  },
];

async function renderOpenPicker(onChange = vi.fn()) {
  render(<ContractPicker value="" onChange={onChange} />);
  fireEvent.click(screen.getByTestId("contract-picker-trigger"));
  await waitFor(() =>
    expect(screen.getAllByTestId("contract-picker-item")).toHaveLength(2)
  );
  return onChange;
}

describe("ContractPicker contract link pasting", () => {
  beforeEach(() => {
    mockListMonitoredContracts.mockReset();
    mockListMonitoredContracts.mockResolvedValue({
      contracts: monitoredContracts,
      next_cursor: "",
    });
  });

  afterEach(() => {
    cleanup();
  });

  it("resolves a Sorolens contract URL with a query to its ID before filtering", async () => {
    const onChange = await renderOpenPicker();

    fireEvent.change(screen.getByTestId("contract-picker-search"), {
      target: {
        value: `https://sorolens-web-iota.vercel.app/contracts/${contractB}?tab=events`,
      },
    });

    expect(onChange).toHaveBeenCalledWith(contractB);
    expect(screen.getAllByTestId("contract-picker-item")).toHaveLength(1);
    expect(screen.getByText("Yield Optimizer Vault")).toBeDefined();
    expect(screen.queryByText("Stellar Liquidity Pool")).toBeNull();
  });

  it.each([
    "https://example.com/contracts/CA11111111111111111111111111111111111111111111111111111111?tab=events",
    "https://sorolens-web-iota.vercel.app/events/CA11111111111111111111111111111111111111111111111111111111?tab=events",
    "https://sorolens-web-iota.vercel.app/contracts/CA11111111111111111111111111111111111111111111111111111111/events?tab=events",
    "https://sorolens-web-iota.vercel.app/contracts/NOT_A_VALID_ID?tab=events",
    "https://sorolens-web-iota.vercel.app/contracts?contract=CA11111111111111111111111111111111111111111111111111111111",
  ])("does not auto-select for invalid link %s", async (link) => {
    const onChange = await renderOpenPicker();

    fireEvent.change(screen.getByTestId("contract-picker-search"), {
      target: { value: link },
    });

    expect(onChange).not.toHaveBeenCalled();
  });

  it("preserves ordinary label search", async () => {
    const onChange = await renderOpenPicker();

    fireEvent.change(screen.getByTestId("contract-picker-search"), {
      target: { value: "Yield" },
    });

    expect(onChange).not.toHaveBeenCalled();
    expect(screen.getAllByTestId("contract-picker-item")).toHaveLength(1);
    expect(screen.getByText("Yield Optimizer Vault")).toBeDefined();
  });
});
