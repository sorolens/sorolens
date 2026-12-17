/**
 * Offline isolated build and command test harness for `@sorolens/discord-bot`.
 *
 * Stages only the bot's own package files into a temporary directory outside
 * the monorepo checkout, validates local file boundaries (no parent-path
 * source imports and no missing local files), links current dependencies,
 * compiles with `tsc`, runs the bot's command unit tests, and executes a
 * representative slash command + GitHub assignment workflow from the compiled
 * `dist/` output using temporary SQLite storage, fixture config, and mocked
 * Discord and GitHub adapters (no live network connections or command
 * registration).
 */

import { execFileSync } from "node:child_process";
import {
  cpSync,
  existsSync,
  lstatSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
  rmdirSync,
  statSync,
  symlinkSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, isAbsolute, join, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const DEFAULT_PACKAGE_ROOT = resolve(
  dirname(fileURLToPath(import.meta.url)),
  ".."
);

/** Files copied into the isolated staging directory (no dist/, data/, or .env). */
export const STAGED_ENTRIES = [
  "package.json",
  "tsconfig.json",
  "src",
] as const;

/** Core local files required for the standalone bot to compile and run commands. */
export const REQUIRED_LOCAL_FILES = [
  "package.json",
  "tsconfig.json",
  "src/index.ts",
  "src/config.ts",
  "src/db.ts",
  "src/commands.ts",
  "src/command-definitions.ts",
  "src/commands.test.ts",
  "src/assign.ts",
  "src/assign-discord.ts",
  "src/github.ts",
  "src/subscriptions.ts",
  "src/subscriptions-discord.ts",
] as const;

export interface IsolatedCommandSmokeOutput {
  ok: true;
  dbPath: string;
  dbExists: boolean;
  githubRepo: string;
  whoamiReply: string;
  subscriptionsReply: string;
  assignedIssue: number;
  githubAdapterCalls: {
    getIssue: number;
    listIssueComments: number;
    addAssignee: number;
  };
}

export interface IsolatedBotHarnessResult {
  stageDir: string;
  compiledFiles: string[];
  commandSmoke: IsolatedCommandSmokeOutput;
  commandTestsPassed: boolean;
}

export interface IsolatedBotHarnessOptions {
  /** Root of the discord-bot package (defaults to `services/discord-bot`). */
  sourceRoot?: string;
  /** Optional mutation applied to the staged directory before validation/build. */
  mutate?: (stageDir: string) => void;
  /** Whether to also execute `vitest run src/commands.test.ts` inside the staged directory (default: true). */
  runCommandTestSuite?: boolean;
}

function toPosix(p: string): string {
  return p.split(sep).join("/");
}

function isInside(baseDir: string, candidatePath: string): boolean {
  const rel = relative(baseDir, candidatePath);
  return rel !== "" && !rel.startsWith("..") && !isAbsolute(rel);
}

function walkTsFiles(dir: string): string[] {
  const out: string[] = [];
  if (!existsSync(dir)) return out;
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walkTsFiles(full));
    else if (entry.name.endsWith(".ts")) out.push(full);
  }
  return out;
}

function removeLinkOnly(linkPath: string): void {
  if (!existsSync(linkPath)) {
    try {
      lstatSync(linkPath);
    } catch {
      return;
    }
  }
  try {
    unlinkSync(linkPath);
  } catch {
    rmdirSync(linkPath);
  }
}

/** Build offline fixture environment variables for the isolated child process. */
export function buildFixtureEnv(dbPath: string): Record<string, string> {
  return {
    DISCORD_BOT_TOKEN: "fixture-discord-bot-token",
    DISCORD_CLIENT_ID: "100000000000000001",
    DISCORD_GUILD_ID: "200000000000000002",
    DISCORD_ROLE_CONTRIBUTOR_ID: "300000000000000003",
    DISCORD_ROLE_CORE_CONTRIBUTOR_ID: "400000000000000004",
    GITHUB_TOKEN: "fixture-github-token",
    GITHUB_REPO: "sorolens/sorolens",
    GITHUB_WEBHOOK_SECRET: "fixture-github-webhook-secret",
    GITHUB_OAUTH_CLIENT_ID: "fixture-oauth-client-id",
    GITHUB_OAUTH_CLIENT_SECRET: "fixture-oauth-client-secret",
    OAUTH_STATE_SECRET: "fixture-oauth-state-secret-0123456789abcdef",
    PUBLIC_BASE_URL: "https://bot.fixture.invalid",
    SOROLENS_API_BASE_URL: "http://127.0.0.1:1",
    DATABASE_PATH: dbPath,
  };
}

