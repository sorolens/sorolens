import test from "node:test";
import assert from "node:assert/strict";

import { shouldNotify } from "../src/background/alerts.js";
import { __test__ as sw } from "../src/background/service-worker.js";
import { MESSAGE } from "../src/shared/messages.js";
import { saveSettings } from "../src/shared/storage.js";
import {
  SAMPLE_ALERTS,
  evaluateNotificationPreview,
  formatPreviewEmptyMessage,
  formatPreviewSummary,
} from "../src/options/preview.js";
import { initOptions } from "../src/options/options.js";
import { installFakeBrowser } from "./fixtures.mjs";

/**
 * Minimal deterministic DOM fixture implementing only the element surface used
 * by `options.js`, so the options form and preview can be tested under Node.
 */
function createFakeOptionsDocument() {
  const byId = new Map();

  class FakeElement {
    constructor(tagName, id = "") {
      this.tagName = tagName.toUpperCase();
      this.id = id;
      this.className = "";
      this.type = "";
      this.value = "";
      this.checked = false;
      this.disabled = false;
      this.hidden = false;
      this.dataset = {};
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
  }

  for (const [id, tag] of [
    ["settings-form", "form"],
    ["api-key", "input"],
    ["reveal-key", "input"],
    ["user-id", "input"],
    ["api-base-url", "input"],
    ["network", "select"],
    ["track-watchlist", "input"],
    ["show-inline-buttons", "input"],
    ["notifications-enabled", "input"],
    ["notify-critical", "input"],
    ["notify-warning", "input"],
    ["notify-info", "input"],
    ["notification-preview", "div"],
    ["notification-preview-summary", "span"],
    ["notification-preview-list", "ul"],
    ["notification-preview-empty", "p"],
    ["save-button", "button"],
    ["cancel-button", "button"],
    ["test-button", "button"],
    ["clear-key-button", "button"],
    ["notice", "p"],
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

test("SAMPLE_ALERTS includes Critical, Warning and Info and matches shouldNotify for all toggle states", () => {
  assert.deepEqual(
    SAMPLE_ALERTS.map((alert) => alert.severity),
    ["Critical", "Warning", "Info"]
  );

  const cases = [
    { notificationsEnabled: true, notifySeverities: ["Critical", "Warning"] },
    {
      notificationsEnabled: true,
      notifySeverities: ["Critical", "Warning", "Info"],
    },
    { notificationsEnabled: true, notifySeverities: ["Info"] },
    { notificationsEnabled: true, notifySeverities: [] },
    {
      notificationsEnabled: false,
      notifySeverities: ["Critical", "Warning", "Info"],
    },
  ];

  for (const settings of cases) {
    const preview = evaluateNotificationPreview(settings);
    const expected = SAMPLE_ALERTS.filter((alert) =>
      shouldNotify(alert, settings)
    );
    assert.deepEqual(preview.matched, expected);
    assert.equal(
      preview.matched.length + preview.suppressed.length,
      SAMPLE_ALERTS.length
    );
  }

  const disabledPreview = evaluateNotificationPreview({
    notificationsEnabled: false,
    notifySeverities: ["Critical", "Warning", "Info"],
  });
  assert.equal(disabledPreview.enabled, false);
  assert.deepEqual(disabledPreview.matched, []);
  assert.match(formatPreviewSummary(disabledPreview), /0 of 3/);
  assert.match(formatPreviewEmptyMessage(disabledPreview), /off/i);

  const emptySeverityPreview = evaluateNotificationPreview({
    notificationsEnabled: true,
    notifySeverities: [],
  });
  assert.equal(emptySeverityPreview.enabled, true);
  assert.deepEqual(emptySeverityPreview.matched, []);
  assert.match(formatPreviewEmptyMessage(emptySeverityPreview), /No severities/i);
});

test("unsaved toggle changes update the preview immediately, disabling hides all matches and cancelling leaves stored settings intact", async () => {
  const browser = installFakeBrowser();
  const notificationCalls = [];
  globalThis.chrome.notifications = {
    create: (...args) => {
      notificationCalls.push(args);
      return Promise.resolve("unexpected-notification");
    },
  };

  try {
    await saveSettings({
      apiBaseUrl: "https://api.sorolens.xyz",
      network: "mainnet",
      notificationsEnabled: true,
      notifySeverities: ["Critical", "Warning"],
    });

    const doc = createFakeOptionsDocument();
    const sentMessages = [];
    const options = initOptions(doc, {
      sendRuntimeMessage: async (message) => {
        sentMessages.push(message);
        return sw.handleMessage(message, {});
      },
      requestHostPermission: async () => true,
      queryTabs: async () => [],
      sendTabMessage: async () => undefined,
    });

    await options.ready;

    const previewList = doc.getElementById("notification-preview-list");
    const previewEmpty = doc.getElementById("notification-preview-empty");
    const previewSummary = doc.getElementById("notification-preview-summary");
    const enabledToggle = doc.getElementById("notifications-enabled");
    const criticalToggle = doc.getElementById("notify-critical");
    const warningToggle = doc.getElementById("notify-warning");
    const infoToggle = doc.getElementById("notify-info");
    const cancelButton = doc.getElementById("cancel-button");
    const networkSelect = doc.getElementById("network");

    const shownSeverities = () =>
      previewList.children.map((item) => item.dataset.severity);

    // Initial state reflects stored settings (Critical + Warning).
    assert.deepEqual(shownSeverities(), ["Critical", "Warning"]);
    assert.equal(previewList.hidden, false);
    assert.equal(previewEmpty.hidden, true);
    assert.match(previewSummary.textContent, /2 of 3/);

    // 1. Changing unsaved toggles updates the preview immediately without saving.
    infoToggle.checked = true;
    infoToggle.dispatch("change");
    assert.deepEqual(shownSeverities(), ["Critical", "Warning", "Info"]);
    assert.equal(previewList.hidden, false);
    assert.match(previewSummary.textContent, /3 of 3/);

    criticalToggle.checked = false;
    criticalToggle.dispatch("change");
    assert.deepEqual(shownSeverities(), ["Warning", "Info"]);
    assert.match(previewSummary.textContent, /2 of 3/);

    // 2. Disabling notifications hides all matches immediately.
    enabledToggle.checked = false;
    enabledToggle.dispatch("change");
    assert.deepEqual(shownSeverities(), []);
    assert.equal(previewList.hidden, true);
    assert.equal(previewEmpty.hidden, false);
    assert.match(previewSummary.textContent, /0 of 3/);
    assert.match(previewEmpty.textContent, /notifications are off/i);

    // Re-enabling shows the current unsaved severities again.
    enabledToggle.checked = true;
    enabledToggle.dispatch("change");
    assert.deepEqual(shownSeverities(), ["Warning", "Info"]);
    assert.equal(previewList.hidden, false);

    // Uncheck every severity while enabled -> also hides all matches.
    warningToggle.checked = false;
    warningToggle.dispatch("change");
    infoToggle.checked = false;
    infoToggle.dispatch("change");
    assert.deepEqual(shownSeverities(), []);
    assert.equal(previewList.hidden, true);
    assert.equal(previewEmpty.hidden, false);
    assert.match(previewEmpty.textContent, /No severities selected/i);

    // Also modify another unsaved field and disable notifications before cancelling.
    enabledToggle.checked = false;
    enabledToggle.dispatch("change");
    networkSelect.value = "testnet";

    // No saveSettings messages should have been sent while previewing.
    assert.equal(
      sentMessages.filter((m) => m.type === MESSAGE.saveSettings).length,
      0,
      "toggling preview controls must never persist unsaved settings"
    );

    // 3. Cancelling restores the form and preview and leaves stored settings intact.
    cancelButton.dispatch("click");

    assert.equal(enabledToggle.checked, true);
    assert.equal(criticalToggle.checked, true);
    assert.equal(warningToggle.checked, true);
    assert.equal(infoToggle.checked, false);
    assert.equal(networkSelect.value, "mainnet");
    assert.deepEqual(shownSeverities(), ["Critical", "Warning"]);
    assert.equal(previewList.hidden, false);
    assert.equal(previewEmpty.hidden, true);
    assert.equal(
      sentMessages.filter((m) => m.type === MESSAGE.saveSettings).length,
      0,
      "cancelling must not write to storage"
    );

    const stored = await sw.handleMessage({ type: MESSAGE.getSettings }, {});
    assert.equal(stored.ok, true);
    assert.equal(stored.settings.notificationsEnabled, true);
    assert.deepEqual(stored.settings.notifySeverities, ["Critical", "Warning"]);
    assert.equal(stored.settings.network, "mainnet");

    assert.equal(
      notificationCalls.length,
      0,
      "offline preview must never dispatch browser notifications"
    );
  } finally {
    browser.restore();
  }
});

test("saving updates the baseline that a later cancel reverts to without sending notifications", async () => {
  const browser = installFakeBrowser();
  const notificationCalls = [];
  globalThis.chrome.notifications = {
    create: (...args) => {
      notificationCalls.push(args);
      return Promise.resolve("unexpected-notification");
    },
  };

  try {
    await saveSettings({
      notificationsEnabled: true,
      notifySeverities: ["Critical"],
    });

    const doc = createFakeOptionsDocument();
    const options = initOptions(doc, {
      sendRuntimeMessage: (message) => sw.handleMessage(message, {}),
      requestHostPermission: async () => true,
      queryTabs: async () => [],
      sendTabMessage: async () => undefined,
    });
    await options.ready;

    const previewList = doc.getElementById("notification-preview-list");
    const enabledToggle = doc.getElementById("notifications-enabled");
    const infoToggle = doc.getElementById("notify-info");
    const cancelButton = doc.getElementById("cancel-button");

    const shownSeverities = () =>
      previewList.children.map((item) => item.dataset.severity);

    assert.deepEqual(shownSeverities(), ["Critical"]);

    // Enable Info and save.
    infoToggle.checked = true;
    infoToggle.dispatch("change");
    assert.deepEqual(shownSeverities(), ["Critical", "Info"]);
    await options.onSave();

    // Now make an unsaved change (disable notifications) and cancel.
    enabledToggle.checked = false;
    enabledToggle.dispatch("change");
    assert.deepEqual(shownSeverities(), []);
    assert.equal(previewList.hidden, true);

    cancelButton.dispatch("click");
    assert.equal(enabledToggle.checked, true);
    assert.deepEqual(shownSeverities(), ["Critical", "Info"]);
    assert.equal(previewList.hidden, false);

    const stored = await sw.handleMessage({ type: MESSAGE.getSettings }, {});
    assert.equal(stored.settings.notificationsEnabled, true);
    assert.deepEqual(stored.settings.notifySeverities, ["Critical", "Info"]);
    assert.equal(notificationCalls.length, 0);
  } finally {
    browser.restore();
  }
});
