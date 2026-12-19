// MV3 service worker: the only context that talks to the Sorolens API.
//
// Content scripts and the popup are intentionally thin: they detect IDs and
// render UI, then send messages here. Keeping network + storage access in one
// place means the API key never has to be handed to a page-context script and
// the request/response shape is identical on Chrome and Firefox.

import { SorolensClient, describeError } from "../shared/api.js";
import { getBrowserApi } from "../shared/browser.js";
import { MESSAGE, isSorolensMessage } from "../shared/messages.js";
import {
  baseUrlToOriginPattern,
  ensureUserId,
  getSettings,
  readFreshEntry,
  readStatusCache,
  saveSettings,
  writeStatusCache,
} from "../shared/storage.js";
import {
  ALERTS,
  BADGE,
  CONTENT,
  DEFAULT_NETWORK,
  DEFAULT_WEB_URL,
  PRODUCT_NAME,
} from "../shared/constants.js";
import { normalizeContractId } from "../shared/contract-id.js";
import {
  ALERT_POLL_ALARM,
  alertKey,
  nextBackoffMinutes,
  notificationId,
  notificationTarget,
  pollOnce,
  readAlertState,
  writeAlertState,
} from "./alerts.js";

/**
 * Latest contract IDs reported by the content script, per tab. In-memory is
 * enough: the popup asks the tab directly and only falls back here.
 * @type {Map<number, { contractIds: string[], url: string, at: number }>}
 */
const tabScans = new Map();

const CONTEXT_MENU_ID = "sorolens-track-selection";

/** Builds a client from the stored settings, creating the identity if needed. */
async function createClient() {
  const settings = await getSettings();
  const userId = settings.userId || (await ensureUserId());
  return {
    settings,
    client: new SorolensClient({
      apiBaseUrl: settings.apiBaseUrl,
      apiKey: settings.apiKey,
      userId,
      network: settings.network,
    }),
  };
}

function settingsScope(settings) {
  const network = (settings && settings.network) || DEFAULT_NETWORK;
  const apiBaseUrl = (settings && settings.apiBaseUrl) || "";
  return `${network}|${apiBaseUrl}`;
}

function statusCacheKey(contractId, settings) {
  return `${settingsScope(settings)}|${contractId}`;
}

/** @param {import("../shared/api.js").TrackingStatus} status */
function toCached(status, settings) {
  return {
    contractId: statusCacheKey(status.contractId, settings),
    tracked: status.tracked,
    inWatchlist: status.inWatchlist,
    checkedAt: Date.now(),
    ...(status.error ? { error: status.error } : {}),
  };
}

/**
 * Resolves statuses for a batch, serving fresh cache entries and fetching the
 * rest with a small concurrency limit so a page full of IDs cannot burst the
 * API's rate limit.
 *
 * @param {string[]} contractIds
 * @param {{ force?: boolean }} [options]
 */
async function resolveStatuses(contractIds, { force = false } = {}) {
  const { client, settings } = await createClient();
  const scope = settingsScope(settings);
  const cache = await readStatusCache();
  const results = [];
  const missing = [];

  for (const contractId of contractIds) {
    const cached = force
      ? null
      : readFreshEntry(cache, statusCacheKey(contractId, settings));
    if (cached) {
      results.push({
        contractId,
        tracked: cached.tracked,
        inWatchlist: cached.inWatchlist,
        ...(cached.error ? { error: cached.error } : {}),
      });
    } else {
      missing.push(contractId);
    }
  }

  const CONCURRENCY = 4;
  for (let i = 0; i < missing.length; i += CONCURRENCY) {
    const slice = missing.slice(i, i + CONCURRENCY);
    const settled = await Promise.all(
      slice.map((contractId) => client.getTrackingStatus(contractId))
    );
    results.push(...settled);
  }

  const latestSettings = await getSettings();
  if (results.length > 0 && settingsScope(latestSettings) === scope) {
    const latestCache = await readStatusCache();
    await writeStatusCache(
      latestCache,
      results.map((status) => toCached(status, settings))
    );
  }

  // Preserve the caller's ordering.
  const byId = new Map(results.map((status) => [status.contractId, status]));
  return contractIds
    .map((contractId) => byId.get(contractId))
    .filter(Boolean)
    .map((status) => ({ ...status, network: settings.network }));
}

