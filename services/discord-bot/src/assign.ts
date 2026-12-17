/**
 * Issue self-assign.
 *
 * The owner opens a pool of issues and switches applications on. Members
 * then drop issue numbers (`#812 #840`) in the configured channel and the
 * bot assigns them on GitHub with the bot's GITHUB_TOKEN, provided that:
 *
 *   - applications are on and the message is in the configured channel;
 *   - the member holds every "required" role and at least one "any of" role;
 *   - the member has linked their GitHub account;
 *   - the request would not take them past the per-person maximum (counting
 *     only issues the bot gave them that are still open and theirs). Asking
 *     for too many declines the whole request and assigns nothing;
 *   - each issue is in the pool, open, unassigned, and the member has applied
 *     to it through Drips Wave.
 *
 * Drips Wave records an application as an issue comment posted from the
 * applicant's own GitHub account carrying a hidden
 * `<!-- wave:application-id:... -->` marker, so that comment is what we look
 * for. Assigning on GitHub is what Drips treats as acceptance.
 *
 * The decision logic lives in `processApplication`, which takes its
 * dependencies as arguments so it can be tested without Discord or GitHub.
 */

import type { AssignGrant, AssignSettings, Link } from "./db.js";
import type { IssueComment, IssueInfo } from "./github.js";

/** Hard ceiling on issue numbers read from one message, to bound API calls. */
export const MAX_ISSUES_PER_MESSAGE = 10;

const WAVE_MARKER = "<!-- wave:application-id:";

