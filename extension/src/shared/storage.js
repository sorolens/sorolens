// Extension settings and cached tracking status.
//
// Layout:
//   storage.local  -> the API key (secret, stays on this device) + status cache
//   storage.sync   -> non-secret preferences (API base URL, network, identity)
//
// Splitting the two means a Chrome profile sync never copies the API key to
// another machine, while the network/base-URL preferences still follow the user.

import { storageGet, storageSet, storageRemove } from "./browser.js";
import {
  ALERT_SEVERITIES,
  DEFAULT_API_BASE_URL,
  DEFAULT_NETWORK,
  LOCAL_KEYS,
  NETWORKS,
  STATUS_CACHE_MAX_ENTRIES,
  STATUS_CACHE_TTL_MS,
  SYNC_KEYS,
} from "./constants.js";

/**
 * @typedef {object} SorolensSettings
 * @property {string} apiKey
 * @property {string} apiBaseUrl
 * @property {string} network
 * @property {string} userId
 * @property {boolean} showInlineButtons
 * @property {boolean} trackWatchlist
 * @property {boolean} notificationsEnabled
 * @property {string[]} notifySeverities
 */

/** @type {SorolensSettings} */
export const DEFAULT_SETTINGS = {
  apiKey: "",
  apiBaseUrl: DEFAULT_API_BASE_URL,
  network: DEFAULT_NETWORK,
  userId: "",
  showInlineButtons: true,
  trackWatchlist: true,
  notificationsEnabled: true,
  notifySeverities: ["Critical", "Warning"],
};

/** Trims a user-entered base URL and drops a trailing slash. */
export function normalizeBaseUrl(value) {
  if (typeof value !== "string") return "";
  const trimmed = value.trim().replace(/\/+$/, "");
  if (!trimmed) return "";
  return trimmed;
}

/** `https://api.sorolens.xyz` -> `https://api.sorolens.xyz/*` */
export function baseUrlToOriginPattern(baseUrl) {
  const normalized = normalizeBaseUrl(baseUrl);
  if (!normalized) return "";
  try {
    const url = new URL(normalized);
    if (url.protocol !== "http:" && url.protocol !== "https:") return "";
    return `${url.origin}/*`;
  } catch {
    return "";
  }
}

/**
 * Placeholder identity so `X-User-ID` is never sent empty. The API ignores an
 * unsigned `X-User-ID` header (issue #518), so real identity comes from the API
 * key's bound user, not from this value.
 */
export function generateUserId() {
  const random = Math.random().toString(36).slice(2, 10);
  return `user_${Date.now()}_${random}`;
}

/** @returns {Promise<SorolensSettings>} */
export async function getSettings() {
  const [secrets, prefs] = await Promise.all([
    storageGet("local", { [LOCAL_KEYS.apiKey]: "" }),
    storageGet("sync", {
      [SYNC_KEYS.apiBaseUrl]: DEFAULT_API_BASE_URL,
      [SYNC_KEYS.network]: DEFAULT_NETWORK,
      [SYNC_KEYS.userId]: "",
      [SYNC_KEYS.showInlineButtons]: true,
      [SYNC_KEYS.trackWatchlist]: true,
      [SYNC_KEYS.notificationsEnabled]: true,
      [SYNC_KEYS.notifySeverities]: DEFAULT_SETTINGS.notifySeverities,
    }),
  ]);
  const network = String(prefs[SYNC_KEYS.network] || DEFAULT_NETWORK);
  return {
    apiKey: String(secrets[LOCAL_KEYS.apiKey] || ""),
    apiBaseUrl:
      normalizeBaseUrl(String(prefs[SYNC_KEYS.apiBaseUrl] || "")) ||
      DEFAULT_API_BASE_URL,
    network: NETWORKS.includes(network) ? network : DEFAULT_NETWORK,
    userId: String(prefs[SYNC_KEYS.userId] || ""),
    showInlineButtons: prefs[SYNC_KEYS.showInlineButtons] !== false,
    trackWatchlist: prefs[SYNC_KEYS.trackWatchlist] !== false,
    notificationsEnabled: prefs[SYNC_KEYS.notificationsEnabled] !== false,
    notifySeverities: normalizeSeverities(prefs[SYNC_KEYS.notifySeverities]),
  };
}

/** Keeps only known severity names, de-duplicated and in API order. */
export function normalizeSeverities(value) {
  if (!Array.isArray(value)) return [...DEFAULT_SETTINGS.notifySeverities];
  const wanted = new Set(value);
  return ALERT_SEVERITIES.filter((severity) => wanted.has(severity));
}

/**
 * Applies a partial settings patch, routing secrets and prefs to their area.
 * @param {Partial<SorolensSettings>} patch
 * @returns {Promise<SorolensSettings>}
 */
export async function saveSettings(patch) {
  const local = {};
  const sync = {};
  if (typeof patch.apiKey === "string") {
    local[LOCAL_KEYS.apiKey] = patch.apiKey.trim();
  }
  if (patch.apiBaseUrl !== undefined) {
    sync[SYNC_KEYS.apiBaseUrl] =
      normalizeBaseUrl(patch.apiBaseUrl) || DEFAULT_API_BASE_URL;
  }
  if (patch.network !== undefined) {
    sync[SYNC_KEYS.network] = NETWORKS.includes(patch.network)
      ? patch.network
      : DEFAULT_NETWORK;
  }
  if (patch.userId !== undefined) {
    sync[SYNC_KEYS.userId] = patch.userId.trim() || generateUserId();
  }
  if (patch.showInlineButtons !== undefined) {
    sync[SYNC_KEYS.showInlineButtons] = Boolean(patch.showInlineButtons);
  }
  if (patch.trackWatchlist !== undefined) {
    sync[SYNC_KEYS.trackWatchlist] = Boolean(patch.trackWatchlist);
  }
  if (patch.notificationsEnabled !== undefined) {
    sync[SYNC_KEYS.notificationsEnabled] = Boolean(
      patch.notificationsEnabled
    );
  }
  if (patch.notifySeverities !== undefined) {
    sync[SYNC_KEYS.notifySeverities] = normalizeSeverities(
      patch.notifySeverities
    );
  }
  const writes = [];
  if (Object.keys(local).length > 0) writes.push(storageSet("local", local));
  if (Object.keys(sync).length > 0) writes.push(storageSet("sync", sync));
  await Promise.all(writes);
  return getSettings();
}

