// Popup: shows the tracking status of the contracts on the active tab, lets
// the user explicitly select a subset to track with per-row outcomes (retrying
// only failed selections), and offers a manual paste box for anywhere else.

import {
  normalizeContractId,
  shortenContractId,
} from "../shared/contract-id.js";
import {
  getActiveTab as defaultGetActiveTab,
  openOptionsPage as defaultOpenOptionsPage,
  sendRuntimeMessage as defaultSendRuntimeMessage,
  sendTabMessage as defaultSendTabMessage,
} from "../shared/browser.js";
import { MESSAGE, maskApiKey } from "../shared/messages.js";
import {
  DEFAULT_BATCH_CONCURRENCY,
  DEFAULT_MAX_BATCH_SIZE,
  OUTCOME,
  clearSelection,
  createBatchState,
  executeBatchAction,
  formatBatchSummary,
  formatRowOutcome,
  getFailedIds,
  getSelectedIds,
  pruneBatchState,
  selectAllRows,
  setRowSelected,
} from "./batch.js";

/**
 * Builds the clipboard text for "Copy all": unique, full contract IDs in the
 * order they are displayed, one per line. Returns "" when there is nothing.
 * @param {Iterable<string>} contractIds
 * @returns {string}
 */
export function formatContractIdList(contractIds) {
  const seen = new Set();
  const lines = [];
  for (const raw of contractIds || []) {
    const id = normalizeContractId(raw);
    if (!id || seen.has(id)) continue;
    seen.add(id);
    lines.push(id);
  }
  return lines.join("\n");
}

/** Default clipboard writer; rejects when the clipboard API is unavailable. */
async function defaultWriteClipboard(text) {
  if (
    typeof navigator === "undefined" ||
    !navigator.clipboard ||
    typeof navigator.clipboard.writeText !== "function"
  ) {
    throw new Error("Clipboard unavailable");
  }
  await navigator.clipboard.writeText(text);
}

/**
 * Wires the popup UI to background messages. Exported so unit tests can drive
 * the popup controller deterministically without requiring a live browser.
 *
 * @param {Document} doc
 * @param {object} [deps]
 */
