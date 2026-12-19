// Pure selection, bounded batch tracking and retry logic for the popup.
//
// Keeps state transitions and bounded concurrency out of the DOM so the same
// engine can be driven by popup.js and exercised deterministically under Node.

import { CONTENT } from "../shared/constants.js";
import { normalizeContractId } from "../shared/contract-id.js";
import { MESSAGE } from "../shared/messages.js";

/** Maximum number of concurrent `sorolens:track` messages in flight. */
export const DEFAULT_BATCH_CONCURRENCY = 3;

/** Maximum number of selected contracts processed in a single batch run. */
export const DEFAULT_MAX_BATCH_SIZE = CONTENT.maxDecoratedIds;

export const OUTCOME = {
  pending: "pending",
  tracking: "tracking",
  tracked: "tracked",
  alreadyTracked: "already-tracked",
  failed: "failed",
};

/**
 * @typedef {object} RowOutcome
 * @property {string} contractId
 * @property {"pending" | "tracking" | "tracked" | "already-tracked" | "failed"} state
 * @property {string} [message]
 * @property {string} [error]
 * @property {string[]} [warnings]
 * @property {number} attempts
 */

/**
 * @typedef {object} BatchSummary
 * @property {number} requested
 * @property {number} processed
 * @property {number} tracked
 * @property {number} alreadyTracked
 * @property {number} failed
 * @property {number} deferred
 */

/**
 * @typedef {object} BatchState
 * @property {Set<string>} selected
 * @property {Map<string, RowOutcome>} outcomes
 * @property {BatchSummary | null} lastSummary
 */

/** @returns {BatchState} */
export function createBatchState() {
  return {
    selected: new Set(),
    outcomes: new Map(),
    lastSummary: null,
  };
}

/**
 * Returns true when a row already satisfies the configured tracking target
 * without an outstanding status error.
 *
 * @param {import("../shared/api.js").TrackingStatus | undefined} status
 * @param {import("../shared/storage.js").SorolensSettings | null | undefined} [settings]
 */
export function isAlreadyTracked(status, settings) {
  if (!status || status.error) return false;
  if (settings && settings.trackWatchlist === false) {
    return Boolean(status.tracked);
  }
  return Boolean(status.inWatchlist);
}

/**
 * Toggles or explicitly sets selection for one contract ID.
 *
 * @param {BatchState} state
 * @param {string} contractId
 * @param {boolean} [checked]
 */
export function setRowSelected(state, contractId, checked) {
  const next =
    typeof checked === "boolean" ? checked : !state.selected.has(contractId);
  if (next) state.selected.add(contractId);
  else state.selected.delete(contractId);
  return next;
}

/**
 * Selects all currently detected rows (preserving row order).
 *
 * @param {BatchState} state
 * @param {Map<string, import("../shared/api.js").TrackingStatus>} rows
 */
export function selectAllRows(state, rows) {
  for (const contractId of rows.keys()) {
    state.selected.add(contractId);
  }
}

/**
 * Clears all explicit selections.
 *
 * @param {BatchState} state
 */
export function clearSelection(state) {
  state.selected.clear();
}

/**
 * Drops selection and outcome entries for IDs that are no longer displayed, and
 * clears stale failures once a refresh confirms the contract is already tracked.
 *
 * @param {BatchState} state
 * @param {Map<string, import("../shared/api.js").TrackingStatus>} rows
 * @param {import("../shared/storage.js").SorolensSettings | null | undefined} [settings]
 */
export function pruneBatchState(state, rows, settings) {
  for (const id of [...state.selected]) {
    if (!rows.has(id)) state.selected.delete(id);
  }
  for (const [id, outcome] of [...state.outcomes.entries()]) {
    if (!rows.has(id)) {
      state.outcomes.delete(id);
      continue;
    }
    if (
      outcome.state === OUTCOME.failed &&
      isAlreadyTracked(rows.get(id), settings)
    ) {
      state.outcomes.set(id, {
        contractId: id,
        state: OUTCOME.alreadyTracked,
        message: "Already tracked",
        attempts: outcome.attempts,
      });
      state.selected.delete(id);
    }
  }
}