/** Updates the toolbar badge to the number of IDs seen on the tab. */
async function refreshBadge(tabId, count) {
  try {
    const api = getBrowserApi();
    await api.action.setBadgeText({
      tabId,
      text: count > 0 ? String(count) : "",
    });
    if (count > 0) {
      await api.action.setBadgeBackgroundColor({ tabId, color: BADGE.color });
    }
  } catch {
    // Badge updates are best-effort; a closed tab must not break the flow.
  }
}

/** Shows the unread alert count on the toolbar badge (no tab, all windows). */
async function setUnreadBadge(unread) {
  try {
    const api = getBrowserApi();
    await api.action.setBadgeText({ text: unread > 0 ? String(unread) : "" });
    if (unread > 0) {
      await api.action.setBadgeBackgroundColor({ color: BADGE.color });
    }
  } catch {
    // Badge updates are best-effort.
  }
}

/** Raises one browser notification; the click handler opens the contract. */
async function notifyAlert(alert) {
  try {
    const api = getBrowserApi();
    if (!api.notifications) return;
    await api.notifications.create(notificationId(alertKey(alert)), {
      type: "basic",
      title: `${alert.severity || "Alert"}: ${shortId(alert.contract_id)}`,
      message: alert.message || "New Sorolens alert",
      contextMessage: PRODUCT_NAME,
      iconUrl: api.runtime.getURL("src/icons/icon-128.png"),
      priority: alert.severity === "Critical" ? 2 : 1,
    });
  } catch {
    // A denied notification must not stop the poll or the other alerts.
  }
}

function shortId(id) {
  if (!id || id.length <= 12) return id || "contract";
  return `${id.slice(0, 6)}…${id.slice(-4)}`;
}

/**
 * Schedules the next poll: a one-shot alarm after a backoff delay, or the
 * regular periodic alarm when everything is healthy.
 */
async function scheduleAlertPoll(delayMinutes = 0) {
  try {
    const api = getBrowserApi();
    if (!api.alarms) return;
    await api.alarms.clear(ALERT_POLL_ALARM);
    api.alarms.create(
      ALERT_POLL_ALARM,
      delayMinutes > 0
        ? { delayInMinutes: delayMinutes }
        : { periodInMinutes: ALERTS.pollMinutes }
    );
  } catch {
    // Without alarms the extension still works on demand from the popup.
  }
}

/** Starts, stops or resumes polling after install or a settings change. */
async function ensureAlertPolling() {
  const settings = await getSettings();
  if (!settings.notificationsEnabled) {
    try {
      const api = getBrowserApi();
      if (api.alarms) await api.alarms.clear(ALERT_POLL_ALARM);
    } catch {
      // Ignore: nothing is scheduled.
    }
    await setUnreadBadge(0);
    return;
  }
  const state = await readAlertState();
  await setUnreadBadge(state.unread);
  await scheduleAlertPoll(0);
}

/** One alarm tick: poll, notify, then reset or back off. */
async function onAlertAlarm() {
  const settings = await getSettings();
  if (!settings.notificationsEnabled) {
    await setUnreadBadge(0);
    return;
  }

  try {
    const { client } = await createClient();
    const state = await readAlertState();
    await pollOnce({
      client,
      settings,
      state,
      notify: notifyAlert,
      setUnread: setUnreadBadge,
    });
    await scheduleAlertPoll(0);
  } catch (error) {
    // Back off exponentially and honour Retry-After when the API sent one.
    const state = await readAlertState();
    const failures = state.failures + 1;
    const backoffMinutes = nextBackoffMinutes(
      failures,
      (error && error.retryAfter) || 0
    );
    await writeAlertState({ ...state, failures, backoffMinutes });
    await scheduleAlertPoll(backoffMinutes);
  }
}