/**
 * Returns the stored identity, creating and persisting one on first use.
 * @returns {Promise<string>}
 */
export async function ensureUserId() {
  const { userId } = await getSettings();
  if (userId) return userId;
  const generated = generateUserId();
  await storageSet("sync", { [SYNC_KEYS.userId]: generated });
  return generated;
}

/** Clears the stored API key without touching the other preferences. */
export async function clearApiKey() {
  await storageRemove("local", LOCAL_KEYS.apiKey);
}

/**
 * The export format version. Bump this when the shape of the `preferences`
 * object changes in a way an older importer cannot read; importPreferences
 * leaves current settings untouched for any version it does not recognize,
 * rather than guessing at a shape that may not match.
 */
export const PREFERENCES_EXPORT_VERSION = 1;

/**
 * Settings a portable export may carry: display and notification
 * preferences, plus which network to point at. Deliberately excludes
 * `apiKey` (a credential) and `userId` and `apiBaseUrl` (this device's
 * identity and the backend it talks to) — moving browsers should not carry
 * those along (issue #1029).
 */
const EXPORTABLE_PREFERENCE_KEYS = [
  "network",
  "showInlineButtons",
  "trackWatchlist",
  "notificationsEnabled",
  "notifySeverities",
];

/**
 * Builds a portable, versioned export of the preferences in
 * EXPORTABLE_PREFERENCE_KEYS. The result contains no account data: no API
 * key, no user ID, no API base URL.
 * @returns {Promise<{version: number, exportedAt: number, preferences: object}>}
 */
export async function exportPreferences() {
  const settings = await getSettings();
  const preferences = {};
  for (const key of EXPORTABLE_PREFERENCE_KEYS) {
    preferences[key] = settings[key];
  }
  return {
    version: PREFERENCES_EXPORT_VERSION,
    exportedAt: Date.now(),
    preferences,
  };
}

/**
 * Imports a previously exported preferences document, applying only the
 * allowed keys that are present through saveSettings — so each value is
 * normalized exactly as it would be from the options UI.
 *
 * An export at a version this importer does not recognize, or a malformed
 * document, leaves the current settings untouched and is reported back
 * rather than thrown, since a stale or corrupt export is expected input,
 * not a programming error.
 *
 * @param {unknown} data
 * @returns {Promise<{imported: boolean, reason?: string}>}
 */
export async function importPreferences(data) {
  if (!data || typeof data !== "object") {
    return { imported: false, reason: "invalid_payload" };
  }
  if (data.version !== PREFERENCES_EXPORT_VERSION) {
    return { imported: false, reason: "unsupported_version" };
  }
  const preferences = data.preferences;
  if (!preferences || typeof preferences !== "object") {
    return { imported: false, reason: "invalid_payload" };
  }

  const patch = {};
  for (const key of EXPORTABLE_PREFERENCE_KEYS) {
    if (key in preferences) patch[key] = preferences[key];
  }
  if (Object.keys(patch).length === 0) {
    return { imported: false, reason: "invalid_payload" };
  }
  await saveSettings(patch);
  return { imported: true };
}

/**
 * @typedef {object} CachedStatus
 * @property {string} contractId
 * @property {boolean} tracked
 * @property {boolean} inWatchlist
 * @property {number} checkedAt
 * @property {string} [error]
 */

/** @returns {Promise<Record<string, CachedStatus>>} */
export async function readStatusCache() {
  const stored = await storageGet("local", { [LOCAL_KEYS.statusCache]: {} });
  const cache = stored[LOCAL_KEYS.statusCache];
  return cache && typeof cache === "object" ? cache : {};
}

/** Returns the cached entry when it is still inside the TTL window. */
export function readFreshEntry(cache, contractId, now = Date.now()) {
  const entry = cache[contractId];
  if (!entry || typeof entry.checkedAt !== "number") return null;
  if (now - entry.checkedAt > STATUS_CACHE_TTL_MS) return null;
  return entry;
}

/**
 * Merges fresh entries into the cache, dropping the oldest beyond the cap.
 * @param {Record<string, CachedStatus>} cache
 * @param {CachedStatus[]} entries
 */
export async function writeStatusCache(cache, entries) {
  const now = Date.now();
  const next = { ...cache };
  for (const entry of entries) {
    const checkedAt =
      typeof entry.checkedAt === "number" ? entry.checkedAt : now;
    next[entry.contractId] = { ...entry, checkedAt };
  }
  const keys = Object.keys(next);
  if (keys.length > STATUS_CACHE_MAX_ENTRIES) {
    keys
      .sort((a, b) => (next[a].checkedAt || 0) - (next[b].checkedAt || 0))
      .slice(0, keys.length - STATUS_CACHE_MAX_ENTRIES)
      .forEach((key) => {
        delete next[key];
      });
  }
  await storageSet("local", { [LOCAL_KEYS.statusCache]: next });
  return next;
}