/**
 * Returns the explicitly selected contract IDs in display order.
 *
 * @param {BatchState} state
 * @param {Map<string, import("../shared/api.js").TrackingStatus>} rows
 * @returns {string[]}
 */
export function getSelectedIds(state, rows) {
  const ids = [];
  for (const contractId of rows.keys()) {
    if (state.selected.has(contractId)) ids.push(contractId);
  }
  return ids;
}

/**
 * Returns the contract IDs whose latest batch outcome failed, in display order.
 *
 * @param {BatchState} state
 * @param {Map<string, import("../shared/api.js").TrackingStatus>} rows
 * @returns {string[]}
 */
export function getFailedIds(state, rows) {
  const ids = [];
  for (const contractId of rows.keys()) {
    const outcome = state.outcomes.get(contractId);
    if (outcome && outcome.state === OUTCOME.failed) {
      ids.push(contractId);
    }
  }
  return ids;
}

/**
 * Deduplicates and validates an ordered list of contract IDs.
 * @param {Iterable<string>} contractIds
 * @returns {string[]}
 */
function uniqueOrderedIds(contractIds) {
  const seen = new Set();
  const ordered = [];
  for (const raw of contractIds || []) {
    const normalized = normalizeContractId(raw) || (typeof raw === "string" ? raw.trim() : "");
    if (!normalized || seen.has(normalized)) continue;
    seen.add(normalized);
    ordered.push(normalized);
  }
  return ordered;
}

/**
 * Evaluates a single `MESSAGE.track` response and updates `rows` on success.
 *
 * @param {string} contractId
 * @param {any} response
 * @param {Map<string, import("../shared/api.js").TrackingStatus>} rows
 * @param {import("../shared/storage.js").SorolensSettings | null | undefined} settings
 * @param {number} attempts
 * @returns {RowOutcome}
 */
function evaluateTrackResponse(contractId, response, rows, settings, attempts) {
  if (!response || !response.ok) {
    return {
      contractId,
      state: OUTCOME.failed,
      error: (response && response.error) || "Tracking failed",
      attempts,
    };
  }

  const warnings = Array.isArray(response.outcome?.warnings)
    ? response.outcome.warnings.filter(Boolean)
    : [];
  const status = response.status;
  if (status) {
    rows.set(contractId, status);
  }

  const wantsWatchlist = !settings || settings.trackWatchlist !== false;
  const goalMet = wantsWatchlist
    ? Boolean(status?.inWatchlist || response.outcome?.inWatchlist)
    : Boolean(status?.tracked || response.outcome?.registered);

  if (!goalMet && (warnings.length > 0 || status?.error)) {
    return {
      contractId,
      state: OUTCOME.failed,
      error: status?.error || warnings.join(" ") || "Tracking failed",
      ...(warnings.length > 0 ? { warnings } : {}),
      attempts,
    };
  }

  return {
    contractId,
    state: OUTCOME.tracked,
    message: warnings.length > 0 ? "Tracked with warnings" : "Tracked",
    ...(warnings.length > 0 ? { warnings } : {}),
    attempts,
  };
}

/**
 * Processes an explicit subset of contracts using the existing `MESSAGE.track`
 * background message, with bounded concurrency and per-ID outcomes.
 *
 * Already-tracked rows are left intact without sending redundant track calls.
 * Failed rows keep their prior row status intact and are reported as `failed`
 * so a retry run can target only unsuccessful selections.
 *
 * @param {object} options
 * @param {Iterable<string>} options.contractIds
 * @param {Map<string, import("../shared/api.js").TrackingStatus>} options.rows
 * @param {import("../shared/storage.js").SorolensSettings | null} [options.settings]
 * @param {(message: import("../shared/messages.js").SorolensMessage) => Promise<any>} options.sendMessage
 * @param {number} [options.concurrency]
 * @param {number} [options.maxBatchSize]
 * @param {Map<string, RowOutcome>} [options.existingOutcomes]
 * @param {(event: { contractId: string, outcome: RowOutcome, status?: import("../shared/api.js").TrackingStatus }) => void} [options.onProgress]
 */