/** Seeds defaults, the context-menu entry and a stable identity on install. */
async function onInstalled(details) {
  await ensureUserId();
  const api = getBrowserApi();
  void ensureAlertPolling();
  if (api.contextMenus && details && details.reason === "install") {
    api.contextMenus.removeAll(() => {
      void api.runtime.lastError;
      api.contextMenus.create({
        id: CONTEXT_MENU_ID,
        title: `Track on ${PRODUCT_NAME}`,
        contexts: ["selection"],
      });
    });
  }
}

/** Handles the "Track on Sorolens" right-click action on selected text. */
async function onContextMenuClick(info, tab) {
  const contractId = normalizeContractId((info && info.selectionText) || "");
  if (!contractId) return;
  const { client, settings } = await createClient();
  try {
    const outcome = await client.track(contractId, {
      network: settings.network || DEFAULT_NETWORK,
      watchlist: settings.trackWatchlist,
    });
    const status = await client.getTrackingStatus(contractId);
    if (settingsScope(await getSettings()) === settingsScope(settings)) {
      const cache = await readStatusCache();
      await writeStatusCache(cache, [toCached(status, settings)]);
    }
    if (tab && typeof tab.id === "number") {
      await refreshBadge(tab.id, outcome.inWatchlist ? 1 : 0);
    }
  } catch {
    // Errors are surfaced through the popup's status list.
  }
}

/**
 * @param {import("../shared/messages.js").SorolensMessage} message
 * @param {{ tab?: { id?: number, url?: string } }} sender
 */
async function handleMessage(message, sender) {
  switch (message.type) {
    case MESSAGE.ping:
      return { ok: true, product: PRODUCT_NAME };

    case MESSAGE.getSettings:
      return { ok: true, settings: await getSettings() };

    case MESSAGE.saveSettings: {
      const settings = await saveSettings(message.patch || {});
      void ensureAlertPolling();
      return { ok: true, settings };
    }

    case MESSAGE.markAlertsRead: {
      const state = await readAlertState();
      await writeAlertState({ ...state, unread: 0 });
      await setUnreadBadge(0);
      return { ok: true };
    }

    case MESSAGE.testConnection: {
      const { client, settings } = await createClient();
      const origin = baseUrlToOriginPattern(settings.apiBaseUrl);
      if (!(await hasOrigin(origin))) {
        return {
          ok: false,
          error: `Host access to ${origin || settings.apiBaseUrl} is not granted. Open the options page and press Save to grant it.`,
        };
      }
      try {
        const started = Date.now();
        const health = await client.health();
        return {
          ok: true,
          latencyMs: Date.now() - started,
          apiBaseUrl: settings.apiBaseUrl,
          hasApiKey: client.hasApiKey,
          status: (health && health.status) || "ok",
        };
      } catch (error) {
        return { ok: false, error: describeError(error) };
      }
    }

    case MESSAGE.status: {
      const contractId = normalizeContractId(message.contractId || "");
      if (!contractId) return { ok: false, error: "Invalid contract ID" };
      const [status] = await resolveStatuses([contractId], {
        force: Boolean(message.force),
      });
      return { ok: true, status };
    }

    case MESSAGE.statusBatch: {
      const contractIds = (message.contractIds || [])
        .map((id) => normalizeContractId(id))
        .filter(Boolean)
        .slice(0, CONTENT.maxDecoratedIds);
      const statuses = await resolveStatuses(contractIds, {
        force: Boolean(message.force),
      });
      return { ok: true, statuses };
    }

    case MESSAGE.track: {
      const contractId = normalizeContractId(message.contractId || "");
      if (!contractId) return { ok: false, error: "Invalid contract ID" };
      const { client, settings } = await createClient();
      try {
        const outcome = await client.track(contractId, {
          network: message.network || settings.network,
          label: message.label,
          watchlist: settings.trackWatchlist,
        });
        const status = await client.getTrackingStatus(contractId);
        if (settingsScope(await getSettings()) === settingsScope(settings)) {
          const cache = await readStatusCache();
          await writeStatusCache(cache, [toCached(status, settings)]);
        }
        return { ok: true, outcome, status };
      } catch (error) {
        return { ok: false, error: describeError(error) };
      }
    }

    case MESSAGE.untrack: {
      const contractId = normalizeContractId(message.contractId || "");
      if (!contractId) return { ok: false, error: "Invalid contract ID" };
      const { client, settings } = await createClient();
      try {
        await client.untrack(contractId);
        const status = await client.getTrackingStatus(contractId);
        if (settingsScope(await getSettings()) === settingsScope(settings)) {
          const cache = await readStatusCache();
          await writeStatusCache(cache, [toCached(status, settings)]);
        }
        return { ok: true, status };
      } catch (error) {
        return { ok: false, error: describeError(error) };
      }
    }

    case MESSAGE.scanResult: {
      const tabId = sender.tab && sender.tab.id;
      if (typeof tabId !== "number") return { ok: false };
      const contractIds = (message.contractIds || []).filter(Boolean);
      tabScans.set(tabId, {
        contractIds,
        url: message.url || (sender.tab && sender.tab.url) || "",
        at: Date.now(),
      });
      await refreshBadge(tabId, contractIds.length);
      return { ok: true };
    }

    case MESSAGE.getScan: {
      const scan = tabScans.get(message.tabId);
      return { ok: true, scan: scan || { contractIds: [], url: "" } };
    }

    default:
      return { ok: false, error: `Unsupported message: ${message.type}` };
  }
}

