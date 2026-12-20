// Options page: API key, identity, API base URL, inline-button preferences and
// an offline notification preview driven by the live severity filter.

import {
  queryTabs as defaultQueryTabs,
  requestHostPermission as defaultRequestHostPermission,
  sendRuntimeMessage as defaultSendRuntimeMessage,
  sendTabMessage as defaultSendTabMessage,
} from "../shared/browser.js";
import { ALERT_SEVERITIES, NETWORKS } from "../shared/constants.js";
import { MESSAGE } from "../shared/messages.js";
import { baseUrlToOriginPattern } from "../shared/storage.js";
import {
  SAMPLE_ALERTS,
  evaluateNotificationPreview,
  formatPreviewEmptyMessage,
  formatPreviewSummary,
  formatSampleAlertHeading,
} from "./preview.js";

/** Returns a defensive copy of settings so unsaved edits cannot mutate it. */
function cloneSettings(value) {
  if (!value || typeof value !== "object") return null;
  return {
    ...value,
    notifySeverities: Array.isArray(value.notifySeverities)
      ? [...value.notifySeverities]
      : [],
  };
}

/**
 * Wires the options page form, offline notification preview and actions.
 * Exported so unit tests can exercise the form deterministically under Node.
 *
 * @param {Document} doc
 * @param {object} [deps]
 */
