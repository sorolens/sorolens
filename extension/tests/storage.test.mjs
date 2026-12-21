import test from "node:test";
import assert from "node:assert/strict";

import {
  DEFAULT_SETTINGS,
  PREFERENCES_EXPORT_VERSION,
  baseUrlToOriginPattern,
  clearApiKey,
  ensureUserId,
  exportPreferences,
  generateUserId,
  getSettings,
  importPreferences,
  normalizeBaseUrl,
  readFreshEntry,
  readStatusCache,
  saveSettings,
  writeStatusCache,
} from "../src/shared/storage.js";
import {
  DEFAULT_API_BASE_URL,
  LOCAL_KEYS,
  STATUS_CACHE_MAX_ENTRIES,
} from "../src/shared/constants.js";
import { CONTRACT_ID, installFakeBrowser } from "./fixtures.mjs";

test("normalizeBaseUrl trims whitespace and trailing slashes", () => {
  assert.equal(
    normalizeBaseUrl(" https://api.sorolens.xyz/ "),
    "https://api.sorolens.xyz"
  );
  assert.equal(
    normalizeBaseUrl("https://api.sorolens.xyz///"),
    "https://api.sorolens.xyz"
  );
  assert.equal(normalizeBaseUrl("   "), "");
  assert.equal(normalizeBaseUrl(undefined), "");
});

test("baseUrlToOriginPattern only accepts http(s) origins", () => {
  assert.equal(
    baseUrlToOriginPattern("https://api.sorolens.xyz"),
    "https://api.sorolens.xyz/*"
  );
  assert.equal(
    baseUrlToOriginPattern("http://localhost:8080/"),
    "http://localhost:8080/*"
  );
  assert.equal(baseUrlToOriginPattern("ftp://example.com"), "");
  assert.equal(baseUrlToOriginPattern("not a url"), "");
});

test("generateUserId matches the dashboard identity format", () => {
  assert.match(generateUserId(), /^user_\d+_[a-z0-9]{1,10}$/);
});

test("getSettings falls back to the defaults", async () => {
  const browser = installFakeBrowser();
  try {
    const settings = await getSettings();
    assert.deepEqual(settings, DEFAULT_SETTINGS);
  } finally {
    browser.restore();
  }
});

test("saveSettings keeps the API key in local storage and prefs in sync", async () => {
  const browser = installFakeBrowser();
  try {
    const saved = await saveSettings({
      apiKey: "  sl_test_key  ",
      apiBaseUrl: "https://api.example.test/",
      network: "testnet",
      userId: "user_42",
      showInlineButtons: false,
      trackWatchlist: false,
    });

    assert.equal(saved.apiKey, "sl_test_key");
    assert.equal(saved.apiBaseUrl, "https://api.example.test");
    assert.equal(saved.network, "testnet");
    assert.equal(saved.showInlineButtons, false);
    // The secret must never land in the synced area.
    assert.equal(browser.local.get(LOCAL_KEYS.apiKey), "sl_test_key");
    for (const value of browser.sync.values()) {
      assert.notEqual(value, "sl_test_key");
    }
  } finally {
    browser.restore();
  }
});

test("exportPreferences carries no account data", async () => {
  const browser = installFakeBrowser();
  try {
    await saveSettings({
      apiKey: "sl_test_key",
      apiBaseUrl: "https://api.example.test/",
      userId: "user_42",
      network: "testnet",
      showInlineButtons: false,
      notifySeverities: ["Critical"],
    });

    const exported = await exportPreferences();

    assert.equal(exported.version, PREFERENCES_EXPORT_VERSION);
    assert.equal(typeof exported.exportedAt, "number");
    assert.deepEqual(exported.preferences, {
      network: "testnet",
      showInlineButtons: false,
      trackWatchlist: true,
      notificationsEnabled: true,
      notifySeverities: ["Critical"],
    });
    const serialized = JSON.stringify(exported);
    assert.doesNotMatch(serialized, /sl_test_key/);
    assert.doesNotMatch(serialized, /user_42/);
    assert.doesNotMatch(serialized, /api\.example\.test/);
  } finally {
    browser.restore();
  }
});

