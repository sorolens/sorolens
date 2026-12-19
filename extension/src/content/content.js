// Page-side injection: find contract IDs on Stellar explorers and render a
// "Track on Sorolens" button next to them.
//
// Design notes:
// * Buttons are inserted *after* the matched text node or link, never by
//   rewriting the page's text nodes. Explorer UIs are React apps, and mutating
//   their text nodes would fight hydration and re-renders.
// * Everything the script inserts carries `data-sorolens-ui`, so the
//   MutationObserver can tell its own mutations apart and stop rescanning.
// * Decorations are reconciled by reference node on every scan so reused SPA
//   links replace stale buttons instead of accumulating duplicates.
// * All network work happens in the service worker (see ../background).

import {
  CONTRACT_ID_LENGTH,
  CONTENT,
  PRODUCT_NAME,
} from "../shared/constants.js";
import {
  contractIdFromUrl,
  findContractIds,
  shortenContractId,
} from "../shared/contract-id.js";
import { MESSAGE } from "../shared/messages.js";
import { getBrowserApi } from "../shared/browser.js";

const UI_ATTRIBUTE = "data-sorolens-ui";
const CONTRACT_ATTRIBUTE = "data-sorolens-contract";
const STATE_ATTRIBUTE = "data-sorolens-state";
const BUTTON_SELECTOR = `[${UI_ATTRIBUTE}="button"]`;

const ELEMENT_NODE = 1;
const TEXT_NODE = 3;
const SHOW_TEXT = 4;

/** Elements whose text must never be decorated. */
const SKIP_SELECTOR = [
  "script",
  "style",
  "noscript",
  "textarea",
  "input",
  "select",
  "option",
  "svg",
  "[contenteditable='true']",
  `[${UI_ATTRIBUTE}]`,
].join(",");

/** Upper bound on text nodes visited per scan, to keep big pages responsive. */
const MAX_TEXT_NODES = 20000;

/** True when a node belongs to our own injected UI. */
function isOwnNode(node) {
  if (!node || node.nodeType !== ELEMENT_NODE) return false;
  if (typeof node.hasAttribute === "function" && node.hasAttribute(UI_ATTRIBUTE)) {
    return true;
  }
  return Boolean(
    typeof node.closest === "function" && node.closest(`[${UI_ATTRIBUTE}]`)
  );
}

/** True when a mutation record only touches our own UI, or nothing relevant. */
function isOwnMutation(record) {
  if (!record) return true;
  if (record.type === "attributes") {
    return isOwnNode(record.target);
  }
  if (record.type === "characterData") {
    return isOwnNode(record.target && record.target.parentElement);
  }
  const nodes = [
    ...Array.from(record.addedNodes || []),
    ...Array.from(record.removedNodes || []),
  ];
  if (nodes.length === 0) return true;
  return nodes.every(isOwnNode);
}

/** True when the element may have UI inserted around it. */
function isScannable(element) {
  if (!element || !element.isConnected) return false;
  return !element.closest(SKIP_SELECTOR);
}

/** Extracts a contract ID from an anchor's `href` attribute, if present. */
function linkContractId(link) {
  if (!link || typeof link.getAttribute !== "function") return null;
  const href = link.getAttribute("href") || "";
  if (!href.includes("contract") && !href.includes("C")) return null;
  return contractIdFromUrl(href);
}

/**
 * Applies a visual state, keeping the label and tooltip in sync.
 * @param {HTMLButtonElement} button
 * @param {"idle" | "pending" | "watched" | "indexed" | "error"} state
 * @param {string} [detail] tooltip override
 */
