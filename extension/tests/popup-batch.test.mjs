import test from "node:test";
import assert from "node:assert/strict";

import { MESSAGE } from "../src/shared/messages.js";
import { __test__ as sw } from "../src/background/service-worker.js";
import {
  DEFAULT_BATCH_CONCURRENCY,
  OUTCOME,
  clearSelection,
  createBatchState,
  executeBatchAction,
  formatBatchSummary,
  formatRowOutcome,
  getFailedIds,
  getSelectedIds,
  pruneBatchState,
  runBatchTrack,
  selectAllRows,
  setRowSelected,
} from "../src/popup/batch.js";
import { formatContractIdList, initPopup } from "../src/popup/popup.js";
import {
  installFakeBrowser,
  installFetch,
  jsonResponse,
} from "./fixtures.mjs";

const ID_ALREADY = "C" + "A".repeat(55);
const ID_OK = "C" + "B".repeat(55);
const ID_FAIL = "C" + "C".repeat(55);
const ID_UNSELECTED = "C" + "D".repeat(55);
const ID_EXTRA_1 = "C" + "E".repeat(55);
const ID_EXTRA_2 = "C" + "F".repeat(55);
const ID_EXTRA_3 = "C" + "G".repeat(55);

function makeRows(entries) {
  return new Map(
    entries.map((entry) => [
      entry.contractId,
      {
        tracked: false,
        inWatchlist: false,
        ...entry,
      },
    ])
  );
}

/** Creates a deferred promise for deterministic concurrency tests. */
function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

/**
 * Minimal deterministic DOM fixture implementing only the element surface used
 * by `popup.js`, so the popup controller can be exercised under plain Node.
 */
function createFakeDocument() {
  const byId = new Map();

  class FakeElement {
    constructor(tagName, id = "") {
      this.tagName = tagName.toUpperCase();
      this.id = id;
      this.className = "";
      this.type = "";
      this.title = "";
      this.value = "";
      this.checked = false;
      this.disabled = false;
      this.hidden = false;
      this.dataset = {};
      this.attributes = new Map();
      this.children = [];
      this._textContent = "";
      this.listeners = new Map();
      if (id) byId.set(id, this);
    }

    get textContent() {
      if (this.children.length === 0) return this._textContent;
      return this.children.map((child) => child.textContent).join("");
    }

    set textContent(value) {
      this.children = [];
      this._textContent = String(value ?? "");
    }

    append(...nodes) {
      for (const node of nodes) {
        if (node) this.children.push(node);
      }
    }

    setAttribute(name, value) {
      this.attributes.set(name, String(value));
    }

    getAttribute(name) {
      return this.attributes.get(name) ?? null;
    }

    addEventListener(type, listener) {
      if (!this.listeners.has(type)) this.listeners.set(type, []);
      this.listeners.get(type).push(listener);
    }

    dispatch(type, event = {}) {
      const handlers = this.listeners.get(type) || [];
      for (const handler of handlers) {
        handler({
          target: this,
          preventDefault() {},
          ...event,
        });
      }
    }

    findAll(predicate) {
      const matches = [];
      for (const child of this.children) {
        if (predicate(child)) matches.push(child);
        matches.push(...child.findAll(predicate));
      }
      return matches;
    }
  }

  for (const [id, tag] of [
    ["connection-dot", "span"],
    ["detected-panel", "section"],
    ["detected-list", "ul"],
    ["empty-state", "p"],
    ["select-all-button", "button"],
    ["clear-selection-button", "button"],
    ["copy-all-button", "button"],
    ["track-selected-button", "button"],
    ["retry-failed-button", "button"],
    ["batch-summary", "p"],
    ["manual-form", "form"],
    ["manual-input", "input"],
    ["manual-submit", "button"],
    ["manual-hint", "p"],
    ["notice", "p"],
    ["meta", "div"],
    ["refresh-button", "button"],
    ["options-button", "button"],
  ]) {
    new FakeElement(tag, id);
  }

  return {
    getElementById(id) {
      return byId.get(id) || null;
    },
    createElement(tag) {
      return new FakeElement(tag);
    },
  };
}

