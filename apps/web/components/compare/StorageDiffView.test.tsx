import React from "react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import {
  cleanup,
  render,
  screen,
  fireEvent,
  waitFor,
} from "@testing-library/react";
import { StorageDiffView } from "./StorageDiffView";
import {
  formatStorageValue,
  validateLedgerRange,
} from "../../hooks/useStorageDiff";

// jsdom has no layout, so render every virtual row.
vi.mock("@tanstack/react-virtual", () => ({
  useVirtualizer: ({ count }: { count: number }) => ({
    getTotalSize: () => count * 72,
    getVirtualItems: () =>
      Array.from({ length: count }, (_, index) => ({
        index,
        key: index,
        size: 72,
        start: index * 72,
      })),
  }),
}));

const CONTRACT = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAD2KM";

const mockDiffData = {
  contract_id: CONTRACT,
  from_ledger: 10,
  to_ledger: 20,
  truncated: false,
  created: [
    {
      key: "created_key",
      durability: "persistent" as const,
      live_until_ledger: 500,
      value: "AAAAAwAAACo=",
      value_decoded: 42,
    },
  ],
  changed: [
    {
      key: "changed_key",
      durability: "temporary" as const,
      old_value_decoded: { type: "u32", value: 10, human: "10" },
      new_value_decoded: { type: "u32", value: 20, human: "20" },
      old_live_until: 100,
      new_live_until: 200,
    },
  ],
  removed: [{ key: "removed_key", durability: "instance" as const }],
  expired: [
    {
      key: "expired_key",
      durability: "temporary" as const,
      live_until_ledger: 15,
    },
  ],
};

const globalFetchMock = vi.fn();

function okResponse(body: unknown) {
  return { ok: true, status: 200, json: async () => body };
}

