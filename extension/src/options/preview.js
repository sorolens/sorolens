// Offline notification preference preview (#1027).
//
// Evaluates synthetic local sample alerts against the exact `shouldNotify`
// filter used by the background alert poller, without sending any browser
// notifications or touching network/storage.

import { shouldNotify } from "../background/alerts.js";
import { shortenContractId } from "../shared/contract-id.js";

/**
 * Deterministic local sample alerts covering every supported severity.
 * Ordered from highest to lowest severity (`Critical`, `Warning`, `Info`).
 */
export const SAMPLE_ALERTS = Object.freeze([
  Object.freeze({
    id: "sample-critical",
    contract_id: "C" + "A".repeat(55),
    severity: "Critical",
    rule: "invocation-failure-spike",
    title: "Invocation failure spike",
    message: "Contract invocation error rate exceeded 25% over the last 5 minutes.",
    ledger: 54_120_010,
    tx_hash: "a".repeat(64),
    timestamp: "2026-12-01T12:00:00Z",
  }),
  Object.freeze({
    id: "sample-warning",
    contract_id: "C" + "B".repeat(55),
    severity: "Warning",
    rule: "storage-ttl-low",
    title: "Storage TTL approaching expiry",
    message: "Persistent storage entry TTL dropped below 1,000 ledgers.",
    ledger: 54_120_005,
    tx_hash: "b".repeat(64),
    timestamp: "2026-12-01T11:55:00Z",
  }),
  Object.freeze({
    id: "sample-info",
    contract_id: "C" + "C".repeat(55),
    severity: "Info",
    rule: "wasm-upgraded",
    title: "Contract WASM upgraded",
    message: "Contract bytecode hash updated on ledger 54,120,000.",
    ledger: 54_120_000,
    tx_hash: "c".repeat(64),
    timestamp: "2026-12-01T11:50:00Z",
  }),
]);

/**
 * Evaluates which sample alerts would surface as browser notifications for a
 * given draft or saved settings object, using the live `shouldNotify` rule.
 *
 * @param {{ notificationsEnabled?: boolean, notifySeverities?: string[] }} settings
 * @param {readonly object[]} [samples]
 */
export function evaluateNotificationPreview(settings, samples = SAMPLE_ALERTS) {
  const list = Array.isArray(samples) ? samples : [];
  const enabled = !settings || settings.notificationsEnabled !== false;
  const matched = [];
  const suppressed = [];

  for (const alert of list) {
    if (shouldNotify(alert, settings)) {
      matched.push(alert);
    } else {
      suppressed.push(alert);
    }
  }

  return {
    enabled,
    matched,
    suppressed,
    total: list.length,
  };
}

/**
 * Formats the one-line preview summary shown above the sample list.
 *
 * @param {ReturnType<typeof evaluateNotificationPreview>} preview
 * @returns {string}
 */
export function formatPreviewSummary(preview) {
  if (!preview.enabled) {
    return `0 of ${preview.total} sample alerts match · notifications disabled`;
  }
  return `${preview.matched.length} of ${preview.total} sample alerts match · preview only`;
}

/**
 * Formats the empty-state message when no sample alerts match.
 *
 * @param {ReturnType<typeof evaluateNotificationPreview>} preview
 * @returns {string}
 */
export function formatPreviewEmptyMessage(preview) {
  if (!preview.enabled) {
    return "Browser notifications are off. No alerts will surface until notifications are enabled.";
  }
  return "No severities selected. Choose at least one severity to surface sample alerts.";
}

/**
 * Formats a sample alert header to mirror the background notification title.
 *
 * @param {{ severity?: string, contract_id?: string }} alert
 * @returns {string}
 */
export function formatSampleAlertHeading(alert) {
  const severity = (alert && alert.severity) || "Alert";
  const shortContract = shortenContractId((alert && alert.contract_id) || "");
  return shortContract ? `${severity}: ${shortContract}` : severity;
}