test("mixed run with an already-tracked ID and a failed request leaves successful rows intact and retries only the failure", async () => {
  const rows = makeRows([
    { contractId: ID_ALREADY, tracked: true, inWatchlist: true },
    { contractId: ID_OK, tracked: true, inWatchlist: false },
    { contractId: ID_FAIL, tracked: false, inWatchlist: false },
    { contractId: ID_UNSELECTED, tracked: false, inWatchlist: false },
  ]);

  const state = createBatchState();
  setRowSelected(state, ID_ALREADY, true);
  setRowSelected(state, ID_OK, true);
  setRowSelected(state, ID_FAIL, true);
  // ID_UNSELECTED is intentionally left unselected.

  const sentMessages = [];
  let failAttempts = 0;

  const sendMessage = async (message) => {
    sentMessages.push(message);
    assert.equal(message.type, MESSAGE.track);
    if (message.contractId === ID_FAIL) {
      failAttempts += 1;
      if (failAttempts === 1) {
        return { ok: false, error: "Sorolens API error" };
      }
    }
    return {
      ok: true,
      outcome: {
        contractId: message.contractId,
        registered: true,
        inWatchlist: true,
        warnings: [],
      },
      status: {
        contractId: message.contractId,
        tracked: true,
        inWatchlist: true,
      },
    };
  };

  // Run 1: track explicitly selected subset.
  const firstRun = await executeBatchAction({
    state,
    rows,
    sendMessage,
    mode: "selected",
  });

  assert.deepEqual(firstRun.summary, {
    requested: 3,
    processed: 3,
    tracked: 1,
    alreadyTracked: 1,
    failed: 1,
    deferred: 0,
  });
  assert.deepEqual(
    sentMessages.map((m) => m.contractId),
    [ID_OK, ID_FAIL],
    "already-tracked and unselected rows must not trigger MESSAGE.track"
  );

  // Per-row outcomes and row statuses after Run 1.
  assert.equal(state.outcomes.get(ID_ALREADY).state, OUTCOME.alreadyTracked);
  assert.equal(state.outcomes.get(ID_OK).state, OUTCOME.tracked);
  assert.equal(state.outcomes.get(ID_FAIL).state, OUTCOME.failed);
  assert.equal(state.outcomes.get(ID_FAIL).error, "Sorolens API error");
  assert.equal(state.outcomes.has(ID_UNSELECTED), false);

  assert.equal(rows.get(ID_ALREADY).inWatchlist, true);
  assert.equal(rows.get(ID_OK).inWatchlist, true);
  assert.equal(rows.get(ID_FAIL).inWatchlist, false);
  assert.equal(rows.get(ID_UNSELECTED).inWatchlist, false);

  // Successful / already-tracked rows are deselected; only the failure stays retryable.
  assert.deepEqual(getSelectedIds(state, rows), [ID_FAIL]);
  assert.deepEqual(getFailedIds(state, rows), [ID_FAIL]);

  // Run 2: retry only failed selections.
  sentMessages.length = 0;
  const retryRun = await executeBatchAction({
    state,
    rows,
    sendMessage,
    mode: "retry",
  });

  assert.deepEqual(
    sentMessages.map((m) => m.contractId),
    [ID_FAIL],
    "retry must send MESSAGE.track only for the failed contract"
  );
  assert.deepEqual(retryRun.summary, {
    requested: 1,
    processed: 1,
    tracked: 1,
    alreadyTracked: 0,
    failed: 0,
    deferred: 0,
  });

  // Successful rows remain intact, failed row is now tracked, unselected row untouched.
  assert.equal(rows.get(ID_ALREADY).inWatchlist, true);
  assert.equal(rows.get(ID_OK).inWatchlist, true);
  assert.equal(rows.get(ID_FAIL).inWatchlist, true);
  assert.equal(rows.get(ID_UNSELECTED).inWatchlist, false);

  assert.equal(state.outcomes.get(ID_ALREADY).state, OUTCOME.alreadyTracked);
  assert.equal(state.outcomes.get(ID_OK).state, OUTCOME.tracked);
  assert.equal(state.outcomes.get(ID_OK).attempts, 1);
  assert.equal(state.outcomes.get(ID_FAIL).state, OUTCOME.tracked);
  assert.equal(state.outcomes.get(ID_FAIL).attempts, 2);
  assert.equal(state.outcomes.has(ID_UNSELECTED), false);

  assert.deepEqual(getSelectedIds(state, rows), []);
  assert.deepEqual(getFailedIds(state, rows), []);
});