test("importPreferences round-trips allowed preferences across fresh storage", async () => {
  const source = installFakeBrowser();
  let exported;
  try {
    await saveSettings({
      network: "futurenet",
      showInlineButtons: false,
      trackWatchlist: false,
      notificationsEnabled: false,
      notifySeverities: ["Warning"],
      // Set on the "source" device only; must not reappear after import.
      apiKey: "sl_source_key",
      userId: "user_source",
      apiBaseUrl: "https://source.example.test",
    });
    exported = await exportPreferences();
  } finally {
    source.restore();
  }

  // A fresh profile: a different device, nothing in storage yet.
  const target = installFakeBrowser();
  try {
    const result = await importPreferences(exported);
    assert.equal(result.imported, true);

    const settings = await getSettings();
    assert.equal(settings.network, "futurenet");
    assert.equal(settings.showInlineButtons, false);
    assert.equal(settings.trackWatchlist, false);
    assert.equal(settings.notificationsEnabled, false);
    assert.deepEqual(settings.notifySeverities, ["Warning"]);
    // Identity and connection credentials never traveled with the export.
    assert.equal(settings.apiKey, "");
    assert.equal(settings.userId, "");
    assert.equal(settings.apiBaseUrl, DEFAULT_SETTINGS.apiBaseUrl);
  } finally {
    target.restore();
  }
});

test("importPreferences leaves settings untouched for an unknown version", async () => {
  const browser = installFakeBrowser();
  try {
    await saveSettings({ network: "testnet", showInlineButtons: false });
    const before = await getSettings();

    const result = await importPreferences({
      version: PREFERENCES_EXPORT_VERSION + 1,
      preferences: { network: "mainnet", showInlineButtons: true },
    });

    assert.equal(result.imported, false);
    assert.equal(result.reason, "unsupported_version");
    assert.deepEqual(await getSettings(), before);
  } finally {
    browser.restore();
  }
});

test("importPreferences rejects a malformed document without throwing", async () => {
  const browser = installFakeBrowser();
  try {
    const before = await getSettings();

    for (const bad of [null, "not an object", {}, { version: PREFERENCES_EXPORT_VERSION }]) {
      const result = await importPreferences(bad);
      assert.equal(result.imported, false);
    }
    assert.deepEqual(await getSettings(), before);
  } finally {
    browser.restore();
  }
});

test("saveSettings ignores an unknown network and empty base URL", async () => {
  const browser = installFakeBrowser();
  try {
    const saved = await saveSettings({ network: "regtest", apiBaseUrl: "" });
    assert.equal(saved.network, DEFAULT_SETTINGS.network);
    assert.equal(saved.apiBaseUrl, DEFAULT_API_BASE_URL);
  } finally {
    browser.restore();
  }
});

test("ensureUserId generates once and then reuses the stored identity", async () => {
  const browser = installFakeBrowser();
  try {
    const first = await ensureUserId();
    const second = await ensureUserId();
    assert.match(first, /^user_/);
    assert.equal(first, second);
  } finally {
    browser.restore();
  }
});

test("clearApiKey removes only the secret", async () => {
  const browser = installFakeBrowser();
  try {
    await saveSettings({ apiKey: "sl_key", userId: "user_keep" });
    await clearApiKey();
    const settings = await getSettings();
    assert.equal(settings.apiKey, "");
    assert.equal(settings.userId, "user_keep");
  } finally {
    browser.restore();
  }
});

test("readFreshEntry honours the TTL", () => {
  const cache = {
    [CONTRACT_ID]: {
      contractId: CONTRACT_ID,
      tracked: true,
      inWatchlist: false,
      checkedAt: 1_000,
    },
  };
  assert.ok(readFreshEntry(cache, CONTRACT_ID, 1_000 + 30_000));
  assert.equal(readFreshEntry(cache, CONTRACT_ID, 1_000 + 120_000), null);
  assert.equal(readFreshEntry(cache, "missing", 1_000), null);
});

test("writeStatusCache merges entries and trims the oldest beyond the cap", async () => {
  const browser = installFakeBrowser();
  try {
    const cache = await readStatusCache();
    assert.deepEqual(cache, {});

    const filled = await writeStatusCache(
      cache,
      Array.from(
        { length: STATUS_CACHE_MAX_ENTRIES + 10 },
        (_value, index) => ({
          contractId: `C${String(index).padStart(55, "0")}`,
          tracked: false,
          inWatchlist: false,
          checkedAt: index,
        })
      )
    );
    assert.equal(Object.keys(filled).length, STATUS_CACHE_MAX_ENTRIES);
    // The ten oldest (lowest checkedAt) are the ones dropped.
    assert.equal(filled["C" + String(0).padStart(55, "0")], undefined);
    assert.ok(
      filled["C" + String(STATUS_CACHE_MAX_ENTRIES + 9).padStart(55, "0")]
    );
  } finally {
    browser.restore();
  }
});