export function initOptions(doc = document, deps = {}) {
  const queryTabs = deps.queryTabs || defaultQueryTabs;
  const requestHostPermission =
    deps.requestHostPermission || defaultRequestHostPermission;
  const sendRuntimeMessage =
    deps.sendRuntimeMessage || defaultSendRuntimeMessage;
  const sendTabMessage = deps.sendTabMessage || defaultSendTabMessage;
  const samples = deps.samples || SAMPLE_ALERTS;

  const el = {
    form: doc.getElementById("settings-form"),
    apiKey: doc.getElementById("api-key"),
    revealKey: doc.getElementById("reveal-key"),
    userId: doc.getElementById("user-id"),
    apiBaseUrl: doc.getElementById("api-base-url"),
    network: doc.getElementById("network"),
    trackWatchlist: doc.getElementById("track-watchlist"),
    showInlineButtons: doc.getElementById("show-inline-buttons"),
    notificationsEnabled: doc.getElementById("notifications-enabled"),
    notifySeverities: {
      Critical: doc.getElementById("notify-critical"),
      Warning: doc.getElementById("notify-warning"),
      Info: doc.getElementById("notify-info"),
    },
    previewContainer: doc.getElementById("notification-preview"),
    previewSummary: doc.getElementById("notification-preview-summary"),
    previewList: doc.getElementById("notification-preview-list"),
    previewEmpty: doc.getElementById("notification-preview-empty"),
    saveButton: doc.getElementById("save-button"),
    cancelButton: doc.getElementById("cancel-button"),
    testButton: doc.getElementById("test-button"),
    clearKeyButton: doc.getElementById("clear-key-button"),
    notice: doc.getElementById("notice"),
  };

  /** @type {import("../shared/storage.js").SorolensSettings | null} */
  let savedSettings = null;

  /** @param {string} message @param {"ok" | "error" | "info"} tone */
  function setNotice(message, tone = "info") {
    if (!message) {
      el.notice.hidden = true;
      el.notice.textContent = "";
      return;
    }
    el.notice.hidden = false;
    el.notice.textContent = message;
    el.notice.dataset.tone = tone;
  }

  function populateNetworks() {
    el.network.textContent = "";
    for (const network of NETWORKS) {
      const option = doc.createElement("option");
      option.value = network;
      option.textContent = network;
      el.network.append(option);
    }
  }

  /** @returns {string[]} the checked severities, in API order. */
  function checkedSeverities() {
    return ALERT_SEVERITIES.filter(
      (severity) => el.notifySeverities[severity].checked
    );
  }

  /** Reads the unsaved notification toggle state directly from the form. */
  function draftNotificationSettings() {
    return {
      notificationsEnabled: Boolean(el.notificationsEnabled.checked),
      notifySeverities: checkedSeverities(),
    };
  }

  /** Renders the local sample-alert preview without sending any notification. */
  function renderNotificationPreview() {
    const preview = evaluateNotificationPreview(
      draftNotificationSettings(),
      samples
    );
    if (el.previewContainer) {
      el.previewContainer.dataset.enabled = String(preview.enabled);
    }
    if (el.previewSummary) {
      el.previewSummary.textContent = formatPreviewSummary(preview);
    }
    if (el.previewList) {
      el.previewList.textContent = "";
      el.previewList.hidden = preview.matched.length === 0;
      for (const alert of preview.matched) {
        const item = doc.createElement("li");
        item.className = "preview-item";
        item.dataset.severity = alert.severity;

        const header = doc.createElement("div");
        header.className = "preview-item-header";

        const badge = doc.createElement("span");
        badge.className = "preview-badge";
        badge.dataset.severity = alert.severity;
        badge.textContent = alert.severity;

        const heading = doc.createElement("span");
        heading.className = "preview-heading";
        heading.textContent = formatSampleAlertHeading(alert);

        header.append(badge, heading);

        const message = doc.createElement("p");
        message.className = "preview-message";
        message.textContent = alert.message || "";

        item.append(header, message);
        el.previewList.append(item);
      }
    }
    if (el.previewEmpty) {
      el.previewEmpty.hidden = preview.matched.length > 0;
      el.previewEmpty.textContent =
        preview.matched.length === 0 ? formatPreviewEmptyMessage(preview) : "";
    }
    return preview;
  }

  /** @param {import("../shared/storage.js").SorolensSettings} value */
  function fillForm(value) {
    el.apiKey.value = value.apiKey;
    el.revealKey.checked = false;
    el.apiKey.type = "password";
    el.userId.value = value.userId;
    el.apiBaseUrl.value = value.apiBaseUrl;
    el.network.value = NETWORKS.includes(value.network)
      ? value.network
      : NETWORKS[0];
    el.trackWatchlist.checked = value.trackWatchlist;
    el.showInlineButtons.checked = value.showInlineButtons;
    el.notificationsEnabled.checked = value.notificationsEnabled !== false;
    const selected = new Set(value.notifySeverities || []);
    for (const severity of ALERT_SEVERITIES) {
      el.notifySeverities[severity].checked = selected.has(severity);
    }
    renderNotificationPreview();
  }

  async function load() {
    const response = await sendRuntimeMessage({ type: MESSAGE.getSettings });
    if (!response || !response.ok) {
      setNotice("Could not read the stored settings.", "error");
      renderNotificationPreview();
      return;
    }
    savedSettings = cloneSettings(response.settings);
    fillForm(savedSettings);
  }

  /** Asks every supported tab to re-run its scan after a settings change. */
  async function rescanSupportedTabs() {
    try {
      const tabs = await queryTabs({});
      await Promise.all(
        tabs
          .filter((tab) => typeof tab.id === "number")
          .map((tab) =>
            sendTabMessage(tab.id, { type: MESSAGE.rescan }).catch(
              () => undefined
            )
          )
      );
    } catch {
      // Tabs that are not running the content script simply do not answer.
    }
  }

  async function onSave(event) {
    if (event) event.preventDefault();
    el.saveButton.disabled = true;
    setNotice("");

    const apiBaseUrl = el.apiBaseUrl.value.trim();
    const origin = baseUrlToOriginPattern(apiBaseUrl);
    if (!origin) {
      el.saveButton.disabled = false;
      setNotice("The API base URL must be a valid http(s) URL.", "error");
      return;
    }

    // Ask for host access while the click gesture is still valid.
    const granted = await requestHostPermission(origin);
    if (!granted) {
      el.saveButton.disabled = false;
      setNotice(`Browser access to ${origin} was not granted.`, "error");
      return;
    }

    const response = await sendRuntimeMessage({
      type: MESSAGE.saveSettings,
      patch: {
        apiKey: el.apiKey.value,
        userId: el.userId.value,
        apiBaseUrl,
        network: el.network.value,
        trackWatchlist: el.trackWatchlist.checked,
        showInlineButtons: el.showInlineButtons.checked,
        notificationsEnabled: el.notificationsEnabled.checked,
        notifySeverities: checkedSeverities(),
      },
    });
    el.saveButton.disabled = false;
    if (!response || !response.ok) {
      setNotice("Saving the settings failed.", "error");
      return;
    }
    savedSettings = cloneSettings(response.settings);
    fillForm(savedSettings);
    setNotice("Settings saved.", "ok");
    void rescanSupportedTabs();
  }

  /** Reverts unsaved form changes back to the last loaded/saved settings. */
  function onCancel() {
    if (!savedSettings) return;
    fillForm(savedSettings);
    setNotice("Unsaved changes discarded.", "info");
  }

  async function onTest() {
    el.testButton.disabled = true;
    setNotice("Contacting the Sorolens API…");
    const response = await sendRuntimeMessage({ type: MESSAGE.testConnection });
    el.testButton.disabled = false;
    if (!response || !response.ok) {
      setNotice(
        (response && response.error) || "Connection test failed.",
        "error"
      );
      return;
    }
    const keyState = response.hasApiKey
      ? "with an API key"
      : "without an API key";
    setNotice(
      `Connected to ${response.apiBaseUrl} in ${response.latencyMs} ms ${keyState}.`,
      "ok"
    );
  }

  async function onClearKey() {
    el.clearKeyButton.disabled = true;
    const response = await sendRuntimeMessage({
      type: MESSAGE.saveSettings,
      patch: { apiKey: "" },
    });
    el.clearKeyButton.disabled = false;
    if (!response || !response.ok) {
      setNotice("Could not clear the API key.", "error");
      return;
    }
    savedSettings = cloneSettings(response.settings);
    fillForm(savedSettings);
    setNotice("API key removed from this device.", "ok");
  }

  el.revealKey.addEventListener("change", () => {
    el.apiKey.type = el.revealKey.checked ? "text" : "password";
  });
  el.notificationsEnabled.addEventListener("change", renderNotificationPreview);
  for (const severity of ALERT_SEVERITIES) {
    el.notifySeverities[severity].addEventListener(
      "change",
      renderNotificationPreview
    );
  }
  el.form.addEventListener("submit", (event) => void onSave(event));
  if (el.cancelButton) {
    el.cancelButton.addEventListener("click", onCancel);
  }
  el.testButton.addEventListener("click", () => void onTest());
  el.clearKeyButton.addEventListener("click", () => void onClearKey());

  populateNetworks();
  const ready = deps.autoStart === false ? Promise.resolve() : load();

  return {
    load,
    onSave,
    onCancel,
    renderNotificationPreview,
    getSavedSettings: () => cloneSettings(savedSettings),
    getDraftNotifications: draftNotificationSettings,
    ready,
  };
}

if (
  typeof document !== "undefined" &&
  document.getElementById("settings-form")
) {
  initOptions(document);
}