export async function runBatchTrack({
  contractIds,
  rows,
  settings = null,
  sendMessage,
  concurrency = DEFAULT_BATCH_CONCURRENCY,
  maxBatchSize = DEFAULT_MAX_BATCH_SIZE,
  existingOutcomes,
  onProgress,
}) {
  const ordered = uniqueOrderedIds(contractIds);
  const limit = Math.max(1, Math.floor(Number(concurrency) || DEFAULT_BATCH_CONCURRENCY));
  const cap = Math.max(1, Math.floor(Number(maxBatchSize) || DEFAULT_MAX_BATCH_SIZE));

  const toProcess = ordered.slice(0, cap);
  const deferredIds = ordered.slice(cap);

  /** @type {Map<string, RowOutcome>} */
  const outcomesById = new Map();
  /** @type {string[]} */
  const toRequest = [];

  for (const contractId of toProcess) {
    const currentStatus = rows.get(contractId);
    const previousAttempts = existingOutcomes?.get(contractId)?.attempts || 0;
    if (isAlreadyTracked(currentStatus, settings)) {
      const outcome = {
        contractId,
        state: OUTCOME.alreadyTracked,
        message: "Already tracked",
        attempts: previousAttempts,
      };
      outcomesById.set(contractId, outcome);
      if (onProgress) onProgress({ contractId, outcome, status: currentStatus });
    } else {
      const pending = {
        contractId,
        state: OUTCOME.pending,
        message: "Queued",
        attempts: previousAttempts,
      };
      outcomesById.set(contractId, pending);
      if (onProgress) onProgress({ contractId, outcome: pending, status: currentStatus });
      toRequest.push(contractId);
    }
  }

  let cursor = 0;
  async function worker() {
    while (cursor < toRequest.length) {
      const contractId = toRequest[cursor];
      cursor += 1;

      const previousAttempts = existingOutcomes?.get(contractId)?.attempts || 0;
      const attempts = previousAttempts + 1;
      const inProgress = {
        contractId,
        state: OUTCOME.tracking,
        message: "Tracking…",
        attempts,
      };
      outcomesById.set(contractId, inProgress);
      if (onProgress) {
        onProgress({ contractId, outcome: inProgress, status: rows.get(contractId) });
      }

      let outcome;
      try {
        const response = await sendMessage({
          type: MESSAGE.track,
          contractId,
        });
        outcome = evaluateTrackResponse(
          contractId,
          response,
          rows,
          settings,
          attempts
        );
      } catch (error) {
        outcome = {
          contractId,
          state: OUTCOME.failed,
          error:
            (error instanceof Error ? error.message : String(error)) ||
            "Tracking failed",
          attempts,
        };
      }

      outcomesById.set(contractId, outcome);
      if (onProgress) {
        onProgress({ contractId, outcome, status: rows.get(contractId) });
      }
    }
  }

  const workerCount = Math.min(limit, toRequest.length);
  if (workerCount > 0) {
    await Promise.all(Array.from({ length: workerCount }, () => worker()));
  }

  const results = toProcess.map((id) => outcomesById.get(id));
  const trackedIds = [];
  const alreadyTrackedIds = [];
  const failedIds = [];

  for (const outcome of results) {
    if (!outcome) continue;
    if (outcome.state === OUTCOME.tracked) trackedIds.push(outcome.contractId);
    else if (outcome.state === OUTCOME.alreadyTracked)
      alreadyTrackedIds.push(outcome.contractId);
    else if (outcome.state === OUTCOME.failed) failedIds.push(outcome.contractId);
  }

  /** @type {BatchSummary} */
  const summary = {
    requested: ordered.length,
    processed: toProcess.length,
    tracked: trackedIds.length,
    alreadyTracked: alreadyTrackedIds.length,
    failed: failedIds.length,
    deferred: deferredIds.length,
  };

  return {
    results,
    outcomesById,
    trackedIds,
    alreadyTrackedIds,
    failedIds,
    deferredIds,
    summary,
  };
}

