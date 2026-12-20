import test from "node:test";
import assert from "node:assert/strict";

import { MESSAGE } from "../src/shared/messages.js";
import { __test__, createContentController } from "../src/content/content.js";

const CONTRACT_A = "C" + "A".repeat(55);
const CONTRACT_B = "C" + "B".repeat(55);
const CONTRACT_C = "C" + "C".repeat(55);
const EXPLORER_PREFIX = "https://stellar.expert/explorer/public/contract/";

/**
 * Minimal deterministic DOM tree implementing the DOM surface used by
 * `content.js` (TreeWalker, querySelectorAll, closest, insertAdjacentElement,
 * insertBefore, remove, attributes, isConnected, nextSibling).
 */
function createFakeDom() {
  const ELEMENT_NODE = 1;
  const TEXT_NODE = 3;

  function matchesSimpleSelector(el, selector) {
    if (!el || el.nodeType !== ELEMENT_NODE) return false;
    const parts = selector.split(",").map((s) => s.trim()).filter(Boolean);
    return parts.some((part) => {
      let remaining = part;
      // Tag prefix (optional)
      const tagMatch = /^([a-zA-Z0-9-]+)/.exec(remaining);
      if (tagMatch) {
        if (el.tagName.toLowerCase() !== tagMatch[1].toLowerCase()) return false;
        remaining = remaining.slice(tagMatch[0].length);
      }
      // Class selectors
      for (const [, cls] of remaining.matchAll(/\.([a-zA-Z0-9_-]+)/g)) {
        const classes = (el.className || "").split(/\s+/).filter(Boolean);
        if (!classes.includes(cls)) return false;
      }
      // Attribute selectors: [attr] or [attr="val"] or [attr='val']
      for (const [, name, , value] of remaining.matchAll(
        /\[([a-zA-Z0-9_-]+)(?:=(["'])([^"']*)\2)?\]/g
      )) {
        if (!el.hasAttribute(name)) return false;
        if (value !== undefined && el.getAttribute(name) !== value) return false;
      }
      return true;
    });
  }

  class FakeNode {
    constructor(nodeType) {
      this.nodeType = nodeType;
      this.parentElement = null;
    }

    get isConnected() {
      let cur = this;
      while (cur) {
        if (cur === doc.documentElement) return true;
        cur = cur.parentElement;
      }
      return false;
    }

    get nextSibling() {
      if (!this.parentElement) return null;
      const list = this.parentElement.childNodes;
      const idx = list.indexOf(this);
      return idx >= 0 && idx + 1 < list.length ? list[idx + 1] : null;
    }

    remove() {
      if (!this.parentElement) return;
      const list = this.parentElement.childNodes;
      const idx = list.indexOf(this);
      if (idx >= 0) list.splice(idx, 1);
      this.parentElement = null;
    }
  }

  class FakeText extends FakeNode {
    constructor(value) {
      super(TEXT_NODE);
      this.nodeValue = String(value ?? "");
    }
  }

  class FakeElement extends FakeNode {
    constructor(tagName) {
      super(ELEMENT_NODE);
      this.tagName = tagName.toUpperCase();
      this.childNodes = [];
      this.attributes = new Map();
      this.className = "";
      this.type = "";
      this.title = "";
      this.disabled = false;
    }

    get textContent() {
      return this.childNodes
        .map((child) =>
          child.nodeType === TEXT_NODE ? child.nodeValue : child.textContent
        )
        .join("");
    }

    set textContent(value) {
      for (const child of [...this.childNodes]) child.remove();
      if (value !== "" && value !== null && value !== undefined) {
        this.append(new FakeText(value));
      }
    }

    setAttribute(name, value) {
      this.attributes.set(name, String(value));
    }

    getAttribute(name) {
      return this.attributes.has(name) ? this.attributes.get(name) : null;
    }

    hasAttribute(name) {
      return this.attributes.has(name);
    }

    removeAttribute(name) {
      this.attributes.delete(name);
    }

    append(...nodes) {
      for (const node of nodes) {
        if (!node) continue;
        if (node.parentElement) node.remove();
        node.parentElement = this;
        this.childNodes.push(node);
      }
    }

    insertBefore(newNode, referenceNode) {
      if (newNode.parentElement) newNode.remove();
      newNode.parentElement = this;
      if (!referenceNode) {
        this.childNodes.push(newNode);
        return newNode;
      }
      const idx = this.childNodes.indexOf(referenceNode);
      if (idx === -1) this.childNodes.push(newNode);
      else this.childNodes.splice(idx, 0, newNode);
      return newNode;
    }

    insertAdjacentElement(position, element) {
      if (position !== "afterend") {
        throw new Error(`Unsupported position: ${position}`);
      }
      if (!this.parentElement) return null;
      return this.parentElement.insertBefore(element, this.nextSibling);
    }

    closest(selector) {
      let cur = this;
      while (cur) {
        if (matchesSimpleSelector(cur, selector)) return cur;
        cur = cur.parentElement;
      }
      return null;
    }

    querySelectorAll(selector) {
      const results = [];
      const walk = (node) => {
        for (const child of node.childNodes) {
          if (child.nodeType === ELEMENT_NODE) {
            if (matchesSimpleSelector(child, selector)) results.push(child);
            walk(child);
          }
        }
      };
      walk(this);
      return results;
    }

    querySelector(selector) {
      return this.querySelectorAll(selector)[0] || null;
    }
  }

  const listeners = new Map();
  const doc = {
    documentElement: null,
    body: null,
    createElement(tag) {
      return new FakeElement(tag);
    },
    createTextNode(value) {
      return new FakeText(value);
    },
    createTreeWalker(root, whatToShow) {
      const nodes = [];
      const walk = (node) => {
        for (const child of node.childNodes || []) {
          if (whatToShow === 4 && child.nodeType === TEXT_NODE) {
            nodes.push(child);
          }
          if (child.nodeType === ELEMENT_NODE) walk(child);
        }
      };
      walk(root);
      let index = -1;
      return {
        nextNode() {
          index += 1;
          return index < nodes.length ? nodes[index] : null;
        },
      };
    },
    querySelectorAll(selector) {
      return doc.documentElement.querySelectorAll(selector);
    },
    querySelector(selector) {
      return doc.documentElement.querySelector(selector);
    },
    addEventListener(type, handler) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(handler);
    },
    dispatch(type, event) {
      for (const handler of listeners.get(type) || []) {
        handler(event);
      }
    },
  };

  doc.documentElement = new FakeElement("html");
  doc.body = new FakeElement("body");
  doc.documentElement.append(doc.body);
  return doc;
}

test("reusing an anchor from contract A to B removes stale button A and keeps only B actionable across repeated scans", async () => {
  const doc = createFakeDom();
  const row = doc.createElement("div");
  const anchor = doc.createElement("a");
  anchor.setAttribute("href", `${EXPLORER_PREFIX}${CONTRACT_A}`);
  anchor.textContent = CONTRACT_A;
  row.append(anchor);
  doc.body.append(row);

  const watched = new Set([CONTRACT_A]);
  const messages = [];
  const controller = createContentController({
    document: doc,
    getHref: () => `${EXPLORER_PREFIX}${CONTRACT_A}`,
    sendMessage: async (message) => {
      messages.push(message);
      if (message.type === MESSAGE.statusBatch) {
        return {
          ok: true,
          statuses: message.contractIds.map((contractId) => ({
            contractId,
            tracked: watched.has(contractId),
            inWatchlist: watched.has(contractId),
          })),
        };
      }
      if (message.type === MESSAGE.track) {
        watched.add(message.contractId);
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
      }
      return { ok: true };
    },
  });

  const getButtons = () =>
    doc.querySelectorAll(`[${__test__.UI_ATTRIBUTE}="button"]`);

  // Scan 1: anchor points to contract A.
  await controller.runScan();
  assert.equal(getButtons().length, 1);
  const buttonA = getButtons()[0];
  assert.equal(
    buttonA.getAttribute(__test__.CONTRACT_ATTRIBUTE),
    CONTRACT_A
  );
  assert.equal(buttonA.getAttribute(__test__.STATE_ATTRIBUTE), "watched");
  assert.deepEqual(controller.getLastScanIds(), [CONTRACT_A]);

  // Switch the SAME anchor element in place from contract A to contract B.
  anchor.setAttribute("href", `${EXPLORER_PREFIX}${CONTRACT_B}`);
  anchor.textContent = CONTRACT_B;

  // Run several repeated scans to ensure reconciliation and zero duplicates.
  await controller.runScan();
  const buttonB = getButtons()[0];
  await controller.runScan();
  await controller.runScan();
  await controller.runScan();

  const buttonsAfter = getButtons();
  assert.equal(
    buttonsAfter.length,
    1,
    "exactly one inline button must exist after switching A -> B and rescanning"
  );
  assert.equal(buttonA.isConnected, false, "stale button for A must be removed");
  assert.equal(
    buttonsAfter[0],
    buttonB,
    "repeated scans must keep the existing button for B without duplicate replacement"
  );
  assert.equal(
    buttonB.getAttribute(__test__.CONTRACT_ATTRIBUTE),
    CONTRACT_B
  );
  assert.equal(buttonB.getAttribute(__test__.STATE_ATTRIBUTE), "idle");
  assert.deepEqual(controller.getLastScanIds(), [CONTRACT_B]);

  // Only contract B is actionable when clicking the rendered button.
  await controller.onClick({
    target: buttonB.querySelector(".sorolens-track-btn__label"),
    preventDefault() {},
    stopPropagation() {},
  });

  const trackCalls = messages
    .filter((m) => m.type === MESSAGE.track)
    .map((m) => m.contractId);
  assert.deepEqual(trackCalls, [CONTRACT_B]);
  assert.equal(buttonB.getAttribute(__test__.STATE_ATTRIBUTE), "watched");
});

test("changing only the anchor href from A to B drops stale inner text A and leaves only B decorated", async () => {
  const doc = createFakeDom();
  const anchor = doc.createElement("a");
  anchor.setAttribute("href", `${EXPLORER_PREFIX}${CONTRACT_A}`);
  anchor.textContent = CONTRACT_A;
  doc.body.append(anchor);

  const controller = createContentController({
    document: doc,
    sendMessage: async (message) =>
      message.type === MESSAGE.statusBatch
        ? { ok: true, statuses: [] }
        : { ok: true },
  });

  await controller.runScan();
  assert.deepEqual(controller.getLastScanIds(), [CONTRACT_A]);

  // Mutate ONLY href (retaining the anchor and stale text).
  anchor.setAttribute("href", `${EXPLORER_PREFIX}${CONTRACT_B}`);
  await controller.runScan();
  await controller.runScan();

  const buttons = doc.querySelectorAll(`[${__test__.UI_ATTRIBUTE}="button"]`);
  assert.equal(buttons.length, 1);
  assert.equal(buttons[0].getAttribute(__test__.CONTRACT_ATTRIBUTE), CONTRACT_B);
  assert.deepEqual(controller.getLastScanIds(), [CONTRACT_B]);
});

test("switching A -> B -> A and A -> non-contract URL cleans up and re-decorates without stale count locks", async () => {
  const doc = createFakeDom();
  const anchor = doc.createElement("a");
  anchor.setAttribute("href", `${EXPLORER_PREFIX}${CONTRACT_A}`);
  anchor.textContent = "Contract";
  doc.body.append(anchor);

  const controller = createContentController({
    document: doc,
    sendMessage: async () => ({ ok: true, statuses: [] }),
  });

  const idsOnButtons = () =>
    doc
      .querySelectorAll(`[${__test__.UI_ATTRIBUTE}="button"]`)
      .map((b) => b.getAttribute(__test__.CONTRACT_ATTRIBUTE));

  await controller.runScan();
  assert.deepEqual(idsOnButtons(), [CONTRACT_A]);

  anchor.setAttribute("href", `${EXPLORER_PREFIX}${CONTRACT_B}`);
  await controller.runScan();
  assert.deepEqual(idsOnButtons(), [CONTRACT_B]);

  // Round-trip back to A must work cleanly.
  anchor.setAttribute("href", `${EXPLORER_PREFIX}${CONTRACT_A}`);
  await controller.runScan();
  assert.deepEqual(idsOnButtons(), [CONTRACT_A]);

  // Switching to a non-contract URL removes the stale button altogether.
  anchor.setAttribute("href", "https://stellar.expert/explorer/public/account/GABC");
  await controller.runScan();
  assert.deepEqual(idsOnButtons(), []);
  assert.deepEqual(controller.getLastScanIds(), []);
});

test("sibling anchors reconcile independently and stray cloned buttons are removed", async () => {
  const doc = createFakeDom();
  const container = doc.createElement("div");
  const anchor1 = doc.createElement("a");
  anchor1.setAttribute("href", `${EXPLORER_PREFIX}${CONTRACT_A}`);
  anchor1.textContent = "First";
  const anchor2 = doc.createElement("a");
  anchor2.setAttribute("href", `${EXPLORER_PREFIX}${CONTRACT_B}`);
  anchor2.textContent = "Second";
  container.append(anchor1, anchor2);
  doc.body.append(container);

  const controller = createContentController({
    document: doc,
    sendMessage: async () => ({ ok: true, statuses: [] }),
  });

  await controller.runScan();
  const initialButtons = doc.querySelectorAll(
    `[${__test__.UI_ATTRIBUTE}="button"]`
  );
  assert.deepEqual(
    initialButtons.map((b) => b.getAttribute(__test__.CONTRACT_ATTRIBUTE)),
    [CONTRACT_A, CONTRACT_B]
  );
  const buttonB = initialButtons[1];

  // Inject a stray cloned button (simulating SPA DOM cloning) and switch anchor1 A -> C.
  const stray = __test__.createButton(CONTRACT_A, doc);
  container.append(stray);
  anchor1.setAttribute("href", `${EXPLORER_PREFIX}${CONTRACT_C}`);

  await controller.runScan();
  const afterButtons = doc.querySelectorAll(
    `[${__test__.UI_ATTRIBUTE}="button"]`
  );
  assert.deepEqual(
    afterButtons.map((b) => b.getAttribute(__test__.CONTRACT_ATTRIBUTE)),
    [CONTRACT_C, CONTRACT_B]
  );
  assert.equal(stray.isConnected, false, "stray duplicate button must be removed");
  assert.equal(afterButtons[1], buttonB, "untouched sibling anchor keeps its button");
});

test("MutationObserver watches href and characterData changes while ignoring our own button mutations", async () => {
  const doc = createFakeDom();
  const anchor = doc.createElement("a");
  anchor.setAttribute("href", `${EXPLORER_PREFIX}${CONTRACT_A}`);
  anchor.textContent = "Contract";
  doc.body.append(anchor);

  let observerCallback = null;
  let observedOptions = null;
  const scheduled = [];

  class FakeMutationObserver {
    constructor(cb) {
      observerCallback = cb;
    }
    observe(_target, options) {
      observedOptions = options;
    }
  }

  const controller = createContentController({
    document: doc,
    window: {
      setTimeout(fn) {
        scheduled.push(fn);
        return scheduled.length;
      },
    },
    MutationObserver: FakeMutationObserver,
    getBrowserApi: () => ({
      runtime: {
        onMessage: { addListener() {} },
      },
    }),
    sendMessage: async (message) => {
      if (message.type === MESSAGE.getSettings) {
        return { ok: true, settings: { showInlineButtons: true } };
      }
      if (message.type === MESSAGE.statusBatch) {
        return { ok: true, statuses: [] };
      }
      return { ok: true };
    },
  });

  await controller.start();
  assert.equal(observedOptions.attributes, true);
  assert.deepEqual(observedOptions.attributeFilter, ["href"]);
  assert.equal(observedOptions.characterData, true);
  assert.equal(observedOptions.childList, true);
  assert.equal(observedOptions.subtree, true);

  const buttonA = doc.querySelector(`[${__test__.UI_ATTRIBUTE}="button"]`);
  assert.equal(buttonA.getAttribute(__test__.CONTRACT_ATTRIBUTE), CONTRACT_A);

  // Own UI mutations must be ignored so they do not schedule rescans.
  assert.equal(
    __test__.isOwnMutation({ type: "childList", addedNodes: [buttonA], removedNodes: [] }),
    true
  );
  assert.equal(
    __test__.isOwnMutation({
      type: "characterData",
      target: { parentElement: buttonA.querySelector(".sorolens-track-btn__label") },
    }),
    true
  );
  observerCallback([
    { type: "childList", addedNodes: [buttonA], removedNodes: [] },
  ]);
  assert.equal(scheduled.length, 0);

  // An href attribute change on the anchor is NOT our own mutation and triggers a rescan.
  anchor.setAttribute("href", `${EXPLORER_PREFIX}${CONTRACT_B}`);
  const hrefRecord = {
    type: "attributes",
    attributeName: "href",
    target: anchor,
  };
  assert.equal(__test__.isOwnMutation(hrefRecord), false);
  observerCallback([hrefRecord]);
  assert.equal(scheduled.length, 1);

  // Flush debounced rescan -> only B remains.
  scheduled.shift()();
  await Promise.resolve();

  const buttons = doc.querySelectorAll(`[${__test__.UI_ATTRIBUTE}="button"]`);
  assert.equal(buttons.length, 1);
  assert.equal(buttons[0].getAttribute(__test__.CONTRACT_ATTRIBUTE), CONTRACT_B);
  assert.equal(buttonA.isConnected, false);
});