/**
 * Verify that the staged bot contains every required local file, resolves every
 * local relative TypeScript import, and does not import files outside `stageDir`.
 */
export function validateStagedBotFiles(stageDir: string): void {
  const missing: string[] = [];
  const escaping: string[] = [];

  for (const rel of REQUIRED_LOCAL_FILES) {
    const abs = join(stageDir, rel);
    if (!existsSync(abs) || !statSync(abs).isFile()) {
      missing.push(rel);
    }
  }

  const srcDir = join(stageDir, "src");
  for (const tsFile of walkTsFiles(srcDir)) {
    const relFile = toPosix(relative(stageDir, tsFile));
    const content = readFileSync(tsFile, "utf8");
    const importRe =
      /^[ \t]*(?:import|export)\s+(?:type\s+)?(?:[\s\S]*?\s+from\s+)?["'](\.[^"']+)["']/gm;
    for (const match of content.matchAll(importRe)) {
      const spec = match[1];
      const base = resolve(dirname(tsFile), spec);
      const candidates = spec.endsWith(".js")
        ? [base.slice(0, -3) + ".ts", base]
        : [base, `${base}.ts`, join(base, "index.ts")];

      if (!candidates.some((c) => isInside(stageDir, c))) {
        escaping.push(`${relFile} imports "${spec}" outside package root`);
        continue;
      }

      const found = candidates.some(
        (c) => isInside(stageDir, c) && existsSync(c) && statSync(c).isFile()
      );
      if (!found) {
        const expectedRel = toPosix(
          relative(stageDir, candidates[0])
        );
        missing.push(`${expectedRel} (imported by ${relFile})`);
      }
    }
  }

  if (missing.length > 0 || escaping.length > 0) {
    const lines: string[] = [];
    if (missing.length > 0) {
      lines.push(
        `Missing local file(s) in staged discord-bot:\n  - ${missing.join("\n  - ")}`
      );
    }
    if (escaping.length > 0) {
      lines.push(
        `Parent-path source import(s) detected:\n  - ${escaping.join("\n  - ")}`
      );
    }
    throw new Error(lines.join("\n"));
  }
}

