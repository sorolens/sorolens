/**
 * alertQueue.test.ts — unit tests for the IndexedDB-backed offline alert queue
 *
 * Uses fake-indexeddb (installed via vitest.setup.ts) which provides a real
 * IDB implementation in the jsdom environment.  Between tests, we close the
 * open database connection and delete the named database so each test starts
 * with an empty store.
 */

import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import {
  enqueueAlert,
  getPendingAlerts,
  getPendingCount,
  dismissAlert,
  dismissAll,
  deleteAlert,
  purgeDismissed,
  _closeForTests,
} from "@/lib/alertQueue";

// Close and reset the IDB connection before every test so data does not bleed.
// fake-indexeddb persists in-memory across tests within the same file, so we
// need to explicitly close the previous connection before deleting the DB.
beforeEach(async () => {
  await _closeForTests();
  // Delete the named DB so the next openDB() starts fresh
  await new Promise<void>((resolve) => {
    const req = indexedDB.deleteDatabase("sorolens-pwa");
    req.onsuccess = () => resolve();
    req.onerror = () => resolve();
    req.onblocked = () => resolve();
  });
});

afterEach(async () => {
  await _closeForTests();
});

describe("alertQueue — enqueueAlert / getPendingAlerts", () => {
  it("enqueues an alert and returns it from getPendingAlerts", async () => {
    await enqueueAlert({
      id: "test-1",
      contractId: "CABC123",
      severity: "Critical",
      message: "Storage entry expiring in 2 ledgers",
      timestamp: new Date().toISOString(),
    });

    const pending = await getPendingAlerts();
    expect(pending).toHaveLength(1);
    expect(pending[0].id).toBe("test-1");
    expect(pending[0].dismissed).toBe(false);
    expect(pending[0].enqueuedAt).toBeTruthy();
  });

  it("no-ops on duplicate IDs (first write wins)", async () => {
    await enqueueAlert({
      id: "dup-id",
      contractId: "CXYZ",
      severity: "Info",
      message: "First",
      timestamp: new Date().toISOString(),
    });
    await enqueueAlert({
      id: "dup-id",
      contractId: "CXYZ",
      severity: "Warning",
      message: "Second — should be ignored",
      timestamp: new Date().toISOString(),
    });

    const pending = await getPendingAlerts();
    const ours = pending.filter((a) => a.id === "dup-id");
    expect(ours).toHaveLength(1);
    expect(ours[0].severity).toBe("Info"); // first write wins
  });
});

describe("alertQueue — dismissAlert / dismissAll", () => {
  it("marks a single alert as dismissed and removes it from getPendingAlerts", async () => {
    await enqueueAlert({
      id: "dismiss-me",
      contractId: "CABC",
      severity: "Warning",
      message: "Will be dismissed",
      timestamp: new Date().toISOString(),
    });
    await dismissAlert("dismiss-me");

    const pending = await getPendingAlerts();
    expect(pending.find((a) => a.id === "dismiss-me")).toBeUndefined();
  });

  it("dismissAll removes all pending alerts from the visible queue", async () => {
    for (let i = 0; i < 3; i++) {
      await enqueueAlert({
        id: `all-${i}`,
        contractId: "CABC",
        severity: "Critical",
        message: `Alert ${i}`,
        timestamp: new Date().toISOString(),
      });
    }

    await dismissAll();
    expect(await getPendingAlerts()).toHaveLength(0);
  });
});

describe("alertQueue — deleteAlert / purgeDismissed", () => {
  it("deleteAlert permanently removes from IDB", async () => {
    await enqueueAlert({
      id: "delete-me",
      contractId: "C1",
      severity: "Info",
      message: "Delete me",
      timestamp: new Date().toISOString(),
    });
    await deleteAlert("delete-me");

    const pending = await getPendingAlerts();
    expect(pending.find((a) => a.id === "delete-me")).toBeUndefined();
  });

  it("purgeDismissed cleans up only dismissed entries", async () => {
    await enqueueAlert({
      id: "keep",
      contractId: "C1",
      severity: "Info",
      message: "Keep me",
      timestamp: new Date().toISOString(),
    });
    await enqueueAlert({
      id: "purge",
      contractId: "C2",
      severity: "Warning",
      message: "Purge me after dismiss",
      timestamp: new Date().toISOString(),
    });
    await dismissAlert("purge");
    await purgeDismissed();

    const pending = await getPendingAlerts();
    expect(pending.find((a) => a.id === "keep")).toBeDefined();
    expect(pending.find((a) => a.id === "purge")).toBeUndefined();
  });
});

describe("alertQueue — getPendingCount", () => {
  it("returns the count of non-dismissed alerts", async () => {
    await enqueueAlert({
      id: "c1",
      contractId: "C",
      severity: "Info",
      message: "a",
      timestamp: new Date().toISOString(),
    });
    await enqueueAlert({
      id: "c2",
      contractId: "C",
      severity: "Critical",
      message: "b",
      timestamp: new Date().toISOString(),
    });
    await dismissAlert("c1");

    expect(await getPendingCount()).toBe(1);
  });
});