const GITHUB_ISSUE_URL_RE =
  /\bhttps?:\/\/(?:www\.)?github\.com\/([A-Za-z0-9_.-]+)\/([A-Za-z0-9_.-]+)\/issues\/(\d{1,7})(?:\/)?(?=[/?#\s>)[\].,;:!?]|$)(?:[/?#][^\s>)[\]]*)?/gi;
const BARE_ISSUE_REF_RE = /(?<![\w&])#(\d{1,7})\b/g;

export interface ParsedIssueRef {
  /** Positive GitHub issue number. */
  number: number;
  /** `owner/repo` when parsed from a full GitHub issue link, or null for bare `#123`. */
  repo: string | null;
  /** Canonical GitHub issue URL when parsed from a link, or null for bare `#123`. */
  url: string | null;
}

/** Cheap pre-filter for Discord messages that might contain an issue reference or link. */
export function hasIssueRefCandidate(content: string): boolean {
  return content.includes("#") || /github\.com\//i.test(content);
}

/**
 * Parse full GitHub issue links and bare `#123` references in order of
 * appearance. Bare numbers keep `repo: null` (local); full links preserve
 * `owner/repo` and canonical issue URL without double-matching fragments.
 */
export function parseIssueReferences(content: string): ParsedIssueRef[] {
  const found: Array<{ index: number; ref: ParsedIssueRef }> = [];
  const chars = content.split("");

  for (const m of content.matchAll(GITHUB_ISSUE_URL_RE)) {
    const start = m.index ?? 0;
    const owner = m[1];
    const repoName = m[2];
    const n = Number(m[3]);
    if (n > 0) {
      const repo = `${owner}/${repoName}`;
      found.push({
        index: start,
        ref: {
          number: n,
          repo,
          url: `https://github.com/${owner}/${repoName}/issues/${n}`,
        },
      });
    }
    for (let i = start; i < start + m[0].length; i++) {
      chars[i] = " ";
    }
  }

  const masked = chars.join("");
  for (const m of masked.matchAll(BARE_ISSUE_REF_RE)) {
    const n = Number(m[1]);
    if (n > 0) {
      found.push({
        index: m.index ?? 0,
        ref: { number: n, repo: null, url: null },
      });
    }
  }

  found.sort((a, b) => a.index - b.index);

  const seen = new Set<string>();
  const out: ParsedIssueRef[] = [];
  for (const item of found) {
    const key = `${item.ref.repo ? item.ref.repo.toLowerCase() : ""}#${item.ref.number}`;
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(item.ref);
  }
  return out;
}

/** Pull unique bare `#123` references out of a message, in order. */
export function parseIssueRefs(content: string): number[] {
  return parseIssueReferences(content)
    .filter((ref) => ref.repo === null)
    .map((ref) => ref.number);
}

/**
 * Parse an owner-supplied list such as `836-850, 812 #900`. Throws on
 * malformed input or ranges wider than `maxSpan` so a typo can not open
 * thousands of issues at once.
 */
export function parseIssueList(input: string, maxSpan = 500): number[] {
  const out = new Set<number>();
  const tokens = input
    .split(/[\s,]+/)
    .map((t) => t.replace(/#/g, "").trim())
    .filter(Boolean);
  if (tokens.length === 0) throw new Error("No issue numbers given.");
  for (const t of tokens) {
    const range = /^(\d+)\s*-\s*(\d+)$/.exec(t);
    if (range) {
      let a = Number(range[1]);
      let b = Number(range[2]);
      if (a > b) [a, b] = [b, a];
      if (a < 1) throw new Error(`Invalid range "${t}".`);
      if (b - a + 1 > maxSpan) {
        throw new Error(`Range "${t}" is wider than ${maxSpan} issues.`);
      }
      for (let n = a; n <= b; n++) out.add(n);
    } else if (/^\d+$/.test(t) && Number(t) > 0) {
      out.add(Number(t));
    } else {
      throw new Error(`"${t}" is not an issue number or range.`);
    }
  }
  return [...out].sort((x, y) => x - y);
}

/** Compact a sorted list of numbers back into `836-850, 900` form. */
export function formatIssueList(nums: number[]): string {
  if (nums.length === 0) return "(none)";
  const sorted = [...nums].sort((a, b) => a - b);
  const parts: string[] = [];
  let start = sorted[0];
  let prev = sorted[0];
  for (const n of sorted.slice(1).concat(Number.NaN)) {
    if (n === prev + 1) {
      prev = n;
      continue;
    }
    parts.push(start === prev ? `#${start}` : `#${start}-#${prev}`);
    start = n;
    prev = n;
  }
  return parts.join(", ");
}

/** True when `login` posted a Drips Wave application comment. */
export function hasWaveApplication(
  comments: readonly IssueComment[],
  login: string
): boolean {
  const who = login.toLowerCase();
  return comments.some(
    (c) => c.author.toLowerCase() === who && c.body.includes(WAVE_MARKER)
  );
}

/** Role gate: every required role, plus one of the any-of roles if set. */
export function meetsRoleRules(
  memberRoles: ReadonlySet<string>,
  settings: Pick<AssignSettings, "requiredRoles" | "anyOfRoles">
): boolean {
  if (!settings.requiredRoles.every((r) => memberRoles.has(r))) return false;
  if (settings.anyOfRoles.length === 0) return true;
  return settings.anyOfRoles.some((r) => memberRoles.has(r));
}

export interface ApplicationInput {
  discordId: string;
  channelId: string;
  memberRoles: ReadonlySet<string>;
  content: string;
  /** When the message was sent (ms since epoch). */
  createdAt: number;
}

export interface AssignDeps {
  repo: string;
  getSettings(): AssignSettings;
  getLink(discordId: string): Link | null;
  isInPool(issue: number): boolean;
  getGrant(issue: number): AssignGrant | null;
  listPool(): number[];
  removeFromPool(issues: number[]): number;
  setEnabled(enabled: boolean): void;
  listGrantsFor(discordId: string): AssignGrant[];
  claimIssue(issue: number, discordId: string, login: string): boolean;
  releaseIssue(issue: number): boolean;
  getIssue(repo: string, issue: number): Promise<IssueInfo | null>;
  listIssueComments(repo: string, issue: number): Promise<IssueComment[]>;
  addAssignee(repo: string, issue: number, login: string): Promise<string[]>;
}

export type IssueOutcome =
  | { issue: number; ok: true; url: string; repo?: string }
  | { issue: number; ok: false; reason: string; repo?: string; url?: string };

export type ApplicationResult =
  /** Not an application (wrong channel, no issue numbers, feature unset). */
  | { kind: "ignore" }
  /** The whole request was turned down; nothing was assigned. */
  | { kind: "declined"; reason: string }
  /** Per-issue results; some may have succeeded. */
  | {
      kind: "processed";
      outcomes: IssueOutcome[];
      /** Every released issue is now taken, so applications were switched off. */
      exhausted: boolean;
    };

/**
 * Count the issues the bot gave this member that are still open and still
 * assigned to them. Grants that are no longer live (issue closed, or the
 * member was unassigned) are pruned so they stop counting toward the cap.
 */
export async function activeGrantCount(
  discordId: string,
  deps: AssignDeps
): Promise<number> {
  let active = 0;
  for (const g of deps.listGrantsFor(discordId)) {
    const issue = await deps.getIssue(deps.repo, g.issueNumber);
    if (isLiveGrant(issue, g.githubLogin)) active++;
    else deps.releaseIssue(g.issueNumber);
  }
  return active;
}

/** A bot grant still holds while its issue is open and assigned to that login. */
function isLiveGrant(issue: IssueInfo | null, login: string): boolean {
  return (
    issue !== null &&
    issue.state === "open" &&
    issue.assignees.some((a) => a.toLowerCase() === login.toLowerCase())
  );
}

/**
 * Drop the bot's records for these issues when GitHub says they are no
 * longer live (issue closed, or no longer assigned to that person), so the
 * issues can be handed out again. Issues GitHub can't be asked about right
 * now are left as they are. Returns the issues that were freed.
 */
export async function pruneStaleGrants(
  issues: readonly number[],
  deps: Pick<AssignDeps, "repo" | "getGrant" | "getIssue" | "releaseIssue">
): Promise<number[]> {
  const freed: number[] = [];
  for (const n of issues) {
    const grant = deps.getGrant(n);
    if (!grant) continue;
    let issue: IssueInfo | null;
    try {
      issue = await deps.getIssue(deps.repo, n);
    } catch (err) {
      console.warn(`assign: could not check #${n} on GitHub`, err);
      continue;
    }
    if (!isLiveGrant(issue, grant.githubLogin) && deps.releaseIssue(n)) {
      freed.push(n);
    }
  }
  return freed;
}

export async function processApplication(
  input: ApplicationInput,
  deps: AssignDeps
): Promise<ApplicationResult> {
  const settings = deps.getSettings();
  if (!settings.channelId || input.channelId !== settings.channelId) {
    return { kind: "ignore" };
  }
  const parsed = parseIssueReferences(input.content);
  if (parsed.length === 0) return { kind: "ignore" };
  // Only messages sent after applications were switched on count.
  if (settings.openedAt !== null && input.createdAt < settings.openedAt) {
    return { kind: "ignore" };
  }

  const localRepoLower = deps.repo.toLowerCase();
  const requested: Array<
    | { local: true; number: number }
    | { local: false; number: number; repo: string; url: string }
  > = [];
  const seenResolved = new Set<string>();
  for (const ref of parsed) {
    const isLocal =
      ref.repo === null || ref.repo.toLowerCase() === localRepoLower;
    const targetRepo = isLocal ? deps.repo : ref.repo!;
    const dedupeKey = `${targetRepo.toLowerCase()}#${ref.number}`;
    if (seenResolved.has(dedupeKey)) continue;
    seenResolved.add(dedupeKey);
    if (isLocal) {
      requested.push({ local: true, number: ref.number });
    } else {
      requested.push({
        local: false,
        number: ref.number,
        repo: ref.repo!,
        url: ref.url!,
      });
    }
  }

  if (!settings.enabled) {
    return {
      kind: "declined",
      reason: "Applications are closed right now.",
    };
  }
  if (!meetsRoleRules(input.memberRoles, settings)) {
    return {
      kind: "declined",
      reason: "You don't have the roles needed to apply for issues.",
    };
  }
  const link = deps.getLink(input.discordId);
  if (!link) {
    return {
      kind: "declined",
      reason:
        "Your GitHub isn't linked yet. Run `/connect` first, then try again.",
    };
  }
  if (requested.length > MAX_ISSUES_PER_MESSAGE) {
    return {
      kind: "declined",
      reason: `That's more than ${MAX_ISSUES_PER_MESSAGE} issues in one message.`,
    };
  }

  const localRequested = requested.filter((r) => r.local);
  if (localRequested.length > 0) {
    const active = await activeGrantCount(input.discordId, deps);
    if (active + localRequested.length > settings.maxPerUser) {
      const left = Math.max(0, settings.maxPerUser - active);
      return {
        kind: "declined",
        reason:
          `You asked for ${localRequested.length} issue${localRequested.length === 1 ? "" : "s"} ` +
          `but the limit is ${settings.maxPerUser} per person and you already have ${active}. ` +
          `You can ask for ${left} more. Nothing was assigned.`,
      };
    }
  }

  const outcomes: IssueOutcome[] = [];
  for (const ref of requested) {
    if (!ref.local) {
      outcomes.push({
        issue: ref.number,
        repo: ref.repo,
        url: ref.url,
        ok: false,
        reason: `is in \`${ref.repo}\`, not \`${deps.repo}\` — cross-repository assignment is disabled; apply at ${ref.url}`,
      });
      continue;
    }
    outcomes.push(
      await assignOne(ref.number, input.discordId, link.githubLogin, deps)
    );
  }
  const exhausted =
    localRequested.length > 0 && remainingIssues(deps).length === 0;
  if (exhausted) deps.setEnabled(false);
  return { kind: "processed", outcomes, exhausted };
}

/** Released issues that nobody has been given yet. */
export function remainingIssues(
  deps: Pick<AssignDeps, "listPool" | "getGrant">
): number[] {
  return deps.listPool().filter((n) => deps.getGrant(n) === null);
}

async function assignOne(
  n: number,
  discordId: string,
  login: string,
  deps: AssignDeps
): Promise<IssueOutcome> {
  const fail = (reason: string): IssueOutcome => ({ issue: n, ok: false, reason });

  if (!deps.isInPool(n)) return fail("isn't open for applications");

  // Issues that can never be handed out leave the release list, so the
  // bot can tell when everything has gone.
  const drop = (reason: string): IssueOutcome => {
    deps.removeFromPool([n]);
    return fail(reason);
  };

  const issue = await deps.getIssue(deps.repo, n);
  if (!issue || issue.isPullRequest) return drop("isn't an issue in this repo");
  if (issue.state !== "open") return drop("is closed");

  const mine = issue.assignees.some(
    (a) => a.toLowerCase() === login.toLowerCase()
  );
  if (mine) return fail("is already assigned to you");

  let grant = deps.getGrant(n);
  // Someone else's grant only blocks the issue while it is still theirs on
  // GitHub; a stale one (they were unassigned) is cleared.
  if (grant && grant.discordId !== discordId && !isLiveGrant(issue, grant.githubLogin)) {
    deps.releaseIssue(n);
    grant = null;
  }
  if (grant && grant.discordId !== discordId) return fail("is already taken");
  // Assigned outside the bot: nobody can get it through here any more.
  if (issue.assignees.length > 0) return drop("is already taken");
  // A stale grant for this same member (e.g. they were unassigned) is reused.
  if (grant) deps.releaseIssue(n);

  const comments = await deps.listIssueComments(deps.repo, n);
  if (!hasWaveApplication(comments, login)) {
    return fail(
      `has no Drips Wave application from \`${login}\`. Apply on Drips Wave first`
    );
  }

  if (!deps.claimIssue(n, discordId, login)) return fail("is already taken");
  try {
    const assignees = await deps.addAssignee(deps.repo, n, login);
    if (!assignees.some((a) => a.toLowerCase() === login.toLowerCase())) {
      deps.releaseIssue(n);
      return fail("couldn't be assigned on GitHub");
    }
  } catch (err) {
    deps.releaseIssue(n);
    console.warn(`assign: GitHub assignment of #${n} to ${login} failed`, err);
    return fail("couldn't be assigned on GitHub (try again later)");
  }
  return { issue: n, ok: true, url: issue.url };
}

export interface ApplicationResponse {
  /** Reaction to put on the member's message. */
  reaction: "✅" | "❌";
  /** Reply text, or null when the reaction says it all. */
  reply: string | null;
}

/**
 * How the bot answers a message: ✅ when at least one issue was assigned,
 * ❌ when nothing was. A reply is only sent to explain what was skipped
 * or declined, so a clean assignment is just a ✅.
 */
export function describeResponse(
  result: Exclude<ApplicationResult, { kind: "ignore" }>
): ApplicationResponse {
  if (result.kind === "declined") {
    return {
      reaction: "❌",
      reply: `❌ ${result.reason}\nSee the pinned "how to apply" message in this channel.`,
    };
  }
  const ok = result.outcomes.filter((o) => o.ok);
  const failed = result.outcomes.filter(
    (o): o is Extract<IssueOutcome, { ok: false }> => !o.ok
  );
  const reply = failed.length
    ? [
        ...ok.map((o) => `✅ #${o.issue} is assigned to you.`),
        ...failed.map((o) => {
          const label = o.repo ? `${o.repo}#${o.issue}` : `#${o.issue}`;
          const suffix = o.url ? "" : ".";
          return `❌ ${label} ${o.reason}${suffix}`;
        }),
      ].join("\n")
    : null;
  return { reaction: ok.length ? "✅" : "❌", reply };
}

/** Count distinct Drips Wave applicants in an issue's comments. */
export function countWaveApplicants(comments: readonly IssueComment[]): number {
  return new Set(
    comments
      .filter((c) => c.body.includes(WAVE_MARKER))
      .map((c) => c.author.toLowerCase())
  ).size;
}

export interface AvailableSummaryInput {
  /** Open, unassigned issue numbers in the repo (already range-filtered). */
  open: number[];
  /** The owner's current release list. */
  pool: number[];
  /** Applicant counts per issue, when they were checked. */
  applicants?: Map<number, number>;
  /** Issues whose applicants were not checked because of the cap. */
  unchecked?: number[];
  label?: string;
}

/** Render the `/assign-available` overview. Kept under Discord's 2000 chars. */
export function formatAvailableSummary(input: AvailableSummaryInput): string {
  const open = [...input.open].sort((a, b) => a - b);
  const poolSet = new Set(input.pool);
  const inList = open.filter((n) => poolSet.has(n));
  const notInList = open.filter((n) => !poolSet.has(n));
  const scope = input.label ? ` with label \`${input.label}\`` : "";
  const lines = [
    `**Open and unassigned${scope}: ${open.length}**`,
    open.length ? `Lowest #${open[0]}, highest #${open[open.length - 1]}` : "",
    `${formatIssueList(open)}`,
    "",
    `**Already in your list (${inList.length}):** ${formatIssueList(inList)}`,
    `**Not in your list yet (${notInList.length}):** ${formatIssueList(notInList)}`,
  ];
  if (input.applicants) {
    const withApps = open.filter((n) => (input.applicants!.get(n) ?? 0) > 0);
    const without = open.filter(
      (n) => input.applicants!.has(n) && (input.applicants!.get(n) ?? 0) === 0
    );
    lines.push(
      "",
      `**With Drips Wave applicants (${withApps.length}):** ` +
        (withApps.length
          ? withApps.map((n) => `#${n} (${input.applicants!.get(n)})`).join(", ")
          : "(none)"),
      `**No applicants yet (${without.length}):** ${formatIssueList(without)}`
    );
    if (input.unchecked?.length) {
      lines.push(
        `_Not checked for applicants (narrow from/to to check them): ${formatIssueList(input.unchecked)}_`
      );
    }
  }
  const text = lines.filter((l, i) => l !== "" || lines[i - 1] !== "").join("\n");
  return text.length > 1950 ? `${text.slice(0, 1940)}\n…(cut)` : text;
}

/** The "how to apply" post the bot puts in the channel when applications open. */
export function formatHowToApply(
  settings: Pick<AssignSettings, "requiredRoles" | "anyOfRoles" | "maxPerUser">,
  remaining: number[]
): string {
  const roles = (ids: string[]) => ids.map((id) => `<@&${id}>`).join(", ");
  const roleRule = [
    settings.requiredRoles.length ? `have ${roles(settings.requiredRoles)}` : "",
    settings.anyOfRoles.length ? `have one of ${roles(settings.anyOfRoles)}` : "",
  ]
    .filter(Boolean)
    .join(" and ");
  return [
    `📢 **Issue applications are open!** ${remaining.length} issue(s) up for grabs: ${formatIssueList(remaining)}`,
    "",
    "**How to apply**",
    "1. Link your GitHub with `/connect` (once).",
    "2. Apply to the issue on **Drips Wave** first. The bot checks for your Wave application on GitHub.",
    "3. Post the issue number(s) here, e.g. `#812` or `#812 #840`.",
    "",
    "**Rules**",
    roleRule ? `• You must ${roleRule}.` : "",
    `• Up to **${settings.maxPerUser}** issue(s) per person at a time. Asking for more than you have left declines the whole message.`,
    "• First come, first served. Taken issues are skipped and you get the others you picked.",
    "• ✅ on your message means you're assigned on GitHub. ❌ means nothing was assigned and the bot replies with why.",
    "• Applications close automatically when every issue is taken.",
  ]
    .filter((l, i, a) => l !== "" || a[i - 1] !== "")
    .join("\n");
}