test("bounded concurrency caps in-flight track requests and preserves row order", async () => {
  const ids = [
    ID_ALREADY,
    ID_OK,
    ID_FAIL,
    ID_UNSELECTED,
    ID_EXTRA_1,
    ID_EXTRA_2,
    ID_EXTRA_3,
  ];
  const rows = makeRows(ids.map((contractId) => ({ contractId })));

  let inFlight = 0;
  let maxInFlight = 0;
  const gates = new Map(ids.map((id) => [id, deferred()]));
  const started = [];

  const sendMessage = async ({ contractId }) => {
    started.push(contractId);
    inFlight += 1;
    maxInFlight = Math.max(maxInFlight, inFlight);
    try {
      await gates.get(contractId).promise;
      return {
        ok: true,
        outcome: { contractId, registered: true, inWatchlist: true, warnings: [] },
        status: { contractId, tracked: true, inWatchlist: true },
      };
    } finally {
      inFlight -= 1;
    }
  };

  const runPromise = runBatchTrack({
    contractIds: ids,
    rows,
    sendMessage,
    concurrency: 2,
  });

  // Only 2 requests may start immediately.
  assert.equal(started.length, 2);
  assert.equal(maxInFlight, 2);

  // Resolve out of order (second before first) and release the rest deterministically.
  gates.get(ids[1]).resolve();
  await Promise.resolve();
  await Promise.resolve();
  assert.equal(maxInFlight, 2);

  for (const id of ids) {
    gates.get(id).resolve();
  }

  const run = await runPromise;
  assert.equal(maxInFlight, 2, "peak concurrency must never exceed the configured bound");
  assert.equal(inFlight, 0);
  assert.deepEqual(
    run.results.map((item) => item.contractId),
    ids,
    "per-row results must keep the input ordering even when requests settle out of order"
  );
  assert.equal(run.summary.tracked, ids.length);
  assert.equal(DEFAULT_BATCH_CONCURRENCY, 3);
});

test("maxBatchSize bounds how many selected IDs run per pass and keeps overflow selected", async () => {
  const ids = [ID_ALREADY, ID_OK, ID_FAIL, ID_UNSELECTED, ID_EXTRA_1];
  const rows = makeRows(ids.map((contractId) => ({ contractId })));
  const state = createBatchState();
  selectAllRows(state, rows);

  const trackedOrder = [];
  const sendMessage = async ({ contractId }) => {
    trackedOrder.push(contractId);
    return {
      ok: true,
      outcome: { contractId, registered: true, inWatchlist: true, warnings: [] },
      status: { contractId, tracked: true, inWatchlist: true },
    };
  };

  const first = await executeBatchAction({
    state,
    rows,
    sendMessage,
    mode: "selected",
    maxBatchSize: 3,
    concurrency: 2,
  });

  assert.deepEqual(trackedOrder, ids.slice(0, 3));
  assert.deepEqual(first.deferredIds, ids.slice(3));
  assert.equal(first.summary.processed, 3);
  assert.equal(first.summary.deferred, 2);
  assert.deepEqual(getSelectedIds(state, rows), ids.slice(3));
  assert.equal(formatBatchSummary(first.summary), "3 tracked · 2 remaining");

  // Second pass tracks the remaining 2 without touching the first 3.
  const second = await executeBatchAction({
    state,
    rows,
    sendMessage,
    mode: "selected",
    maxBatchSize: 3,
  });
  assert.deepEqual(trackedOrder, ids);
  assert.equal(second.summary.tracked, 2);
  assert.equal(second.summary.deferred, 0);
  assert.deepEqual(getSelectedIds(state, rows), []);
});