/** @param {string} origin */
async function hasOrigin(origin) {
  if (!origin) return false;
  const api = getBrowserApi();
  if (!api.permissions) return true;
  return new Promise((resolve) => {
    try {
      api.permissions.contains({ origins: [origin] }, (granted) => {
        void api.runtime.lastError;
        resolve(Boolean(granted));
      });
    } catch {
      resolve(false);
    }
  });
}

/** Wires the worker up. Kept in a function so tests can import this module. */
export function bootstrap() {
  const api = getBrowserApi();

  api.runtime.onInstalled.addListener((details) => {
    void onInstalled(details);
  });

  if (api.runtime.onStartup) {
    api.runtime.onStartup.addListener(() => {
      void ensureAlertPolling();
    });
  }

  if (api.alarms) {
    api.alarms.onAlarm.addListener((alarm) => {
      if (alarm && alarm.name === ALERT_POLL_ALARM) {
        void onAlertAlarm();
      }
    });
  }

  if (api.notifications) {
    api.notifications.onClicked.addListener((id) => {
      const contractId = notificationTarget(id);
      if (contractId && api.tabs) {
        void api.tabs.create({
          url: `${DEFAULT_WEB_URL}/contracts/${contractId}`,
        });
      }
      try {
        void api.notifications.clear(id);
      } catch {
        // Ignore a notification that already disappeared.
      }
    });
  }

  api.runtime.onMessage.addListener((message, sender, sendResponse) => {
    if (!isSorolensMessage(message)) return undefined;
    handleMessage(message, sender || {})
      .then(sendResponse)
      .catch((error) =>
        sendResponse({ ok: false, error: describeError(error) })
      );
    // Keep the channel open for the async response (Chrome + Firefox).
    return true;
  });

  if (api.contextMenus) {
    api.contextMenus.onClicked.addListener((info, tab) => {
      if (info.menuItemId !== CONTEXT_MENU_ID) return;
      void onContextMenuClick(info, tab);
    });
  }

  if (api.tabs) {
    api.tabs.onUpdated.addListener((tabId, changeInfo) => {
      if (changeInfo.status === "loading") {
        tabScans.delete(tabId);
        void refreshBadge(tabId, 0);
      }
    });
    api.tabs.onRemoved.addListener((tabId) => {
      tabScans.delete(tabId);
    });
  }
}

// A browser context always exposes `chrome` (Chrome) or `browser` (Firefox).
// Node, which only imports this module for tests, exposes neither.
if (
  typeof globalThis.browser !== "undefined" ||
  typeof globalThis.chrome !== "undefined"
) {
  bootstrap();
}

/** Exported for the unit tests in extension/tests. */
export const __test__ = {
  handleMessage,
  resolveStatuses,
  toCached,
  onContextMenuClick,
  refreshBadge,
  tabScans,
  CONTEXT_MENU_ID,
  onAlertAlarm,
  ensureAlertPolling,
  setUnreadBadge,
};