function createCommandSmokeScript(): string {
  return `
import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import { existsSync } from "node:fs";

const loadCompiled = (rel) => import(new URL(rel, import.meta.url).href);
const { config } = await loadCompiled("./dist/config.js");
const {
  addToPool,
  getGrant,
  openDb,
  updateAssignSettings,
  upsertLink,
  upsertSubscription,
  getAssignSettings,
  getByDiscord,
  isInPool,
  listPool,
  removeFromPool,
  listGrantsFor,
  claimIssue,
  releaseIssue,
} = await loadCompiled("./dist/db.js");
const { registerHandlers } = await loadCompiled("./dist/commands.js");
const { processApplication } = await loadCompiled("./dist/assign.js");

// 1. Open temporary SQLite storage configured via fixture env.
openDb(config.dbPath);
assert.equal(existsSync(config.dbPath), true, "temporary sqlite database must exist");

const discordUserId = "fixture-user-1";
const contractId = "C" + "A".repeat(55);
upsertLink(discordUserId, "fixture-octocat");
upsertSubscription("fixture-channel-1", contractId, "critical");

// 2. Wire handlers to a mocked Discord Client (no gateway login or command registration).
const mockClient = new EventEmitter();
const tiers = {
  contributor: config.roleContributor,
  coreContributor: config.roleCoreContributor,
  contributorThreshold: config.contributorThreshold,
  coreContributorThreshold: config.coreContributorThreshold,
};
registerHandlers(mockClient, { config, tiers });

async function runSlashCommand(commandName, extra = {}) {
  const replies = [];
  const interaction = {
    commandName,
    user: { id: discordUserId, tag: "fixture-user#0001" },
    guildId: config.discordGuildId,
    channelId: "fixture-channel-1",
    channel: { id: "fixture-channel-1", name: "alerts" },
    isAutocomplete: () => false,
    isChatInputCommand: () => true,
    deferred: false,
    replied: false,
    options: {
      getString: () => null,
      getChannel: () => null,
      getUser: () => null,
      getInteger: () => null,
      ...(extra.options || {}),
    },
    reply: async (payload) => {
      replies.push(payload);
    },
    deferReply: async () => {
      interaction.deferred = true;
    },
    editReply: async (payload) => {
      replies.push(payload);
    },
  };
  const listeners = mockClient.listeners("interactionCreate");
  assert.equal(listeners.length, 1, "expected registerHandlers to attach one interactionCreate listener");
  await listeners[0](interaction);
  assert.equal(replies.length, 1, "expected exactly one reply for /" + commandName);
  return replies[0];
}

const whoamiPayload = await runSlashCommand("whoami");
const whoamiReply = String(whoamiPayload.content || "");
assert.ok(
  whoamiReply.includes("fixture-octocat"),
  "expected /whoami reply to include linked GitHub login, got: " + whoamiReply
);

const subsPayload = await runSlashCommand("subscriptions");
const subsEmbed = subsPayload.embeds?.[0]?.toJSON?.();
const subscriptionsReply = String(subsEmbed?.description || "");
assert.ok(
  subscriptionsReply.includes(contractId),
  "expected /subscriptions reply to include subscribed contract, got: " + subscriptionsReply
);

// 3. Exercise issue assignment against mocked GitHub adapters and temp SQLite storage.
updateAssignSettings({
  enabled: true,
  channelId: "apply-channel",
  requiredRoles: ["role-real"],
  anyOfRoles: ["role-contrib"],
  maxPerUser: 2,
  openedAt: 1000,
});
addToPool([42]);

const githubAdapterCalls = { getIssue: 0, listIssueComments: 0, addAssignee: 0 };
const assignees = [];
const assignResult = await processApplication(
  {
    discordId: discordUserId,
    channelId: "apply-channel",
    memberRoles: new Set(["role-real", "role-contrib"]),
    content: "#42",
    createdAt: 2000,
  },
  {
    repo: config.githubRepo,
    getSettings: getAssignSettings,
    getLink: getByDiscord,
    isInPool,
    getGrant,
    listPool,
    removeFromPool,
    setEnabled: (enabled) => updateAssignSettings({ enabled }),
    listGrantsFor,
    claimIssue,
    releaseIssue,
    getIssue: async (_repo, n) => {
      githubAdapterCalls.getIssue += 1;
      return {
        number: n,
        state: "open",
        isPullRequest: false,
        assignees: [...assignees],
        title: "Fixture issue " + n,
        url: "https://github.com/" + config.githubRepo + "/issues/" + n,
      };
    },
    listIssueComments: async () => {
      githubAdapterCalls.listIssueComments += 1;
      return [
        {
          author: "fixture-octocat",
          authorType: "User",
          body: "Applying <!-- wave:application-id:fixture-uuid -->",
        },
      ];
    },
    addAssignee: async (_repo, _n, login) => {
      githubAdapterCalls.addAssignee += 1;
      assignees.push(login);
      return [...assignees];
    },
  }
);

assert.equal(assignResult.kind, "processed");
assert.equal(assignResult.outcomes[0]?.ok, true);
assert.equal(getGrant(42)?.githubLogin, "fixture-octocat");

process.stdout.write(
  JSON.stringify({
    ok: true,
    dbPath: config.dbPath,
    dbExists: existsSync(config.dbPath),
    githubRepo: config.githubRepo,
    whoamiReply,
    subscriptionsReply,
    assignedIssue: 42,
    githubAdapterCalls,
  })
);
`;
}

/**
 * Stage `@sorolens/discord-bot` in a temporary directory outside the workspace,
 * validate local file completeness, compile with `tsc`, run representative
 * commands + command tests offline, and always clean up in `finally`.
 */