export function initPopup(doc = document, deps = {}) {
  const getActiveTab = deps.getActiveTab || defaultGetActiveTab;
  const openOptionsPage = deps.openOptionsPage || defaultOpenOptionsPage;
  const sendRuntimeMessage =
    deps.sendRuntimeMessage || defaultSendRuntimeMessage;
  const sendTabMessage = deps.sendTabMessage || defaultSendTabMessage;
  const writeClipboard = deps.writeClipboard || defaultWriteClipboard;
  const concurrency = deps.concurrency || DEFAULT_BATCH_CONCURRENCY;
  const maxBatchSize = deps.maxBatchSize || DEFAULT_MAX_BATCH_SIZE;

  const el = {
    connectionDot: doc.getElementById("connection-dot"),
    detectedPanel: doc.getElementById("detected-panel"),
    detectedList: doc.getElementById("detected-list"),
    emptyState: doc.getElementById("empty-state"),
    selectAllButton: doc.getElementById("select-all-button"),
    clearSelectionButton: doc.getElementById("clear-selection-button"),
    copyAllButton: doc.getElementById("copy-all-button"),
    trackSelectedButton: doc.getElementById("track-selected-button"),
    retryFailedButton: doc.getElementById("retry-failed-button"),
    batchSummary: doc.getElementById("batch-summary"),
    manualForm: doc.getElementById("manual-form"),
    manualInput: doc.getElementById("manual-input"),
    manualSubmit: doc.getElementById("manual-submit"),
    manualHint: doc.getElementById("manual-hint"),
    notice: doc.getElementById("notice"),
    meta: doc.getElementById("meta"),
    refreshButton: doc.getElementById("refresh-button"),
    optionsButton: doc.getElementById("options-button"),
  };

  /** @type {import("../shared/storage.js").SorolensSettings | null} */
  let settings = null;
  /** contractId -> TrackingStatus */
  let rows = new Map();
  const batchState = createBatchState();
  let busy = false;
  /** @type {"selected" | "retry" | null} */
  let activeBatchMode = null;

  /** Shows a message under the panels; `tone="info"` for non-errors. */
  function setNotice(message, tone = "error") {
    if (!message) {
      el.notice.hidden = true;
      el.notice.textContent = "";
      return;
    }
    el.notice.hidden = false;
    el.notice.textContent = message;
    el.notice.dataset.tone = tone;
  }

  function setConnection(state) {
    el.connectionDot.dataset.state = state;
    if (state === "ok") {
      el.connectionDot.title = "Connected to the Sorolens API";
    } else if (state === "error") {
      el.connectionDot.title = "Sorolens API unreachable";
    } else {
      el.connectionDot.title = "Checking API connection…";
    }
  }

  /** Renders the meta line: API host, network and whether a key is stored. */
  function renderMeta() {
    if (!settings) {
      el.meta.textContent = "";
      return;
    }
    const host = settings.apiBaseUrl.replace(/^https?:\/\//, "");
    const key = settings.apiKey
      ? `key ${maskApiKey(settings.apiKey)}`
      : "no API key";
    el.meta.textContent = `${host} · ${settings.network} · ${key}`;
  }

  /** Updates selection buttons, batch action buttons and summary without rebuilding rows. */
  function renderBatchControls() {
    const totalCount = rows.size;
    const selectedCount = getSelectedIds(batchState, rows).length;
    const failedCount = getFailedIds(batchState, rows).length;

    if (el.selectAllButton) {
      el.selectAllButton.disabled =
        busy || totalCount === 0 || selectedCount === totalCount;
    }
    if (el.copyAllButton) {
      el.copyAllButton.disabled = totalCount === 0;
    }
    if (el.clearSelectionButton) {
      el.clearSelectionButton.hidden = selectedCount === 0;
      el.clearSelectionButton.disabled = busy;
    }
    if (el.trackSelectedButton) {
      el.trackSelectedButton.disabled = busy || selectedCount === 0;
      if (busy && activeBatchMode === "selected") {
        el.trackSelectedButton.textContent = "Tracking…";
      } else if (selectedCount > 0) {
        el.trackSelectedButton.textContent = `Track selected (${selectedCount})`;
      } else {
        el.trackSelectedButton.textContent = "Track selected";
      }
    }
    if (el.retryFailedButton) {
      el.retryFailedButton.hidden = failedCount === 0;
      el.retryFailedButton.disabled = busy;
      el.retryFailedButton.textContent =
        busy && activeBatchMode === "retry"
          ? "Retrying…"
          : `Retry failed (${failedCount})`;
    }
    if (el.batchSummary) {
      const summaryText = formatBatchSummary(batchState.lastSummary);
      el.batchSummary.hidden = !summaryText;
      el.batchSummary.textContent = summaryText;
      el.batchSummary.dataset.tone = failedCount > 0 ? "error" : "ok";
    }
    if (el.refreshButton) el.refreshButton.disabled = busy;
    if (el.manualSubmit) el.manualSubmit.disabled = busy;
  }

  /** @param {import("../shared/api.js").TrackingStatus} status */
  function rowBadge(status) {
    const badge = doc.createElement("span");
    badge.className = "badge";
    if (status.error) {
      badge.dataset.state = "error";
      badge.textContent = "Error";
      badge.title = status.error;
    } else if (status.inWatchlist) {
      badge.dataset.state = "watched";
      badge.textContent = "Tracked";
    } else if (status.tracked) {
      badge.dataset.state = "indexed";
      badge.textContent = "Indexed";
      badge.title = "Indexed on Sorolens, not on your watchlist";
    } else {
      badge.textContent = "New";
    }
    return badge;
  }

  /**
   * @param {string} contractId
   * @param {import("../shared/api.js").TrackingStatus} status
   */
  function rowElement(contractId, status) {
    const row = doc.createElement("li");
    row.className = "row";
    row.dataset.contractId = contractId;

    const main = doc.createElement("div");
    main.className = "row-main";

    const checkbox = doc.createElement("input");
    checkbox.type = "checkbox";
    checkbox.className = "row-select";
    checkbox.checked = batchState.selected.has(contractId);
    checkbox.disabled = busy;
    checkbox.setAttribute(
      "aria-label",
      `Select ${shortenContractId(contractId)}`
    );
    checkbox.addEventListener("change", () => {
      setRowSelected(batchState, contractId, Boolean(checkbox.checked));
      renderBatchControls();
    });

    const code = doc.createElement("code");
    code.textContent = shortenContractId(contractId);
    code.title = contractId;

    const action = doc.createElement("button");
    action.type = "button";
    action.className = "button link";
    const watched = Boolean(status && status.inWatchlist);
    action.textContent = watched ? "Remove" : "Track";
    action.disabled = busy;
    action.addEventListener("click", () => {
      void (watched ? untrack(contractId) : track(contractId));
    });

    main.append(checkbox, code, rowBadge(status), action);
    row.append(main);

    const outcome = batchState.outcomes.get(contractId);
    const formatted = formatRowOutcome(outcome);
    if (outcome && formatted) {
      const detail = doc.createElement("p");
      detail.className = "row-outcome";
      detail.dataset.outcome = outcome.state;
      detail.textContent = formatted.text;
      detail.title = formatted.title;
      row.append(detail);
    }

    return row;
  }

  function render() {
    el.detectedList.textContent = "";
    const entries = [...rows.entries()];
    el.detectedPanel.hidden = entries.length === 0;
    el.emptyState.hidden = entries.length > 0;
    for (const [contractId, status] of entries) {
      el.detectedList.append(rowElement(contractId, status));
    }
    renderBatchControls();
    renderMeta();
  }

  /** Collects the contract IDs of the active tab, with a service-worker fallback. */
  async function collectDetected() {
    const tab = await getActiveTab();
    if (!tab || typeof tab.id !== "number") {
      setNotice("No active tab to inspect.", "info");
      return [];
    }
    try {
      const response = await sendTabMessage(tab.id, {
        type: MESSAGE.getDetected,
      });
      if (response && Array.isArray(response.contractIds)) {
        return response.contractIds;
      }
    } catch {
      // Not a supported page, or the content script is still starting up.
    }
    const fallback = await sendRuntimeMessage({
      type: MESSAGE.getScan,
      tabId: tab.id,
    });
    if (fallback && fallback.ok && fallback.scan) {
      return fallback.scan.contractIds || [];
    }
    return [];
  }

  /** @param {string[]} contractIds */
  async function loadStatuses(contractIds, force) {
    if (contractIds.length === 0) return;
    const response = await sendRuntimeMessage({
      type: MESSAGE.statusBatch,
      contractIds,
      force,
    });
    if (!response || !response.ok) {
      setConnection("error");
      setNotice(
        (response && response.error) || "Could not reach the Sorolens API"
      );
      return;
    }
    rows = new Map(
      response.statuses.map((status) => [status.contractId, status])
    );
    pruneBatchState(batchState, rows, settings);
    const firstError = response.statuses.find((status) => status.error);
    if (firstError) {
      setConnection("error");
      setNotice(
        `${shortenContractId(firstError.contractId)}: ${firstError.error}`
      );
    } else {
      setConnection("ok");
      setNotice("");
    }
  }

  /**
   * Tracks either the currently selected subset (`"selected"`) or only failed
   * rows from an earlier run (`"retry"`).
   *
   * @param {"selected" | "retry"} mode
   */
  async function runBatch(mode = "selected") {
    if (busy) return null;
    const targets =
      mode === "retry"
        ? getFailedIds(batchState, rows)
        : getSelectedIds(batchState, rows);
    if (targets.length === 0) return null;

    busy = true;
    activeBatchMode = mode;
    setNotice("");
    render();

    try {
      const run = await executeBatchAction({
        state: batchState,
        rows,
        settings,
        sendMessage: sendRuntimeMessage,
        mode,
        concurrency,
        maxBatchSize,
        onUpdate: render,
      });

      if (run.summary.failed > 0) {
        setConnection("error");
        const firstFailure = run.results.find(
          (item) => item && item.state === OUTCOME.failed
        );
        const detail = firstFailure
          ? `${shortenContractId(firstFailure.contractId)}: ${firstFailure.error || "Tracking failed"}`
          : "Some contracts failed to track.";
        setNotice(detail, "error");
      } else {
        if (run.summary.tracked > 0) setConnection("ok");
        const warnings = run.results.flatMap((item) =>
          item && Array.isArray(item.warnings) ? item.warnings : []
        );
        if (warnings.length > 0) {
          setNotice(warnings.join(" "), "info");
        } else if (run.summary.deferred > 0) {
          setNotice(
            `Processed ${run.summary.processed} selected contracts; ${run.summary.deferred} remain selected.`,
            "info"
          );
        } else {
          setNotice("");
        }
      }

      return run;
    } finally {
      busy = false;
      activeBatchMode = null;
      render();
    }
  }

  /** @param {string} contractId */
  async function track(contractId) {
    if (busy) return;
    busy = true;
    render();
    let response;
    try {
      response = await sendRuntimeMessage({
        type: MESSAGE.track,
        contractId,
      });
    } catch (error) {
      response = {
        ok: false,
        error:
          (error instanceof Error ? error.message : String(error)) ||
          "Tracking failed",
      };
    }
    busy = false;
    if (!response || !response.ok) {
      setNotice((response && response.error) || "Tracking failed");
      setConnection("error");
      if (batchState.outcomes.has(contractId)) {
        const prev = batchState.outcomes.get(contractId);
        batchState.outcomes.set(contractId, {
          contractId,
          state: OUTCOME.failed,
          error: (response && response.error) || "Tracking failed",
          attempts: (prev?.attempts || 0) + 1,
        });
      }
      render();
      return;
    }
    const warnings = (response.outcome && response.outcome.warnings) || [];
    setNotice(warnings.join(" "));
    rows.set(contractId, response.status);
    batchState.selected.delete(contractId);
    if (batchState.outcomes.has(contractId)) {
      const prev = batchState.outcomes.get(contractId);
      batchState.outcomes.set(contractId, {
        contractId,
        state: OUTCOME.tracked,
        message: warnings.length > 0 ? "Tracked with warnings" : "Tracked",
        ...(warnings.length > 0 ? { warnings } : {}),
        attempts: (prev?.attempts || 0) + 1,
      });
    }
    render();
  }

  /** @param {string} contractId */
  async function untrack(contractId) {
    if (busy) return;
    busy = true;
    render();
    let response;
    try {
      response = await sendRuntimeMessage({
        type: MESSAGE.untrack,
        contractId,
      });
    } catch (error) {
      response = {
        ok: false,
        error:
          (error instanceof Error ? error.message : String(error)) ||
          "Removing failed",
      };
    }
    busy = false;
    if (!response || !response.ok) {
      setNotice((response && response.error) || "Removing failed");
      render();
      return;
    }
    setNotice("");
    rows.set(contractId, response.status);
    batchState.outcomes.delete(contractId);
    render();
  }

  async function loadSettings() {
    const response = await sendRuntimeMessage({ type: MESSAGE.getSettings });
    if (response && response.ok) {
      settings = response.settings;
    }
    renderMeta();
  }

  async function refresh({ force = false } = {}) {
    await loadSettings();
    const detected = await collectDetected();
    const ids = new Set(detected);
    for (const contractId of rows.keys()) ids.add(contractId);
    if (ids.size === 0) {
      pruneBatchState(batchState, rows, settings);
      render();
      setConnection(settings && settings.apiKey ? "unknown" : "error");
      if (!settings || !settings.apiKey) {
        setNotice(
          "Add your Sorolens API key in Settings to register untracked contracts.",
          "info"
        );
      }
      return;
    }
    await loadStatuses([...ids], force);
    render();
  }

  function onSubmit(event) {
    event.preventDefault();
    if (busy) return;
    const contractId = normalizeContractId(el.manualInput.value);
    if (!contractId) {
      el.manualHint.textContent =
        "That does not look like a Soroban contract ID (C + 55 base32 characters).";
      el.manualHint.dataset.tone = "error";
      return;
    }
    el.manualHint.textContent = `Tracking ${shortenContractId(contractId)}…`;
    el.manualHint.dataset.tone = "info";
    el.manualInput.value = "";
    if (!rows.has(contractId)) {
      rows.set(contractId, { contractId, tracked: false, inWatchlist: false });
    }
    void track(contractId).then(() => {
      el.manualHint.textContent =
        "Paste a 56-character Soroban contract ID (starts with C).";
      el.manualHint.dataset.tone = "";
    });
  }

  el.manualForm.addEventListener("submit", onSubmit);
  el.refreshButton.addEventListener("click", () => {
    void refresh({ force: true });
  });
  el.optionsButton.addEventListener("click", () => {
    void openOptionsPage();
  });
  if (el.selectAllButton) {
    el.selectAllButton.addEventListener("click", () => {
      if (busy) return;
      selectAllRows(batchState, rows);
      render();
    });
  }
  if (el.clearSelectionButton) {
    el.clearSelectionButton.addEventListener("click", () => {
      if (busy) return;
      clearSelection(batchState);
      render();
    });
  }
  if (el.trackSelectedButton) {
    el.trackSelectedButton.addEventListener("click", () => {
      void runBatch("selected");
    });
  }
  if (el.retryFailedButton) {
    el.retryFailedButton.addEventListener("click", () => {
      void runBatch("retry");
    });
  }

  /**
   * Copies every displayed contract ID as a newline-separated list.
   * @returns {Promise<boolean>} whether the clipboard write succeeded
   */
  async function copyAll() {
    const text = formatContractIdList(rows.keys());
    if (!text) {
      renderBatchControls();
      return false;
    }
    const count = text.split("\n").length;
    try {
      await writeClipboard(text);
    } catch {
      setNotice("Could not copy contract IDs to the clipboard.");
      return false;
    }
    setNotice(
      `Copied ${count} contract ID${count === 1 ? "" : "s"}.`,
      "info"
    );
    return true;
  }

  if (el.copyAllButton) {
    el.copyAllButton.addEventListener("click", () => {
      void copyAll();
    });
  }

  let ready = Promise.resolve();
  if (deps.autoStart !== false) {
    // Opening the popup counts as reading the alerts behind the badge.
    void sendRuntimeMessage({ type: MESSAGE.markAlertsRead });
    ready = refresh();
  }

  return {
    refresh,
    runBatch,
    copyAll,
    track,
    untrack,
    render,
    getState: () => ({ rows, batchState, settings, busy }),
    ready,
  };
}

if (
  typeof document !== "undefined" &&
  document.getElementById("detected-list")
) {
  initPopup(document);
}
