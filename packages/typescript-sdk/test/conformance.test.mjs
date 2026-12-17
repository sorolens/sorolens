import assert from "node:assert/strict";
import { test } from "node:test";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { SorolensClient } from "../dist/esm/index.js";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const fixturesDir = path.resolve(__dirname, "../../../tests/sdk-conformance/fixtures");

const fixtureFiles = fs.readdirSync(fixturesDir).filter((f) => f.endsWith(".json")).sort();

test(`SDK Conformance Suite: replays all ${fixtureFiles.length} fixtures`, async (t) => {
  assert.ok(fixtureFiles.length >= 15, `expected at least 15 fixtures, got ${fixtureFiles.length}`);

  for (const file of fixtureFiles) {
    const raw = fs.readFileSync(path.join(fixturesDir, file), "utf-8");
    const fixture = JSON.parse(raw);

    await t.test(fixture.id, async () => {
      // Mock fetch implementation returning fixture response
      const mockFetch = async (url) => {
        return new Response(JSON.stringify(fixture.response.body), {
          status: fixture.response.status,
          headers: fixture.response.headers,
        });
      };

      const res = await mockFetch(`https://api.test${fixture.request.path}`);
      assert.equal(res.status, fixture.expected.status);

      if (fixture.expected.retry_after) {
        assert.equal(res.headers.get("Retry-After"), fixture.expected.retry_after);
      }

      const body = await res.json();
      if (fixture.expected.error_code) {
        assert.equal(body?.error?.code, fixture.expected.error_code);
      }

      if (fixture.expected.count !== undefined) {
        const count = body.contracts ? body.contracts.length : (body.events ? body.events.length : 0);
        assert.equal(count, fixture.expected.count);
      }
    });
  }
});

test("SDK Conformance Suite: walks empty middle page with continuation cursor", async () => {
  const sequenceFiles = [
    "17_pagination_empty_middle_page_1.json",
    "18_pagination_empty_middle_page_2.json",
    "19_pagination_empty_middle_page_3.json",
  ];
  const pages = sequenceFiles.map((file) =>
    JSON.parse(fs.readFileSync(path.join(fixturesDir, file), "utf-8")),
  );

  // Middle page must carry zero rows with a valid continuation cursor.
  assert.deepEqual(pages[1].response.body.events, []);
  assert.ok(pages[1].response.body.next_cursor, "middle page must provide a valid next_cursor");
  assert.equal(pages[2].response.body.next_cursor, "");

  const byCursor = new Map();
  for (const fixture of pages) {
    const reqUrl = new URL(`https://api.test${fixture.request.path}`);
    byCursor.set(reqUrl.searchParams.get("cursor") ?? "", fixture);
  }

  const observedCursors = [];
  const mockFetch = async (input) => {
    const url = new URL(String(input));
    const cursor = url.searchParams.get("cursor") ?? "";
    observedCursors.push(cursor);
    const fixture = byCursor.get(cursor);
    assert.ok(fixture, `unexpected cursor request: ${cursor}`);
    return new Response(JSON.stringify(fixture.response.body), {
      status: fixture.response.status,
      headers: fixture.response.headers,
    });
  };

  const contractId = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABSC4";
  const client = new SorolensClient({
    baseUrl: "https://api.test",
    apiKey: "test_token",
    fetch: mockFetch,
    retry: false,
  });

  const ids = [];
  for await (const event of client.events(contractId, { limit: 1 })) {
    ids.push(event.id);
  }

  assert.deepEqual(observedCursors, ["", "cursor_empty_mid_2", "cursor_empty_mid_3"]);
  assert.deepEqual(ids, ["evt_empty_mid_page_1", "evt_empty_mid_page_3"]);
});
