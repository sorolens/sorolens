import assert from "node:assert/strict";
import { test } from "node:test";
import { createRequire } from "node:module";
import { createPoller } from "@sorolens/sdk";
import { MockSorolensClient } from "@sorolens/sdk/testing";

test("the CommonJS entry points keep mocks separate", () => {
  const require = createRequire(import.meta.url);
  assert.equal(typeof require("@sorolens/sdk").createPoller, "function");
  assert.equal(require("@sorolens/sdk").MockSorolensClient, undefined);
  assert.equal(typeof require("@sorolens/sdk/testing").MockSorolensClient, "function");
});

test("queued results take priority over defaults and retain call history", async () => {
  const client = new MockSorolensClient();
  const page = { items: [{ id: 1 }], nextCursor: "second" };
  client.mockListEvents.mockResolvedValueOnce(page).mockRejectedValueOnce(new Error("offline"))
    .mockImplementation(async () => ({ items: [] }));
  assert.deepEqual(await client.listContractEvents("C"), page);
  await assert.rejects(client.listEvents("C", { cursor: "second" }), /offline/);
  assert.deepEqual(await client.listEvents("D"), { items: [] });
  assert.deepEqual(client.mockListEvents.calls, [["C"], ["C", { cursor: "second" }], ["D"]]);
  await assert.rejects(client.listContracts(), /no response queued/);
  client.mockGlobalStats.mockResolvedValueOnce({ count: 1 });
  client.reset();
  assert.deepEqual(client.mockListEvents.calls, []);
  await assert.rejects(client.getGlobalStats(), /no response queued/);
  await assert.rejects(client.listEvents("C"), /no response queued/);
});

test("polling validates the interval", () => {
  for (const intervalMs of [0, -1, Infinity, NaN]) {
    assert.throws(() => createPoller(async () => 1, { intervalMs }), RangeError);
  }
});

test("polling skips busy ticks, delivers after stop and ignores results after disposal", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const results = [];
  let finish, calls = 0;
  const poller = createPoller(() => {
    calls++;
    return new Promise(resolve => { finish = resolve; });
  }, { intervalMs: 10, onData: value => results.push(value), onError: assert.fail });
  poller.start();
  poller.start();
  assert.equal(calls, 0);
  t.mock.timers.tick(30);
  assert.equal(calls, 1);
  poller.stop();
  assert.equal(poller.isRunning, false);
  finish(1);
  await Promise.resolve();
  assert.deepEqual(results, [1]);
  poller.start();
  t.mock.timers.tick(10);
  assert.equal(calls, 2);
  poller.dispose();
  finish(2);
  await Promise.resolve();
  poller.start();
  assert.equal(poller.isRunning, false);
  assert.deepEqual(results, [1]);
});

test("the default five-second poll recovers after a rejected request", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const client = new MockSorolensClient();
  client.mockGlobalStats.mockRejectedValueOnce("offline").mockResolvedValueOnce({ count: 2 });
  const results = [];
  const poller = createPoller(client.globalStats, {
    onData: data => results.push(data.count),
    onError: error => results.push(error.message),
  });
  poller.start();
  t.mock.timers.tick(4999);
  assert.equal(client.mockGlobalStats.calls.length, 0);
  t.mock.timers.tick(1);
  await Promise.resolve();
  t.mock.timers.tick(5000);
  await Promise.resolve();
  poller.dispose();
  assert.deepEqual(results, ["offline", 2]);
});