/**
 * Applies a completed batch run onto `state`:
 * - merges per-row outcomes while preserving earlier outcomes for untouched rows
 * - deselects rows that succeeded or were already tracked
 * - keeps failed and deferred rows selected for easy retry
 *
 * @param {BatchState} state
 * @param {Awaited<ReturnType<typeof runBatchTrack>>} run
 */
export function applyBatchRun(state, run) {
  for (const [contractId, outcome] of run.outcomesById.entries()) {
    state.outcomes.set(contractId, outcome);
  }
  for (const contractId of run.trackedIds) {
    state.selected.delete(contractId);
  }
  for (const contractId of run.alreadyTrackedIds) {
    state.selected.delete(contractId);
  }
  for (const contractId of run.failedIds) {
    state.selected.add(contractId);
  }
  state.lastSummary = run.summary;
}

/**
 * Convenience runner that tracks either the explicitly selected subset
 * (`mode: "selected"`) or only the currently failed rows (`mode: "retry"`),
 * updating `state` in place as progress arrives and when the run settles.
 *
 * @param {object} options
 * @param {BatchState} options.state
 * @param {Map<string, import("../shared/api.js").TrackingStatus>} options.rows
 * @param {import("../shared/storage.js").SorolensSettings | null} [options.settings]
 * @param {(message: import("../shared/messages.js").SorolensMessage) => Promise<any>} options.sendMessage
 * @param {"selected" | "retry"} [options.mode="selected"]
 * @param {number} [options.concurrency]
 * @param {number} [options.maxBatchSize]
 * @param {() => void} [options.onUpdate]
 */
export async function executeBatchAction({
  state,
  rows,
  settings = null,
  sendMessage,
  mode = "selected",
  concurrency = DEFAULT_BATCH_CONCURRENCY,
  maxBatchSize = DEFAULT_MAX_BATCH_SIZE,
  onUpdate,
}) {
  const targets =
    mode === "retry"
      ? getFailedIds(state, rows)
      : getSelectedIds(state, rows);

  const run = await runBatchTrack({
    contractIds: targets,
    rows,
    settings,
    sendMessage,
    concurrency,
    maxBatchSize,
    existingOutcomes: state.outcomes,
    onProgress({ contractId, outcome }) {
      state.outcomes.set(contractId, outcome);
      if (onUpdate) onUpdate();
    },
  });

  if (run.summary.requested > 0) {
    applyBatchRun(state, run);
  }
  if (onUpdate) onUpdate();
  return run;
}

/**
 * Formats a compact one-line summary for a completed batch run.
 * @param {BatchSummary | null | undefined} summary
 * @returns {string}
 */
export function formatBatchSummary(summary) {
  if (!summary || summary.processed === 0) return "";
  const parts = [];
  if (summary.tracked > 0) parts.push(`${summary.tracked} tracked`);
  if (summary.alreadyTracked > 0) {
    parts.push(`${summary.alreadyTracked} already tracked`);
  }
  if (summary.failed > 0) parts.push(`${summary.failed} failed`);
  if (summary.deferred > 0) parts.push(`${summary.deferred} remaining`);
  return parts.join(" · ");
}

/**
 * Formats a concise per-row outcome label for display under a contract row.
 * @param {RowOutcome | undefined} outcome
 * @returns {{ text: string, title: string } | null}
 */
export function formatRowOutcome(outcome) {
  if (!outcome) return null;
  switch (outcome.state) {
    case OUTCOME.pending:
      return { text: "Queued", title: "Waiting for a batch slot" };
    case OUTCOME.tracking:
      return { text: "Tracking…", title: "Sending track request" };
    case OUTCOME.alreadyTracked:
      return {
        text: "Already tracked",
        title: "Already on your watchlist; skipped",
      };
    case OUTCOME.tracked: {
      const warning =
        outcome.warnings && outcome.warnings.length > 0
          ? outcome.warnings.join(" ")
          : "";
      return {
        text: warning ? `Tracked (${warning})` : "Tracked",
        title: warning || "Added to your watchlist",
      };
    }
    case OUTCOME.failed: {
      const reason = outcome.error || "Tracking failed";
      return {
        text: `Failed: ${reason}`,
        title: reason,
      };
    }
    default:
      return null;
  }
}