export function runIsolatedBotHarness(
  options: IsolatedBotHarnessOptions = {}
): IsolatedBotHarnessResult {
  const sourceRoot = options.sourceRoot ?? DEFAULT_PACKAGE_ROOT;
  const runCommandTestSuite = options.runCommandTestSuite ?? true;
  const sourceNodeModules = join(sourceRoot, "node_modules");

  if (!existsSync(sourceNodeModules)) {
    throw new Error(
      `Missing node_modules in ${sourceRoot}; install dependencies before running the isolated harness.`
    );
  }

  const stageDir = mkdtempSync(join(tmpdir(), "sorolens-discord-bot-isolated-"));
  const stagedNodeModules = join(stageDir, "node_modules");

  try {
    for (const rel of STAGED_ENTRIES) {
      const from = join(sourceRoot, rel);
      if (!existsSync(from)) {
        throw new Error(
          `Missing local file(s) in source discord-bot: ${rel}`
        );
      }
      cpSync(from, join(stageDir, rel), { recursive: true });
    }

    if (options.mutate) {
      options.mutate(stageDir);
    }

    validateStagedBotFiles(stageDir);

    // Expose current dependencies without running a network install.
    symlinkSync(
      sourceNodeModules,
      stagedNodeModules,
      process.platform === "win32" ? "junction" : "dir"
    );

    // 1. Compile the staged bot with TypeScript (`tsc`).
    const tscBin = join(stagedNodeModules, "typescript", "bin", "tsc");
    if (!existsSync(tscBin)) {
      throw new Error(`TypeScript compiler binary not found at ${tscBin}`);
    }
    try {
      execFileSync(
        process.execPath,
        [tscBin, "-p", join(stageDir, "tsconfig.json")],
        {
          cwd: stageDir,
          encoding: "utf8",
          stdio: "pipe",
        }
      );
    } catch (err) {
      const e = err as { stdout?: Buffer | string; stderr?: Buffer | string; message?: string };
      const detail = [e.stdout, e.stderr]
        .map((s) => (s ? String(s).trim() : ""))
        .filter(Boolean)
        .join("\n");
      throw new Error(
        `Isolated TypeScript build failed in ${stageDir}:\n${detail || e.message}`
      );
    }

    const distDir = join(stageDir, "dist");
    const compiledFiles = existsSync(distDir)
      ? readdirSync(distDir).filter((f) => f.endsWith(".js")).sort()
      : [];
    if (!compiledFiles.includes("commands.js") || !compiledFiles.includes("db.js")) {
      throw new Error(
        `Isolated build did not produce expected compiled files in ${distDir}`
      );
    }

    // 2. Run a representative slash command & GitHub adapter workflow from compiled dist/.
    const dbPath = join(stageDir, "tmp-storage", "isolated.db");
    const runnerPath = join(stageDir, "run-isolated-smoke.mjs");
    writeFileSync(runnerPath, createCommandSmokeScript(), "utf8");

    let commandSmoke: IsolatedCommandSmokeOutput;
    try {
      const stdout = execFileSync(process.execPath, [runnerPath], {
        cwd: stageDir,
        env: {
          ...process.env,
          ...buildFixtureEnv(dbPath),
        },
        encoding: "utf8",
        stdio: "pipe",
      });
      commandSmoke = JSON.parse(stdout.trim()) as IsolatedCommandSmokeOutput;
    } catch (err) {
      const e = err as { stdout?: Buffer | string; stderr?: Buffer | string; message?: string };
      const detail = [e.stderr, e.stdout]
        .map((s) => (s ? String(s).trim() : ""))
        .filter(Boolean)
        .join("\n");
      throw new Error(
        `Isolated command smoke execution failed:\n${detail || e.message}`
      );
    }

    // 3. Run the bot's own command test suite inside the isolated staged directory.
    let commandTestsPassed = false;
    if (runCommandTestSuite) {
      const vitestBin = join(stagedNodeModules, "vitest", "vitest.mjs");
      if (!existsSync(vitestBin)) {
        throw new Error(`Vitest binary not found at ${vitestBin}`);
      }
      try {
        execFileSync(
          process.execPath,
          [vitestBin, "run", "--no-file-parallelism", "src/commands.test.ts"],
          {
            cwd: stageDir,
            env: {
              ...process.env,
              ...buildFixtureEnv(join(stageDir, "tmp-storage", "vitest.db")),
            },
            encoding: "utf8",
            stdio: "pipe",
          }
        );
        commandTestsPassed = true;
      } catch (err) {
        const e = err as { stdout?: Buffer | string; stderr?: Buffer | string; message?: string };
        const detail = [e.stderr, e.stdout]
          .map((s) => (s ? String(s).trim() : ""))
          .filter(Boolean)
          .join("\n");
        throw new Error(
          `Isolated command test suite failed in ${stageDir}:\n${detail || e.message}`
        );
      }
    }

    return {
      stageDir,
      compiledFiles,
      commandSmoke,
      commandTestsPassed,
    };
  } finally {
    // Always unlink node_modules junction/symlink first so source node_modules is never touched.
    removeLinkOnly(stagedNodeModules);
    rmSync(stageDir, { recursive: true, force: true });
  }
}
