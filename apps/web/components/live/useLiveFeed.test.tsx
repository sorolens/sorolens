/**
 * Tests for the /live data feed (issue #139).
 *
 * The hook is exercised through a tiny harness that renders its state, with a
 * short refresh interval so real timers can be used and the polling behaviour
 * is observed rather than asserted about.
 */

import * as matchers from "@testing-library/jest-dom/matchers";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import React from "react";

expect.extend(matchers);

const mockGetRecentEvents = vi.fn();
const mockGetLiveActivity = vi.fn();

vi.mock("@/lib/api", () => ({
  getRecentEvents: (...args: unknown[]) => mockGetRecentEvents(...args),
  getLiveActivity: (...args: unknown[]) => mockGetLiveActivity(...args),
}));

import { TICKER_SIZE, useLiveFeed } from "./useLiveFeed";

function event(id: string, minutesAgo = 0) {
  return {
    id,
    contract_id: "CCONTRACT",
    network: "testnet",
    ledger: 100 + minutesAgo,
    ledger_closed_at: new Date(Date.now() - minutesAgo * 60_000).toISOString(),
    tx_hash: `tx-${id}`,
    type: "contract",
    topic_decoded: ["transfer"],
    topic_xdr: [],
    value_decoded: null,
    value_xdr: "",
    in_successful_call: true,
  };
}

function activity(contractId: string, total: number) {
  return {
    contract_id: contractId,
    label: "",
    network: "testnet",
    total,
    per_minute: [total],
  };
}

function Harness({ refreshMs = 60 }: { refreshMs?: number }) {
  const feed = useLiveFeed(refreshMs, 5);
  return (
    <div>
      <span data-testid="ids">{feed.events.map((e) => e.id).join(",")}</span>
      <span data-testid="totals">
        {feed.contracts.map((c) => `${c.contract_id}:${c.total}`).join(",")}
      </span>
      <span data-testid="new">{[...feed.newIds].join(",")}</span>
      <span data-testid="error">{feed.error ?? ""}</span>
      <span data-testid="loading">{String(feed.loading)}</span>
    </div>
  );
}

beforeEach(() => {
  mockGetRecentEvents.mockReset();
  mockGetLiveActivity.mockReset();
  mockGetRecentEvents.mockResolvedValue({ events: [event("evt_1")] });
  mockGetLiveActivity.mockResolvedValue({
    minutes: 5,
    window_start: new Date().toISOString(),
    contracts: [activity("CA", 1)],
  });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.useRealTimers();
  Object.defineProperty(navigator, "onLine", {
    configurable: true,
    get: () => true,
  });
  // The hidden-visibility test replaces this getter; put it back so test
  // order cannot affect the other cases.
  Object.defineProperty(document, "visibilityState", {
    configurable: true,
    get: () => "visible",
  });
});

describe("useLiveFeed", () => {
  it("loads events and activity, then stops loading", async () => {
    render(<Harness />);

    await waitFor(() =>
      expect(screen.getByTestId("ids").textContent).toBe("evt_1")
    );
    expect(screen.getByTestId("totals").textContent).toBe("CA:1");
    expect(screen.getByTestId("loading").textContent).toBe("false");
  });

  it("polls again without the caller doing anything", async () => {
    render(<Harness />);
    await waitFor(() =>
      expect(screen.getByTestId("ids").textContent).toBe("evt_1")
    );

    await waitFor(
      () => expect(mockGetRecentEvents.mock.calls.length).toBeGreaterThan(1),
      { timeout: 2000 }
    );
  });

  it("merges new events newest-first and keeps the existing ones", async () => {
    mockGetRecentEvents
      .mockResolvedValueOnce({ events: [event("evt_1", 5)] })
      .mockResolvedValue({ events: [event("evt_2", 1), event("evt_1", 5)] });

    render(<Harness />);
    await waitFor(() =>
      expect(screen.getByTestId("ids").textContent).toBe("evt_1")
    );

    await waitFor(
      () => expect(screen.getByTestId("ids").textContent).toBe("evt_2,evt_1"),
      { timeout: 2000 }
    );
  });

  it("de-duplicates events that a later poll returns again", async () => {
    mockGetRecentEvents.mockResolvedValue({
      events: [event("evt_1", 1), event("evt_1", 1)],
    });

    render(<Harness />);
    await waitFor(() =>
      expect(screen.getByTestId("ids").textContent).toBe("evt_1")
    );

    // Several polls have happened by now; the list must still hold one row.
    await waitFor(
      () => expect(mockGetRecentEvents.mock.calls.length).toBeGreaterThan(2),
      { timeout: 2000 }
    );
    expect(screen.getByTestId("ids").textContent).toBe("evt_1");
  });

  it("caps the list at TICKER_SIZE", async () => {
    mockGetRecentEvents.mockResolvedValue({
      events: Array.from({ length: TICKER_SIZE + 20 }, (_, i) =>
        event(`evt_${String(i).padStart(3, "0")}`, i)
      ),
    });

    render(<Harness />);
    await waitFor(() =>
      expect(screen.getByTestId("ids").textContent.split(",").length).toBe(
        TICKER_SIZE
      )
    );
  });

  it("flags only the newly arrived ids", async () => {
    mockGetRecentEvents
      .mockResolvedValueOnce({ events: [event("evt_1", 5)] })
      .mockResolvedValue({ events: [event("evt_2", 1), event("evt_1", 5)] });

    render(<Harness />);
    await waitFor(() =>
      expect(screen.getByTestId("ids").textContent).toBe("evt_1")
    );
    // The first load is not "new" — nothing is highlighted on mount.
    expect(screen.getByTestId("new").textContent).toBe("");

    await waitFor(
      () => expect(screen.getByTestId("new").textContent).toBe("evt_2"),
      {
        timeout: 2000,
      }
    );
  });

  it("keeps the last good data and reports the error when a poll fails", async () => {
    mockGetRecentEvents
      .mockResolvedValueOnce({ events: [event("evt_1")] })
      .mockRejectedValue(new Error("upstream down"));

    render(<Harness />);
    await waitFor(() =>
      expect(screen.getByTestId("ids").textContent).toBe("evt_1")
    );

    await waitFor(
      () =>
        expect(screen.getByTestId("error").textContent).toBe("upstream down"),
      { timeout: 2000 }
    );
    // The row survives: a wall display should go stale, not blank.
    expect(screen.getByTestId("ids").textContent).toBe("evt_1");
  });

  it("does not poll while the document is hidden", async () => {
    render(<Harness />);
    await waitFor(() =>
      expect(screen.getByTestId("ids").textContent).toBe("evt_1")
    );

    Object.defineProperty(document, "visibilityState", {
      configurable: true,
      get: () => "hidden",
    });
    document.dispatchEvent(new Event("visibilitychange"));

    const before = mockGetRecentEvents.mock.calls.length;
    await new Promise((r) => setTimeout(r, 300));
    expect(mockGetRecentEvents.mock.calls.length).toBe(before);
  });
});