test("watchlist warning without watchlist membership is retryable, while registration warning with watchlist membership succeeds", async () => {
  const rows = makeRows([
    { contractId: ID_OK, tracked: false, inWatchlist: false },
    { contractId: ID_FAIL, tracked: true, inWatchlist: false },
  ]);
  const state = createBatchState();
  selectAllRows(state, rows);

  let failPass = 0;
  const sendMessage = async ({ contractId }) => {
    if (contractId === ID_OK) {
      return {
        ok: true,
        outcome: {
          contractId,
          registered: false,
          inWatchlist: true,
          warnings: ["Contract is not indexed yet: missing scope"],
        },
        status: { contractId, tracked: false, inWatchlist: true },
      };
    }
    failPass += 1;
    if (failPass === 1) {
      return {
        ok: true,
        outcome: {
          contractId,
          registered: true,
          inWatchlist: false,
          warnings: ["Watchlist: API key missing, invalid or revoked"],
        },
        status: { contractId, tracked: true, inWatchlist: false },
      };
    }
    return {
      ok: true,
      outcome: { contractId, registered: true, inWatchlist: true, warnings: [] },
      status: { contractId, tracked: true, inWatchlist: true },
    };
  };

  const first = await executeBatchAction({
    state,
    rows,
    settings: { trackWatchlist: true },
    sendMessage,
    mode: "selected",
  });

  assert.equal(first.summary.tracked, 1);
  assert.equal(first.summary.failed, 1);
  assert.equal(state.outcomes.get(ID_OK).state, OUTCOME.tracked);
  assert.match(
    formatRowOutcome(state.outcomes.get(ID_OK)).text,
    /Tracked \(Contract is not indexed yet/
  );
  assert.deepEqual(getFailedIds(state, rows), [ID_FAIL]);

  const retry = await executeBatchAction({
    state,
    rows,
    settings: { trackWatchlist: true },
    sendMessage,
    mode: "retry",
  });
  assert.equal(retry.summary.tracked, 1);
  assert.equal(retry.summary.failed, 0);
  assert.deepEqual(getFailedIds(state, rows), []);
});

test("a throwing sendMessage fails only that row and lets sibling rows finish", async () => {
  const rows = makeRows([
    { contractId: ID_OK },
    { contractId: ID_FAIL },
  ]);
  const state = createBatchState();
  selectAllRows(state, rows);

  const run = await executeBatchAction({
    state,
    rows,
    sendMessage: async ({ contractId }) => {
      if (contractId === ID_FAIL) throw new Error("Service worker disconnected");
      return {
        ok: true,
        outcome: { contractId, registered: true, inWatchlist: true, warnings: [] },
        status: { contractId, tracked: true, inWatchlist: true },
      };
    },
  });

  assert.equal(run.summary.tracked, 1);
  assert.equal(run.summary.failed, 1);
  assert.equal(rows.get(ID_OK).inWatchlist, true);
  assert.equal(rows.get(ID_FAIL).inWatchlist, false);
  assert.equal(state.outcomes.get(ID_FAIL).error, "Service worker disconnected");
});

test("trackWatchlist=false treats already-indexed contracts as already tracked, and pruneBatchState clears stale entries", async () => {
  const rows = makeRows([
    { contractId: ID_ALREADY, tracked: true, inWatchlist: false },
    { contractId: ID_FAIL, tracked: false, inWatchlist: false },
  ]);
  const state = createBatchState();
  selectAllRows(state, rows);

  const called = [];
  const run = await executeBatchAction({
    state,
    rows,
    settings: { trackWatchlist: false },
    sendMessage: async ({ contractId }) => {
      called.push(contractId);
      return { ok: false, error: "Temporary outage" };
    },
  });

  assert.deepEqual(called, [ID_FAIL]);
  assert.equal(run.summary.alreadyTracked, 1);
  assert.equal(run.summary.failed, 1);

  // Simulate refresh where ID_ALREADY disappeared and ID_FAIL is now indexed.
  rows.delete(ID_ALREADY);
  rows.set(ID_FAIL, { contractId: ID_FAIL, tracked: true, inWatchlist: false });
  pruneBatchState(state, rows, { trackWatchlist: false });

  assert.equal(state.outcomes.has(ID_ALREADY), false);
  assert.equal(state.outcomes.get(ID_FAIL).state, OUTCOME.alreadyTracked);
  assert.deepEqual(getFailedIds(state, rows), []);
  clearSelection(state);
  assert.deepEqual(getSelectedIds(state, rows), []);
});

test("end-to-end popup UI + service worker mixed run leaves successful rows intact and retries only the failure", async () => {
  const browser = installFakeBrowser();
  const watched = new Set([ID_ALREADY]);
  const indexed = new Set([ID_ALREADY, ID_OK]);
  let failTrackCalls = 0;

  const fetchStub = installFetch((request) => {
    const { method, url, body } = request;
    const contractMatch = url.pathname.match(/^\/api\/v1\/contracts\/(C[A-Z2-7]{55})$/);
    if (method === "GET" && contractMatch) {
      const id = contractMatch[1];
      if (id === ID_FAIL && failTrackCalls === 1 && !indexed.has(id)) {
        return jsonResponse(503, { error: "upstream unavailable" });
      }
      if (indexed.has(id)) {
        return jsonResponse(200, { id, network: "mainnet", status: "active" });
      }
      return jsonResponse(404, { error: "not found" });
    }

    if (method === "POST" && url.pathname === "/api/v1/contracts") {
      const id = body.id;
      if (id === ID_FAIL && failTrackCalls === 1) {
        return jsonResponse(503, { error: "upstream unavailable" });
      }
      indexed.add(id);
      return jsonResponse(201, { id, network: body.network, status: "active" });
    }

    const statusMatch = url.pathname.match(
      /^\/api\/v1\/watchlist\/(C[A-Z2-7]{55})\/status$/
    );
    if (method === "GET" && statusMatch) {
      return jsonResponse(200, { in_watchlist: watched.has(statusMatch[1]) });
    }

    if (method === "POST" && url.pathname === "/api/v1/watchlist") {
      const id = body.contract_id;
      if (id === ID_FAIL) {
        failTrackCalls += 1;
        if (failTrackCalls === 1) {
          return jsonResponse(503, { error: "watchlist temporarily unavailable" });
        }
      }
      watched.add(id);
      return jsonResponse(201, { in_watchlist: true });
    }

    return jsonResponse(500, { error: `unhandled ${method} ${url.pathname}` });
  });

  try {
    const doc = createFakeDocument();
    const runtimeMessages = [];
    const sendRuntimeMessage = async (message) => {
      runtimeMessages.push(message);
      return sw.handleMessage(message, {});
    };

    const popup = initPopup(doc, {
      getActiveTab: async () => ({ id: 42 }),
      sendTabMessage: async () => ({
        contractIds: [ID_ALREADY, ID_OK, ID_FAIL, ID_UNSELECTED],
      }),
      sendRuntimeMessage,
      openOptionsPage: async () => undefined,
      concurrency: 2,
    });

    await popup.ready;

    // Explicit selection: nothing is checked initially.
    const list = doc.getElementById("detected-list");
    const rowById = (id) =>
      list.children.find((li) => li.dataset.contractId === id);

    assert.equal(list.children.length, 4);
    assert.equal(doc.getElementById("track-selected-button").disabled, true);
    assert.equal(doc.getElementById("retry-failed-button").hidden, true);

    // Explicitly select 3 of the 4 contracts (already tracked, new ok, new fail).
    for (const id of [ID_ALREADY, ID_OK, ID_FAIL]) {
      const checkbox = rowById(id).findAll((n) => n.tagName === "INPUT")[0];
      assert.equal(checkbox.checked, false);
      checkbox.checked = true;
      checkbox.dispatch("change");
    }

    assert.equal(doc.getElementById("track-selected-button").disabled, false);
    assert.equal(
      doc.getElementById("track-selected-button").textContent,
      "Track selected (3)"
    );

    // Run 1: track selected subset.
    const firstRun = await popup.runBatch("selected");
    assert.equal(firstRun.summary.alreadyTracked, 1);
    assert.equal(firstRun.summary.tracked, 1);
    assert.equal(firstRun.summary.failed, 1);

    // Only MESSAGE.track was used for the two non-tracked selected contracts.
    const trackCallsRun1 = runtimeMessages
      .filter((m) => m.type === MESSAGE.track)
      .map((m) => m.contractId);
    assert.deepEqual(trackCallsRun1, [ID_OK, ID_FAIL]);

    // Verify per-row DOM outcomes.
    const outcomeText = (id) => {
      const node = rowById(id).findAll((n) => n.className === "row-outcome")[0];
      return node ? { state: node.dataset.outcome, text: node.textContent } : null;
    };
    assert.deepEqual(outcomeText(ID_ALREADY), {
      state: OUTCOME.alreadyTracked,
      text: "Already tracked",
    });
    assert.deepEqual(outcomeText(ID_OK), {
      state: OUTCOME.tracked,
      text: "Tracked",
    });
    assert.equal(outcomeText(ID_FAIL).state, OUTCOME.failed);
    assert.match(outcomeText(ID_FAIL).text, /Failed:/);
    assert.equal(outcomeText(ID_UNSELECTED), null);

    assert.equal(doc.getElementById("retry-failed-button").hidden, false);
    assert.equal(
      doc.getElementById("retry-failed-button").textContent,
      "Retry failed (1)"
    );
    assert.equal(
      doc.getElementById("batch-summary").textContent,
      "1 tracked · 1 already tracked · 1 failed"
    );

    // Snapshot POST /api/v1/watchlist counts before retry.
    const watchlistPostsBeforeRetry = fetchStub.calls.filter(
      (c) => c.method === "POST" && c.url.pathname === "/api/v1/watchlist"
    );
    assert.deepEqual(
      watchlistPostsBeforeRetry.map((c) => c.body.contract_id),
      [ID_OK, ID_FAIL]
    );

    // Run 2: retry ONLY failed selections.
    const retryRun = await popup.runBatch("retry");
    assert.equal(retryRun.summary.tracked, 1);
    assert.equal(retryRun.summary.failed, 0);

    const trackCallsAll = runtimeMessages
      .filter((m) => m.type === MESSAGE.track)
      .map((m) => m.contractId);
    assert.deepEqual(
      trackCallsAll,
      [ID_OK, ID_FAIL, ID_FAIL],
      "retry must only call MESSAGE.track for the failed contract"
    );

    const watchlistPostsAfterRetry = fetchStub.calls.filter(
      (c) => c.method === "POST" && c.url.pathname === "/api/v1/watchlist"
    );
    assert.deepEqual(
      watchlistPostsAfterRetry.map((c) => c.body.contract_id),
      [ID_OK, ID_FAIL, ID_FAIL]
    );

    // Successful rows stay intact; failed row is now tracked; unselected untouched.
    assert.deepEqual(outcomeText(ID_ALREADY), {
      state: OUTCOME.alreadyTracked,
      text: "Already tracked",
    });
    assert.deepEqual(outcomeText(ID_OK), {
      state: OUTCOME.tracked,
      text: "Tracked",
    });
    assert.deepEqual(outcomeText(ID_FAIL), {
      state: OUTCOME.tracked,
      text: "Tracked",
    });
    assert.equal(outcomeText(ID_UNSELECTED), null);
    assert.equal(watched.has(ID_ALREADY), true);
    assert.equal(watched.has(ID_OK), true);
    assert.equal(watched.has(ID_FAIL), true);
    assert.equal(watched.has(ID_UNSELECTED), false);
    assert.equal(doc.getElementById("retry-failed-button").hidden, true);
    assert.equal(doc.getElementById("track-selected-button").disabled, true);
  } finally {
    fetchStub.restore();
    browser.restore();
  }
});

/**
 * Boots the popup with a stubbed runtime that reports `detectedIds` on the
 * active tab and an untracked status for each, plus an injected clipboard.
 */
async function bootCopyPopup(detectedIds, writeClipboard) {
  const doc = createFakeDocument();
  const popup = initPopup(doc, {
    getActiveTab: async () => ({ id: 7 }),
    sendTabMessage: async () => ({ contractIds: detectedIds }),
    sendRuntimeMessage: async (message) => {
      if (message.type === MESSAGE.getSettings) {
        return { ok: true, settings: null };
      }
      if (message.type === MESSAGE.statusBatch) {
        return {
          ok: true,
          statuses: message.contractIds.map((contractId) => ({
            contractId,
            tracked: false,
            inWatchlist: false,
          })),
        };
      }
      return { ok: true };
    },
    openOptionsPage: async () => undefined,
    writeClipboard,
  });
  await popup.ready;
  return { doc, popup };
}

test("formatContractIdList keeps unique full IDs in displayed order", () => {
  assert.equal(
    formatContractIdList([ID_OK, ID_FAIL, ID_OK, ` ${ID_FAIL.toLowerCase()} `, ID_ALREADY]),
    `${ID_OK}\n${ID_FAIL}\n${ID_ALREADY}`
  );
  assert.equal(formatContractIdList([]), "");
  assert.equal(formatContractIdList(["not-an-id"]), "");
});

test("copy all writes repeated detected IDs once as a newline-separated list", async () => {
  const writes = [];
  const { doc, popup } = await bootCopyPopup(
    [ID_FAIL, ID_OK, ID_FAIL, ID_ALREADY, ID_OK],
    async (text) => {
      writes.push(text);
    }
  );

  const button = doc.getElementById("copy-all-button");
  assert.equal(button.disabled, false);

  button.dispatch("click");
  await new Promise((resolve) => setImmediate(resolve));

  assert.deepEqual(writes, [`${ID_FAIL}\n${ID_OK}\n${ID_ALREADY}`]);
  const notice = doc.getElementById("notice");
  assert.equal(notice.hidden, false);
  assert.equal(notice.dataset.tone, "info");
  assert.equal(notice.textContent, "Copied 3 contract IDs.");
  assert.equal(await popup.copyAll(), true);
});

test("copy all reports failure when the clipboard write is rejected", async () => {
  const { doc, popup } = await bootCopyPopup([ID_OK], async () => {
    throw new Error("Document is not focused");
  });

  assert.equal(await popup.copyAll(), false);
  const notice = doc.getElementById("notice");
  assert.equal(notice.hidden, false);
  assert.equal(notice.dataset.tone, "error");
  assert.equal(notice.textContent, "Could not copy contract IDs to the clipboard.");
});

test("copy all is disabled and writes nothing when no IDs are detected", async () => {
  const writes = [];
  const { doc, popup } = await bootCopyPopup([], async (text) => {
    writes.push(text);
  });

  assert.equal(doc.getElementById("copy-all-button").disabled, true);
  assert.equal(await popup.copyAll(), false);
  assert.deepEqual(writes, []);
});
