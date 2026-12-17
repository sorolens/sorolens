import test from "node:test";
import assert from "node:assert/strict";
import { existsSync, readdirSync, rmSync } from "node:fs";
import { dirname, isAbsolute, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { runIsolatedBuildSmoke } from "../scripts/smoke-isolated.mjs";

const EXTENSION_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const REPO_ROOT = resolve(EXTENSION_ROOT, "..");

function isInside(baseDir, targetPath) {
  const rel = relative(baseDir, targetPath);
  return rel === "" || (!rel.startsWith("..") && !isAbsolute(rel));
}

function snapshotDist(dir) {
  if (!existsSync(dir)) return null;
  return readdirSync(dir).sort();
}

test("Chrome and Firefox builds succeed from an isolated directory outside the repo", () => {
  const distBefore = snapshotDist(join(EXTENSION_ROOT, "dist"));
  const { stageDir, results } = runIsolatedBuildSmoke({
    sourceRoot: EXTENSION_ROOT,
  });

  // Staging directory must have lived outside the repository checkout and be cleaned up.
  assert.equal(
    isInside(REPO_ROOT, stageDir),
    false,
    `expected stageDir (${stageDir}) to be outside repo (${REPO_ROOT})`
  );
  assert.equal(
    existsSync(stageDir),
    false,
    `expected stageDir (${stageDir}) to be cleaned up`
  );

  // Source checkout must stay clean.
  assert.deepEqual(snapshotDist(join(EXTENSION_ROOT, "dist")), distBefore);

  assert.deepEqual(
    results.map((r) => r.target),
    ["chrome", "firefox"]
  );

  for (const result of results) {
    assert.ok(
      result.checkedPaths.includes("src/background/service-worker.js"),
      `${result.target} build should verify background service worker`
    );
    assert.ok(
      result.checkedPaths.includes("src/content/loader.js"),
      `${result.target} build should verify content script loader`
    );
    assert.ok(
      result.checkedPaths.includes("src/content/content.js"),
      `${result.target} build should verify dynamically imported content module`
    );
    assert.ok(
      result.checkedPaths.includes("src/popup/popup.html"),
      `${result.target} build should verify popup HTML entry point`
    );
    assert.ok(
      result.checkedPaths.includes("src/options/options.html"),
      `${result.target} build should verify options HTML entry point`
    );
    assert.ok(
      result.checkedPaths.includes("src/icons/icon-48.png"),
      `${result.target} build should verify icon assets`
    );
  }
});

test("deliberately missing manifest fixture asset fails with an actionable error and cleans up", () => {
  const distBefore = snapshotDist(join(EXTENSION_ROOT, "dist"));
  let capturedStageDir = "";

  assert.throws(
    () =>
      runIsolatedBuildSmoke({
        sourceRoot: EXTENSION_ROOT,
        mutate(stageDir) {
          capturedStageDir = stageDir;
          rmSync(join(stageDir, "src", "icons", "icon-48.png"));
        },
      }),
    (err) => {
      assert.match(err.message, /chrome/i);
      assert.match(err.message, /src\/icons\/icon-48\.png/);
      assert.match(err.message, /missing asset/i);
      return true;
    }
  );

  assert.ok(capturedStageDir, "expected mutate callback to observe stageDir");
  assert.equal(
    existsSync(capturedStageDir),
    false,
    `expected failed run stageDir (${capturedStageDir}) to be cleaned up`
  );
  assert.deepEqual(snapshotDist(join(EXTENSION_ROOT, "dist")), distBefore);
  assert.equal(
    existsSync(join(EXTENSION_ROOT, "src", "icons", "icon-48.png")),
    true,
    "source checkout asset must remain untouched"
  );
});

test("deliberately missing HTML-referenced asset fails with an actionable error and cleans up", () => {
  let capturedStageDir = "";

  assert.throws(
    () =>
      runIsolatedBuildSmoke({
        sourceRoot: EXTENSION_ROOT,
        mutate(stageDir) {
          capturedStageDir = stageDir;
          rmSync(join(stageDir, "src", "popup", "popup.js"));
        },
      }),
    (err) => {
      assert.match(err.message, /src\/popup\/popup\.html/);
      assert.match(err.message, /popup\.js/);
      assert.match(err.message, /missing asset/i);
      return true;
    }
  );

  assert.ok(capturedStageDir);
  assert.equal(existsSync(capturedStageDir), false);
});
