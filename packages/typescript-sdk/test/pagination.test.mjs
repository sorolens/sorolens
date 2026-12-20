import assert from "node:assert/strict";
import { test } from "node:test";
import { SorolensClient } from "../dist/esm/index.js";

// Serves rows keyed by request cursor; `next` maps each cursor to the next one.
function walkClient(key, next, requested) {
  return new SorolensClient({
    baseUrl: "https://api.test",
    retry: false,
    fetch: async (input) => {
      const cursor = new URL(String(input)).searchParams.get("cursor") ?? "";
      requested.push(cursor);
      assert.ok(requested.length <= 10, "pagination did not terminate");
      return new Response(JSON.stringify({ [key]: [{ at: cursor }], next_cursor: next[cursor] }), {
        headers: { "content-type": "application/json" },
      });
    },
  });
}

async function collect(iterator, rows = []) {
  for await (const row of iterator) rows.push(row.at);
  return rows;
}

const walks = {
  contracts: (client, params) => client.contracts(params),
  events: (client, params) => client.events("C1", params),
  invocations: (client, params) => client.invocations("C1", params),
};

for (const [key, walk] of Object.entries(walks)) {
  test(`${key}: A to B to A fails before refetching A`, async () => {
    const requested = [];
    const client = walkClient(key, { A: "B", B: "A" }, requested);
    const rows = [];
    await assert.rejects(collect(walk(client, { cursor: "A" }), rows), /cursor "A" twice/);
    assert.deepEqual(requested, ["A", "B"]);
    assert.deepEqual(rows, ["A", "B"]);
  });

  test(`${key}: a cycle without an initial cursor is detected`, async () => {
    const requested = [];
    const client = walkClient(key, { "": "A", A: "B", B: "A" }, requested);
    await assert.rejects(collect(walk(client)), /cursor "A" twice/);
    assert.deepEqual(requested, ["", "A", "B"]);
  });

  test(`${key}: independent walks remain independent`, async () => {
    const client = walkClient(key, { "": "A", A: "" }, []);
    const [first, second] = await Promise.all([collect(walk(client)), collect(walk(client))]);
    assert.deepEqual(first, ["", "A"]);
    assert.deepEqual(second, ["", "A"]);
    assert.deepEqual(await collect(walk(client)), ["", "A"]);
  });
}