function setButtonState(button, state, detail) {
  button.setAttribute(STATE_ATTRIBUTE, state);
  const label = button.querySelector(".sorolens-track-btn__label");
  const contractId = button.getAttribute(CONTRACT_ATTRIBUTE) || "";
  const short = shortenContractId(contractId);

  switch (state) {
    case "pending":
      button.disabled = true;
      if (label) label.textContent = "Tracking…";
      button.title = `Contacting ${PRODUCT_NAME}…`;
      break;
    case "watched":
      button.disabled = false;
      if (label) label.textContent = "Tracked";
      button.title = detail || `Tracked on ${PRODUCT_NAME} — click to remove`;
      break;
    case "indexed":
      button.disabled = false;
      if (label) label.textContent = "Track";
      button.title =
        detail ||
        `${short} is indexed on ${PRODUCT_NAME} — add it to your watchlist`;
      break;
    case "error":
      button.disabled = false;
      if (label) label.textContent = "Retry";
      button.title = detail || "Tracking failed — click to retry";
      break;
    default:
      button.disabled = false;
      if (label) label.textContent = "Track";
      button.title = detail || `Track ${short} on ${PRODUCT_NAME}`;
      break;
  }
}

/** Creates the inline button for a contract ID. */
function createButton(contractId, doc = document) {
  const button = doc.createElement("button");
  button.type = "button";
  button.className = "sorolens-track-btn";
  button.setAttribute(UI_ATTRIBUTE, "button");
  button.setAttribute(CONTRACT_ATTRIBUTE, contractId);
  button.setAttribute(STATE_ATTRIBUTE, "idle");
  button.title = `Track ${shortenContractId(contractId)} on ${PRODUCT_NAME}`;

  const icon = doc.createElement("span");
  icon.className = "sorolens-track-btn__icon";
  icon.setAttribute("aria-hidden", "true");
  icon.textContent = "◎";

  const label = doc.createElement("span");
  label.className = "sorolens-track-btn__label";
  label.textContent = "Track";

  button.append(icon, label);
  return button;
}

/**
 * Creates a content-script controller bound to a document and messaging layer.
 * Exported so unit tests can exercise link reuse, stale-button cleanup and
 * repeated scans deterministically without requiring a browser.
 *
 * @param {object} [deps]
 */