describe("alertQueue — persistence across browser sessions", () => {
  it("keeps pending alerts visible and dismissed alerts hidden across close and reopen", async () => {
    expect(await getPendingCount()).toBe(0);

    const pendingTimestamp = "2026-09-01T10:00:00.000Z";
    const dismissedTimestamp = "2026-09-01T10:05:00.000Z";

    await enqueueAlert({
      id: "session-pending",
      contractId: "CPERSIST1",
      severity: "Critical",
      message: "Entry approaching archival",
      timestamp: pendingTimestamp,
    });
    await enqueueAlert({
      id: "session-dismissed",
      contractId: "CPERSIST2",
      severity: "Warning",
      message: "Transient RPC latency",
      timestamp: dismissedTimestamp,
    });

    const beforeClose = await getPendingAlerts();
    const originalPending = beforeClose.find((a) => a.id === "session-pending");
    expect(originalPending).toBeDefined();

    await dismissAlert("session-dismissed");
    expect(await getPendingCount()).toBe(1);

    // Simulate browser session closing and reopening against the same IDB store.
    await _closeForTests();

    const afterReopen = await getPendingAlerts();
    expect(afterReopen).toHaveLength(1);
    expect(afterReopen[0]).toMatchObject({
      id: "session-pending",
      contractId: "CPERSIST1",
      severity: "Critical",
      message: "Entry approaching archival",
      timestamp: pendingTimestamp,
      enqueuedAt: originalPending!.enqueuedAt,
      dismissed: false,
    });
    expect(
      afterReopen.find((a) => a.id === "session-dismissed")
    ).toBeUndefined();
    expect(await getPendingCount()).toBe(1);

    // Re-delivering both IDs in the new session must neither resurrect the
    // dismissed item nor duplicate the pending item.
    await enqueueAlert({
      id: "session-pending",
      contractId: "CPERSIST1",
      severity: "Info",
      message: "Duplicate pending payload",
      timestamp: "2026-09-01T11:00:00.000Z",
    });
    await enqueueAlert({
      id: "session-dismissed",
      contractId: "CPERSIST2",
      severity: "Critical",
      message: "Duplicate dismissed payload",
      timestamp: "2026-09-01T11:01:00.000Z",
    });

    await _closeForTests();

    const afterSecondReopen = await getPendingAlerts();
    expect(afterSecondReopen).toHaveLength(1);
    expect(afterSecondReopen[0].id).toBe("session-pending");
    expect(afterSecondReopen[0].severity).toBe("Critical");
    expect(await getPendingCount()).toBe(1);
  });

  it("simulates two clients acting on one ID and preserves the final visible count across reopen", async () => {
    vi.resetModules();
    const clientA = await import("@/lib/alertQueue");
    vi.resetModules();
    const clientB = await import("@/lib/alertQueue");

    try {
      expect(await clientA.getPendingCount()).toBe(0);
      expect(await clientB.getPendingCount()).toBe(0);

      // Two clients concurrently write the same alert ID plus one distinct alert.
      await Promise.all([
        clientA.enqueueAlert({
          id: "shared-id",
          contractId: "CSHARED",
          severity: "Critical",
          message: "From client A",
          timestamp: "2026-09-01T12:00:00.000Z",
        }),
        clientB.enqueueAlert({
          id: "shared-id",
          contractId: "CSHARED",
          severity: "Warning",
          message: "From client B",
          timestamp: "2026-09-01T12:00:01.000Z",
        }),
        clientA.enqueueAlert({
          id: "surviving-id",
          contractId: "CSURVIVE",
          severity: "Info",
          message: "Still pending after shared ID is dismissed",
          timestamp: "2026-09-01T12:00:02.000Z",
        }),
      ]);

      // Duplicate writes on "shared-id" must never inflate the visible count.
      expect(await clientA.getPendingCount()).toBe(2);
      expect(await clientB.getPendingCount()).toBe(2);
      const sharedMatches = (await clientA.getPendingAlerts()).filter(
        (a) => a.id === "shared-id"
      );
      expect(sharedMatches).toHaveLength(1);

      // Client B dismisses the shared ID while Client A retries writing it.
      await clientB.dismissAlert("shared-id");
      await clientA.enqueueAlert({
        id: "shared-id",
        contractId: "CSHARED",
        severity: "Critical",
        message: "Late duplicate after dismiss",
        timestamp: "2026-09-01T12:01:00.000Z",
      });

      expect(await clientA.getPendingCount()).toBe(1);
      expect(await clientB.getPendingCount()).toBe(1);
    } finally {
      await clientA._closeForTests();
      await clientB._closeForTests();
    }

    // Reopen in a fresh session and verify final visible count and contents.
    const visible = await getPendingAlerts();
    expect(await getPendingCount()).toBe(1);
    expect(visible.map((a) => a.id)).toEqual(["surviving-id"]);
  });

  it("starts each test from a fresh database", async () => {
    expect(await getPendingAlerts()).toEqual([]);
    expect(await getPendingCount()).toBe(0);
  });
});