function connectivity(online: boolean) {
  Object.defineProperty(navigator, "onLine", {
    configurable: true,
    get: () => online,
  });
  window.dispatchEvent(new Event(online ? "online" : "offline"));
}

describe("offline live feed", () => {
  it("starts offline without requests, resumes once, and pauses again", async () => {
    vi.useFakeTimers();
    connectivity(false);
    const view = render(<Harness refreshMs={1000} />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });
    expect(mockGetRecentEvents).not.toHaveBeenCalled();
    await act(async () => {
      connectivity(true);
      connectivity(true);
      connectivity(true);
    });
    expect(mockGetRecentEvents).toHaveBeenCalledTimes(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(mockGetRecentEvents).toHaveBeenCalledTimes(2);
    await act(async () => {
      connectivity(false);
      await vi.advanceTimersByTimeAsync(5000);
    });
    expect(mockGetRecentEvents).toHaveBeenCalledTimes(2);
    await act(async () => {
      connectivity(true);
    });
    expect(mockGetRecentEvents).toHaveBeenCalledTimes(3);
    view.unmount();
    await act(async () => {
      connectivity(true);
      await vi.advanceTimersByTimeAsync(5000);
    });
    expect(mockGetRecentEvents).toHaveBeenCalledTimes(3);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("aborts offline work and ignores stale responses after reconnect and unmount", async () => {
    vi.useFakeTimers();
    let resolveOld!: (value: { events: ReturnType<typeof event>[] }) => void;
    mockGetRecentEvents.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveOld = resolve;
        })
    );
    const view = render(<Harness refreshMs={1000} />);
    const signal = mockGetRecentEvents.mock.calls[0][1] as AbortSignal;
    expect(mockGetLiveActivity.mock.calls[0][1]).toBe(signal);
    await act(async () => {
      connectivity(false);
    });
    expect(signal.aborted).toBe(true);
    await act(async () => {
      connectivity(true);
    });
    expect(screen.getByTestId("ids")).toHaveTextContent("evt_1");
    await act(async () => {
      resolveOld({ events: [event("stale")] });
    });
    expect(screen.getByTestId("ids")).not.toHaveTextContent("stale");
    let resolvePending!: (value: {
      events: ReturnType<typeof event>[];
    }) => void;
    mockGetRecentEvents.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolvePending = resolve;
        })
    );
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    const pendingSignal = mockGetRecentEvents.mock.calls[2][1] as AbortSignal;
    view.unmount();
    expect(pendingSignal.aborted).toBe(true);
    await act(async () => {
      resolvePending({ events: [event("late")] });
    });
    expect(vi.getTimerCount()).toBe(0);
  });

  it("waits for visibility when connectivity returns to a hidden tab", async () => {
    vi.useFakeTimers();
    connectivity(false);
    Object.defineProperty(document, "visibilityState", {
      configurable: true,
      get: () => "hidden",
    });
    render(<Harness refreshMs={1000} />);
    await act(async () => {
      connectivity(true);
      await vi.advanceTimersByTimeAsync(5000);
    });
    expect(mockGetRecentEvents).not.toHaveBeenCalled();
    await act(async () => {
      Object.defineProperty(document, "visibilityState", {
        configurable: true,
        get: () => "visible",
      });
      document.dispatchEvent(new Event("visibilitychange"));
    });
    expect(mockGetRecentEvents).toHaveBeenCalledTimes(1);
  });
});
