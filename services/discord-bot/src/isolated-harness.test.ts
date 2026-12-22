import { describe, expect, it } from "vitest";
import { existsSync, rmSync } from "node:fs";
import { dirname, isAbsolute, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { runIsolatedBotHarness } from "./isolated-harness.js";

const BOT_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const REPO_ROOT = resolve(BOT_ROOT, "..", "..");

function isInside(baseDir: string, targetPath: string): boolean {
  const rel = relative(baseDir, targetPath);
  return rel === "" || (!rel.startsWith("..") && !isAbsolute(rel));
}

describe("isolated discord-bot harness", () => {
  it(
    "stages outside the workspace, compiles, runs representative commands offline, and cleans up",
    () => {
      const result = runIsolatedBotHarness({ sourceRoot: BOT_ROOT });

      // Stage directory must live outside the monorepo checkout and be removed after completion.
      expect(isInside(REPO_ROOT, result.stageDir)).toBe(false);
      expect(existsSync(result.stageDir)).toBe(false);

      // Build produced compiled JS output and command test suite passed offline.
      expect(result.compiledFiles).toContain("commands.js");
      expect(result.compiledFiles).toContain("assign.js");
      expect(result.commandTestsPassed).toBe(true);

      // Representative slash commands & mocked GitHub workflow succeeded with temporary storage.
      expect(result.commandSmoke.ok).toBe(true);
      expect(result.commandSmoke.dbExists).toBe(true);
      expect(isInside(REPO_ROOT, result.commandSmoke.dbPath)).toBe(false);
      expect(result.commandSmoke.whoamiReply).toContain("fixture-octocat");
      expect(result.commandSmoke.subscriptionsReply).toContain(
        "C" + "A".repeat(55)
      );
      expect(result.commandSmoke.assignedIssue).toBe(42);
      expect(result.commandSmoke.githubAdapterCalls).toEqual({
        getIssue: 1,
        listIssueComments: 1,
        addAssignee: 1,
      });

      // Source node_modules remains intact after junction/symlink cleanup.
      expect(existsSync(join(BOT_ROOT, "node_modules"))).toBe(true);
    },
    120_000
  );

  it("identifies missing local files with an actionable error and cleans up", () => {
    let capturedStageDir = "";

    expect(() =>
      runIsolatedBotHarness({
        sourceRoot: BOT_ROOT,
        mutate(stageDir) {
          capturedStageDir = stageDir;
          rmSync(join(stageDir, "src", "command-definitions.ts"));
        },
      })
    ).toThrow(/Missing local file\(s\)[\s\S]*src\/command-definitions\.ts/);

    expect(capturedStageDir).not.toBe("");
    expect(existsSync(capturedStageDir)).toBe(false);
    expect(existsSync(join(BOT_ROOT, "src", "command-definitions.ts"))).toBe(
      true
    );
    expect(existsSync(join(BOT_ROOT, "node_modules"))).toBe(true);
  });
});
