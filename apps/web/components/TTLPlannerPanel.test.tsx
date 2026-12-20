/**
 * Tests for apps/web/components/TTLPlannerPanel.tsx (issue #830)
 */

import "@testing-library/jest-dom/vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TTLPlannerPanel } from "./TTLPlannerPanel";
import type { StorageEntry } from "@/lib/types";

afterEach(cleanup);

function makeEntry(
  keyXdr: string,
  ledgersUntilExpiry: number | null
): StorageEntry {
  return {
    key_xdr: keyXdr,
    key_decoded: null,
    value_xdr: null,
    value_decoded: null,
    durability: "persistent",
    live_until_ledger: 1000,
    ledgers_until_expiry: ledgersUntilExpiry,
    status: "live",
    last_modified_ledger: 500,
  };
}

describe("TTLPlannerPanel", () => {
  it("renders when entries are expiring within the threshold", () => {
    const entries = [makeEntry("AAAA", 1000)];
    render(
      <TTLPlannerPanel
        entries={entries}
        currentLedger={1_000_000}
        network="testnet"
      />
    );
    expect(screen.getByText(/TTL Extension Planner/i)).toBeInTheDocument();
  });

  it("renders nothing when no entries are near expiry", () => {
    const entries = [makeEntry("AAAA", 999_999)];
    const { container } = render(
      <TTLPlannerPanel
        entries={entries}
        currentLedger={1_000_000}
        network="testnet"
      />
    );
    expect(container.firstChild).toBeNull();
  });

  it("renders nothing when entries array is empty", () => {
    const { container } = render(
      <TTLPlannerPanel
        entries={[]}
        currentLedger={1_000_000}
        network="testnet"
      />
    );
    expect(container.firstChild).toBeNull();
  });

  it("lists the expiring entry", () => {
    const entries = [makeEntry("EXPIRING_KEY_XDR", 500)];
    render(
      <TTLPlannerPanel
        entries={entries}
        currentLedger={1_000_000}
        network="testnet"
      />
    );
    expect(screen.getByText(/500 ledgers/)).toBeInTheDocument();
  });
});

// Issue #962: a plan belongs to the selection, network and extension length it
// was generated for. Editing any of them, or a refresh that drops a selected
// key, must never leave an older command available to copy.
describe("TTLPlannerPanel stale plans (#962)", () => {
  type Deferred = {
    resolve: (command: string, count: number) => void;
    body: { keys: string[]; newLiveUntilLedger: number; network: string };
  };
  let requests: Deferred[];

  beforeEach(() => {
    requests = [];
    vi.stubGlobal(
      "fetch",
      vi.fn((_url: string, init: RequestInit) => {
        return new Promise<Response>((resolveFetch) => {
          requests.push({
            body: JSON.parse(String(init.body)),
            resolve: (command, count) =>
              resolveFetch(
                new Response(
                  JSON.stringify({ cli_command: command, entry_count: count }),
                  {
                    status: 200,
                    headers: { "Content-Type": "application/json" },
                  }
                )
              ),
          });
        });
      })
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const entriesAB = [makeEntry("KEY_A", 100), makeEntry("KEY_B", 200)];

  function renderPanel(entries = entriesAB, network = "testnet") {
    return render(
      <TTLPlannerPanel
        entries={entries}
        currentLedger={1_000}
        network={network}
      />
    );
  }

  const select = (key: string) =>
    fireEvent.click(screen.getByLabelText(`Select entry ${key}`));
  const generate = () =>
    fireEvent.click(
      screen.getByRole("button", { name: "Generate CLI Command" })
    );
  const setDuration = (ledgers: number) =>
    fireEvent.change(screen.getByLabelText("Extension ledgers"), {
      target: { value: String(ledgers) },
    });

  function expectNoCommand() {
    expect(
      screen.queryByText(/stellar contract extend/)
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Copy to clipboard" })
    ).not.toBeInTheDocument();
  }

  it("drops the response when the duration changes during a pending request", async () => {
    renderPanel();
    select("KEY_A");
    generate();
    expect(screen.getByRole("button", { name: "Planning…" })).toBeDisabled();

    setDuration(500);
    // The obsolete request no longer blocks a new plan.
    expect(
      screen.getByRole("button", { name: "Generate CLI Command" })
    ).toBeEnabled();

    await act(async () => {
      requests[0].resolve("stellar contract extend --old", 1);
    });
    expectNoCommand();

    generate();
    expect(requests[1].body.newLiveUntilLedger).toBe(1_000 + 500);
    await act(async () => {
      requests[1].resolve("stellar contract extend --new", 1);
    });
    expect(
      screen.getByText("stellar contract extend --new")
    ).toBeInTheDocument();
  });

  it("ignores a late response that arrives after a newer request", async () => {
    renderPanel();
    select("KEY_A");
    generate();
    setDuration(500);
    generate();

    await act(async () => {
      requests[1].resolve("stellar contract extend --new", 1);
    });
    await act(async () => {
      requests[0].resolve("stellar contract extend --old", 1);
    });

    expect(
      screen.getByText("stellar contract extend --new")
    ).toBeInTheDocument();
    expect(
      screen.queryByText("stellar contract extend --old")
    ).not.toBeInTheDocument();
  });

  it("clears a finished plan when the duration, selection or network changes", async () => {
    const { rerender } = renderPanel();
    select("KEY_A");
    generate();
    await act(async () => {
      requests[0].resolve("stellar contract extend --a", 1);
    });
    expect(
      screen.getByRole("button", { name: "Copy to clipboard" })
    ).toBeVisible();

    setDuration(500);
    expectNoCommand();

    generate();
    await act(async () => {
      requests[1].resolve("stellar contract extend --a500", 1);
    });
    select("KEY_B");
    expectNoCommand();

    generate();
    await act(async () => {
      requests[2].resolve("stellar contract extend --ab", 2);
    });
    expect(
      screen.getByText("stellar contract extend --ab")
    ).toBeInTheDocument();
    rerender(
      <TTLPlannerPanel
        entries={entriesAB}
        currentLedger={1_000}
        network="mainnet"
      />
    );
    expectNoCommand();
  });

  it("drops a selected key that disappears on refresh, with its plan", async () => {
    const { rerender } = renderPanel();
    select("KEY_A");
    select("KEY_B");
    generate();
    await act(async () => {
      requests[0].resolve("stellar contract extend --ab", 2);
    });
    expect(
      screen.getByText("stellar contract extend --ab")
    ).toBeInTheDocument();

    // KEY_A was extended elsewhere and is no longer near expiry.
    rerender(
      <TTLPlannerPanel
        entries={[makeEntry("KEY_A", 999_999), makeEntry("KEY_B", 200)]}
        currentLedger={1_000}
        network="testnet"
      />
    );
    expectNoCommand();
    expect(
      screen.queryByLabelText("Select entry KEY_A")
    ).not.toBeInTheDocument();
    expect(screen.getByLabelText("Select entry KEY_B")).toBeChecked();

    generate();
    expect(requests[1].body.keys).toEqual(["KEY_B"]);
  });

  it("drops the pending response when a refresh removes a selected key", async () => {
    const { rerender } = renderPanel();
    select("KEY_A");
    generate();

    rerender(
      <TTLPlannerPanel
        entries={[makeEntry("KEY_B", 200)]}
        currentLedger={1_000}
        network="testnet"
      />
    );
    await act(async () => {
      requests[0].resolve("stellar contract extend --a", 1);
    });

    expectNoCommand();
    // Nothing left selected, so nothing can be planned.
    expect(
      screen.getByRole("button", { name: "Generate CLI Command" })
    ).toBeDisabled();
  });
});