export function createContentController(deps = {}) {
  const getDoc = () => deps.document || globalThis.document;
  const getWin = () => deps.window || globalThis.window || globalThis;
  const getHref =
    deps.getHref ||
    (() => (globalThis.location && globalThis.location.href) || "");
  const getApi = deps.getBrowserApi || getBrowserApi;

  /** @type {{ showInlineButtons: boolean }} */
  let settings = { showInlineButtons: true };

  /**
   * Active decorations keyed by the anchor or text node they follow.
   * @type {Map<Node, { button: HTMLButtonElement, reference: Node, contractId: string }>}
   */
  const decorationsByReference = new Map();

  let lastScanIds = [];
  let scanTimer = null;

  /** Promise wrapper for `runtime.sendMessage` that never rejects. */
  const sendMessage =
    deps.sendMessage ||
    function sendRuntime(message) {
      return new Promise((resolve) => {
        let settled = false;
        const done = (value) => {
          if (!settled) {
            settled = true;
            resolve(value);
          }
        };
        try {
          const api = getApi();
          const maybe = api.runtime.sendMessage(message, (response) => {
            done(api.runtime.lastError ? null : response);
          });
          if (maybe && typeof maybe.then === "function") {
            maybe.then(done, () => done(null));
          }
        } catch {
          done(null);
        }
      });
    };

  /** Removes a tracked decoration cleanly from the DOM and internal map. */
  function removeDecoration(reference) {
    const existing = decorationsByReference.get(reference);
    if (!existing) return;
    if (existing.button && typeof existing.button.remove === "function") {
      existing.button.remove();
    }
    decorationsByReference.delete(reference);
  }

  /**
   * Inserts a button immediately after `reference` (a text node or an element).
   * Text nodes cannot use `insertAdjacentElement`, so they take the
   * `insertBefore` path against their parent.
   */
  function insertButtonAfter(reference, contractId) {
    const doc = getDoc();
    const container = reference && reference.parentElement;
    if (!container || !isScannable(container)) return false;

    const existing = decorationsByReference.get(reference);
    if (existing) {
      if (
        existing.contractId === contractId &&
        existing.button.isConnected &&
        existing.button.parentElement === container &&
        reference.nextSibling === existing.button
      ) {
        return false;
      }
      removeDecoration(reference);
    }

    let count = 0;
    for (const decoration of decorationsByReference.values()) {
      if (decoration.contractId === contractId && decoration.button.isConnected) {
        count += 1;
      }
    }
    if (count >= CONTENT.maxButtonsPerId) return false;

    const button = createButton(contractId, doc);
    if (
      reference.nodeType === TEXT_NODE ||
      typeof reference.insertAdjacentElement !== "function"
    ) {
      container.insertBefore(button, reference.nextSibling);
    } else {
      reference.insertAdjacentElement("afterend", button);
    }
    decorationsByReference.set(reference, { button, reference, contractId });
    return true;
  }

  /**
   * Walks the page for contract IDs.
   * When a text node sits inside an `<a href>` whose destination already
   * identifies a contract, the link's `href` is treated as authoritative so
   * stale inner text cannot re-introduce the previous contract ID.
   *
   * @returns {{ ids: string[], anchors: Map<string, Node> }}
   */
  function scanPage() {
    const doc = getDoc();
    const ids = new Set();
    const anchors = new Map();
    const root = doc && (doc.body || doc.documentElement);
    if (!root) return { ids: [], anchors };

    const showText =
      typeof NodeFilter !== "undefined" ? NodeFilter.SHOW_TEXT : SHOW_TEXT;
    const walker = doc.createTreeWalker(root, showText);
    let node = walker.nextNode();
    let visited = 0;

    while (
      node &&
      visited < MAX_TEXT_NODES &&
      ids.size < CONTENT.maxDecoratedIds
    ) {
      visited += 1;
      const parent = node.parentElement;
      const value = node.nodeValue || "";
      if (parent && isScannable(parent)) {
        const link = parent.closest("a");
        const hrefId = link ? linkContractId(link) : null;
        if (hrefId) {
          if (!ids.has(hrefId) && ids.size < CONTENT.maxDecoratedIds) {
            ids.add(hrefId);
            anchors.set(hrefId, link);
          }
          node = walker.nextNode();
          continue;
        }
        if (value.length >= CONTRACT_ID_LENGTH) {
          for (const id of findContractIds(value)) {
            if (ids.size >= CONTENT.maxDecoratedIds) break;
            ids.add(id);
            if (anchors.has(id)) continue;
            // Inside a link, decorate after the link so the injected button is
            // not a nested interactive element.
            anchors.set(id, link || node);
          }
        }
      }
      node = walker.nextNode();
    }

    for (const link of doc.querySelectorAll("a[href]")) {
      if (ids.size >= CONTENT.maxDecoratedIds) break;
      if (!isScannable(link)) continue;
      const id = linkContractId(link);
      if (!id) continue;
      ids.add(id);
      if (!anchors.has(id)) anchors.set(id, link);
    }

    const found = [...ids].slice(0, CONTENT.maxDecoratedIds);
    return { ids: found, anchors };
  }

  /**
   * Reconciles inline buttons against the latest scan:
   * - removes buttons whose anchor disappeared, stopped matching a contract,
   *   or switched to a different contract ID
   * - preserves existing matching buttons without duplicate decoration
   * - inserts buttons for newly discovered or rebound anchors
   * - cleans up any stray/cloned button elements not owned by a live anchor
   *
   * @param {Map<string, Node>} anchors
   * @param {string[]} ids
   */
  function reconcileDecorations(anchors, ids) {
    const doc = getDoc();
    /** reference node -> desired contractId */
    const desiredByReference = new Map();
    for (const id of ids) {
      const reference = anchors.get(id);
      if (reference && !desiredByReference.has(reference)) {
        desiredByReference.set(reference, id);
      }
    }

    // 1. Remove stale, detached, misplaced or rebound decorations.
    for (const [reference, decoration] of [...decorationsByReference.entries()]) {
      const desiredId = desiredByReference.get(reference);
      const stillValid =
        Boolean(desiredId) &&
        desiredId === decoration.contractId &&
        Boolean(reference.isConnected) &&
        Boolean(decoration.button.isConnected) &&
        decoration.button.parentElement === reference.parentElement &&
        reference.nextSibling === decoration.button;
      if (!stillValid) {
        removeDecoration(reference);
      }
    }

    // 2. Ensure every desired reference has its matching button.
    for (const [reference, id] of desiredByReference.entries()) {
      try {
        insertButtonAfter(reference, id);
      } catch {
        // Detached nodes during SPA navigation are expected; skip quietly.
      }
    }

    // 3. Remove any stray/cloned buttons not backed by an active decoration.
    const liveButtons = new Set(
      [...decorationsByReference.values()].map((d) => d.button)
    );
    for (const button of doc.querySelectorAll(BUTTON_SELECTOR)) {
      if (!liveButtons.has(button)) {
        button.remove();
      }
    }
  }

  /** Fetches statuses for the IDs on the page and reflects them on the buttons. */
  async function refreshButtonStates(ids) {
    if (ids.length === 0) return;
    const doc = getDoc();
    const response = await sendMessage({
      type: MESSAGE.statusBatch,
      contractIds: ids,
    });
    if (!response || !response.ok || !Array.isArray(response.statuses)) return;
    for (const status of response.statuses) {
      const buttons = doc.querySelectorAll(
        `${BUTTON_SELECTOR}[${CONTRACT_ATTRIBUTE}="${status.contractId}"]`
      );
      for (const button of buttons) {
        if (button.getAttribute(STATE_ATTRIBUTE) === "pending") continue;
        if (status.inWatchlist) {
          setButtonState(button, "watched");
        } else if (status.tracked) {
          setButtonState(button, "indexed", status.error);
        } else {
          setButtonState(button, "idle", status.error);
        }
      }
    }
  }

  /** Click handling for every injected button, delegated at the document level. */
  async function onClick(event) {
    const target = event && event.target;
    const button =
      target && typeof target.closest === "function"
        ? target.closest(BUTTON_SELECTOR)
        : null;
    if (!button) return;
    if (typeof event.preventDefault === "function") event.preventDefault();
    if (typeof event.stopPropagation === "function") event.stopPropagation();

    const contractId = button.getAttribute(CONTRACT_ATTRIBUTE);
    if (!contractId) return;

    if (button.getAttribute(STATE_ATTRIBUTE) === "watched") {
      setButtonState(button, "pending");
      const response = await sendMessage({ type: MESSAGE.untrack, contractId });
      if (
        !button.isConnected ||
        button.getAttribute(CONTRACT_ATTRIBUTE) !== contractId
      ) {
        return;
      }
      if (response && response.ok) {
        setButtonState(button, "idle");
      } else {
        setButtonState(button, "error", response && response.error);
      }
      return;
    }

    setButtonState(button, "pending");
    const response = await sendMessage({ type: MESSAGE.track, contractId });
    if (
      !button.isConnected ||
      button.getAttribute(CONTRACT_ATTRIBUTE) !== contractId
    ) {
      return;
    }
    if (!response || !response.ok) {
      setButtonState(button, "error", response && response.error);
      return;
    }
    const warnings = (response.outcome && response.outcome.warnings) || [];
    const inWatchlist = Boolean(response.status && response.status.inWatchlist);
    if (inWatchlist) {
      setButtonState(button, "watched", warnings.join(" ") || undefined);
    } else {
      setButtonState(
        button,
        "indexed",
        warnings.join(" ") || "Registered for indexing — watchlist add failed"
      );
    }
  }

  /** Reports the IDs on this page to the service worker (badge + popup). */
  function report(ids) {
    lastScanIds = ids;
    void sendMessage({
      type: MESSAGE.scanResult,
      contractIds: ids,
      url: getHref(),
    });
  }

  /** Removes every injected button; used when inline buttons are turned off. */
  function removeButtons() {
    const doc = getDoc();
    for (const button of doc.querySelectorAll(BUTTON_SELECTOR)) {
      button.remove();
    }
    decorationsByReference.clear();
  }

  /** Runs one scan cycle: collect, reconcile/decorate, report, refresh states. */
  function runScan() {
    const { ids, anchors } = scanPage();
    if (settings.showInlineButtons) {
      reconcileDecorations(anchors, ids);
    } else {
      removeButtons();
    }
    report(ids);
    return refreshButtonStates(ids);
  }

  /** Debounced rescan used by the MutationObserver. */
  function scheduleRescan() {
    if (scanTimer !== null) return;
    const win = getWin();
    scanTimer = win.setTimeout(() => {
      scanTimer = null;
      void runScan();
    }, CONTENT.rescanDebounceMs);
  }

  /** Refreshes settings from the service worker. */
  async function loadSettings() {
    const response = await sendMessage({ type: MESSAGE.getSettings });
    if (response && response.ok && response.settings) {
      settings = {
        showInlineButtons: response.settings.showInlineButtons !== false,
      };
    }
  }

  /** Entry point, called by the classic loader (src/content/loader.js). */
  async function start() {
    const doc = getDoc();
    const api = getApi();
    await loadSettings();

    doc.addEventListener("click", (event) => void onClick(event), true);

    api.runtime.onMessage.addListener((message, _sender, sendResponse) => {
      if (!message || typeof message.type !== "string") return undefined;
      if (message.type === MESSAGE.getDetected) {
        sendResponse({ contractIds: lastScanIds, url: getHref() });
        return undefined;
      }
      if (message.type === MESSAGE.rescan) {
        void loadSettings().then(() => {
          if (!settings.showInlineButtons) removeButtons();
          void runScan();
        });
        sendResponse({ ok: true });
        return undefined;
      }
      return undefined;
    });

    void runScan();

    const ObserverCtor = deps.MutationObserver || globalThis.MutationObserver;
    if (typeof ObserverCtor === "function" && doc.documentElement) {
      const observer = new ObserverCtor((records) => {
        if (records.every(isOwnMutation)) return;
        scheduleRescan();
      });
      observer.observe(doc.documentElement, {
        childList: true,
        subtree: true,
        attributes: true,
        attributeFilter: ["href"],
        characterData: true,
      });
    }
  }

  return {
    start,
    scanPage,
    decorate: reconcileDecorations,
    reconcileDecorations,
    insertButtonAfter,
    refreshButtonStates,
    removeButtons,
    runScan,
    onClick,
    loadSettings,
    getLastScanIds: () => [...lastScanIds],
    getDecorations: () => decorationsByReference,
  };
}

let defaultController = null;

function getDefaultController() {
  if (!defaultController) {
    defaultController = createContentController();
  }
  return defaultController;
}

/** Entry point, called by the classic loader (src/content/loader.js). */
export async function start() {
  return getDefaultController().start();
}

/** Exposed for the unit tests. */
export const __test__ = {
  createContentController,
  scanPage: () => getDefaultController().scanPage(),
  decorate: (anchors, ids) => getDefaultController().decorate(anchors, ids),
  reconcileDecorations: (anchors, ids) =>
    getDefaultController().reconcileDecorations(anchors, ids),
  insertButtonAfter: (reference, contractId) =>
    getDefaultController().insertButtonAfter(reference, contractId),
  setButtonState,
  createButton,
  isOwnMutation,
  linkContractId,
  UI_ATTRIBUTE,
  CONTRACT_ATTRIBUTE,
  STATE_ATTRIBUTE,
};