describe("StorageDiffView", () => {
  beforeEach(() => {
    globalFetchMock.mockReset();
    vi.stubGlobal("fetch", globalFetchMock);
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("renders loading state initially", () => {
    globalFetchMock.mockReturnValueOnce(new Promise(() => {}));
    render(
      <StorageDiffView contractId={CONTRACT} initialFrom={10} initialTo={20} />
    );
    expect(screen.getByText(/Loading storage diff/i)).toBeDefined();
  });

  it("renders created, changed, removed and expired groups with values and TTLs", async () => {
    globalFetchMock.mockResolvedValueOnce(okResponse(mockDiffData));
    render(
      <StorageDiffView contractId={CONTRACT} initialFrom={10} initialTo={20} />
    );

    await waitFor(() => {
      expect(screen.getByText("created_key")).toBeDefined();
    });
    expect(screen.getByText("changed_key")).toBeDefined();
    expect(screen.getByText("removed_key")).toBeDefined();
    expect(screen.getByText("expired_key")).toBeDefined();
    expect(screen.getByText("Value: 42")).toBeDefined();
    expect(screen.getByText("Old: 10")).toBeDefined();
    expect(screen.getByText("New: 20")).toBeDefined();
    expect(screen.getByText("TTL: 100 → 200")).toBeDefined();
    expect(screen.getByText("Created (1)")).toBeDefined();

    const url = String(globalFetchMock.mock.calls[0][0]);
    expect(url).toContain(`/api/v1/contracts/${CONTRACT}/storage/diff?`);
    expect(url).toContain("from=10");
    expect(url).toContain("to=20");
  });

  it("switches groups with the tabs", async () => {
    globalFetchMock.mockResolvedValueOnce(okResponse(mockDiffData));
    render(
      <StorageDiffView contractId={CONTRACT} initialFrom={10} initialTo={20} />
    );
    await waitFor(() => {
      expect(screen.getByText("created_key")).toBeDefined();
    });
    fireEvent.click(screen.getByText("Expired (1)"));
    expect(screen.queryByText("created_key")).toBeNull();
    expect(screen.getByText("expired_key")).toBeDefined();
  });

  it("handles the empty state", async () => {
    globalFetchMock.mockResolvedValueOnce(
      okResponse({
        ...mockDiffData,
        created: [],
        changed: [],
        removed: [],
        expired: [],
      })
    );
    render(
      <StorageDiffView contractId={CONTRACT} initialFrom={10} initialTo={20} />
    );
    await waitFor(() => {
      expect(screen.getByText(/No storage entry changes found/i)).toBeDefined();
    });
  });

  it("shows the API error message", async () => {
    globalFetchMock.mockResolvedValueOnce({
      ok: false,
      status: 422,
      json: async () => ({
        error: { code: "INVALID_INPUT", message: "from must be <= to" },
      }),
    });
    render(
      <StorageDiffView contractId={CONTRACT} initialFrom={10} initialTo={20} />
    );
    await waitFor(() => {
      expect(screen.getByText("from must be <= to")).toBeDefined();
    });
  });

  it("falls back to the HTTP status when the error body is not JSON", async () => {
    globalFetchMock.mockResolvedValueOnce({
      ok: false,
      status: 500,
      json: async () => {
        throw new Error("not json");
      },
    });
    render(
      <StorageDiffView contractId={CONTRACT} initialFrom={10} initialTo={20} />
    );
    await waitFor(() => {
      expect(
        screen.getByText("Failed to fetch storage diff (HTTP 500)")
      ).toBeDefined();
    });
  });

  it("shows the truncation notice", async () => {
    globalFetchMock.mockResolvedValueOnce(
      okResponse({ ...mockDiffData, truncated: true })
    );
    render(
      <StorageDiffView contractId={CONTRACT} initialFrom={10} initialTo={20} />
    );
    await waitFor(() => {
      expect(screen.getByText(/This diff was truncated/i)).toBeDefined();
    });
  });

  it("refetches with prefix and durability filters and updates the deep link", async () => {
    globalFetchMock.mockResolvedValue(okResponse(mockDiffData));
    render(
      <StorageDiffView contractId={CONTRACT} initialFrom={10} initialTo={20} />
    );
    await waitFor(() => {
      expect(screen.getByText("created_key")).toBeDefined();
    });

    fireEvent.change(screen.getByLabelText("Key prefix"), {
      target: { value: "created" },
    });
    fireEvent.change(screen.getByLabelText("Durability"), {
      target: { value: "persistent" },
    });

    await waitFor(() => {
      const last = String(globalFetchMock.mock.calls.at(-1)?.[0]);
      expect(last).toContain("prefix=created");
      expect(last).toContain("durability=persistent");
    });
    expect(window.location.search).toContain("from=10");
    expect(window.location.search).toContain("to=20");
    expect(window.location.search).toContain("prefix=created");
  });

  it("does not call the API for an inverted ledger range", async () => {
    render(
      <StorageDiffView contractId={CONTRACT} initialFrom={30} initialTo={20} />
    );
    await waitFor(() => {
      expect(
        screen.getByText("The from ledger must not be after the to ledger.")
      ).toBeDefined();
    });
    expect(globalFetchMock).not.toHaveBeenCalled();
  });
});

describe("storage diff helpers", () => {
  it("formats decoded values", () => {
    expect(formatStorageValue({ human: "7 XLM" }, "raw")).toBe("7 XLM");
    expect(formatStorageValue(5)).toBe("5");
    expect(formatStorageValue("text")).toBe("text");
    expect(formatStorageValue({ a: 1 })).toBe('{"a":1}');
    expect(formatStorageValue(undefined, "AAAA")).toBe("AAAA");
    expect(formatStorageValue(null)).toBe("");
  });

  it("validates ledger ranges", () => {
    expect(validateLedgerRange(1, 2)).toBeNull();
    expect(validateLedgerRange(2, 2)).toBeNull();
    expect(validateLedgerRange(3, 2)).not.toBeNull();
    expect(validateLedgerRange(0, 2)).not.toBeNull();
    expect(validateLedgerRange(1.5, 2)).not.toBeNull();
  });
});
