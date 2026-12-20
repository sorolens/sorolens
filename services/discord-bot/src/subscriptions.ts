/**
 * Alert subscriptions routing, severity filtering, and rate limiting.
 *
 * Implements channel-level routing for Sorolens contract watchdog alerts:
 * - Persists subscriptions per Discord channel (in SQLite via db.ts)
 * - Evaluates contract and severity filters
 * - Enforces per-channel rate limits (sliding window)
 * - Handles deleted channels (Discord 10003) and missing permissions (50013) gracefully
 * - Supports receiving alerts via webhook receiver or API polling
 */

import crypto from "node:crypto";
import type { Client, TextBasedChannel } from "discord.js";
import type { ContractAlert } from "./api.js";
import {
  clearSubscriptionsForChannel,
  listAllSubscriptions,
  listSubscriptionsForContract,
  type Subscription,
} from "./db.js";
import { alertNotificationEmbed, type AlertNotificationOptions } from "./embeds.js";
import { SlidingWindowRateLimiter } from "./ratelimit.js";

export const VALID_SEVERITIES = ["all", "critical", "warning", "info"] as const;
export type SeverityChoice = (typeof VALID_SEVERITIES)[number];

const SEVERITY_LEVELS: Record<string, number> = {
  info: 1,
  warning: 2,
  critical: 3,
};

/**
 * Checks if an alert's severity matches the subscription's severity filter.
 *
 * Filtering rules:
 * - "all" matches any severity (Info, Warning, Critical)
 * - "warning" matches Warning and Critical (minimum severity threshold)
 * - "critical" matches only Critical
 * - "info" matches all (Info, Warning, Critical)
 * - Comma-separated severities (e.g. "warning,critical") match if the alert's
 *   severity is explicitly present.
 * - Exact case-insensitive match always matches.
 */
export function matchesSeverity(filter: string, alertSeverity: string): boolean {
  const normFilter = filter.trim().toLowerCase();
  const normAlert = alertSeverity.trim().toLowerCase();

  if (!normAlert) return false;
  if (normFilter === "all" || normFilter === "*" || normFilter === "") return true;

  // Comma-separated list check
  if (normFilter.includes(",")) {
    const list = normFilter.split(",").map((s) => s.trim());
    return list.includes(normAlert);
  }

  // Exact match
  if (normFilter === normAlert) return true;

  // Threshold check: "warning" includes "critical"
  const filterLevel = SEVERITY_LEVELS[normFilter];
  const alertLevel = SEVERITY_LEVELS[normAlert];
  if (filterLevel !== undefined && alertLevel !== undefined) {
    return alertLevel >= filterLevel;
  }

  return false;
}

/** Per-channel sliding-window rate limiter for outgoing alert posts. */
export class ChannelRateLimiter {
  private readonly limiter: SlidingWindowRateLimiter;

  constructor(limitPerMinute = 5, now?: () => number) {
    this.limiter = new SlidingWindowRateLimiter(limitPerMinute, 60_000, now);
  }

  check(channelId: string) {
    return this.limiter.check(channelId);
  }

  reset(channelId?: string) {
    this.limiter.reset(channelId);
  }
}

export interface DispatchAlertResult {
  delivered: string[];
  rateLimited: string[];
  deleted: string[];
  forbidden: string[];
  failed: string[];
}

export interface RouteAlertOptions {
  getSubscriptions?: (contractId: string) => Subscription[];
  clearChannelSubscriptions?: (channelId: string) => number;
  rateLimiter?: ChannelRateLimiter;
  contractLabel?: string | null;
}

const defaultLimiter = new ChannelRateLimiter(5);

/**
 * Routes an incoming contract watchdog alert to all subscribed Discord channels
 * whose severity filter matches.
 */
export async function routeAlert(
  client: Client,
  alert: ContractAlert & { explorerUrl?: string },
  opts: RouteAlertOptions = {}
): Promise<DispatchAlertResult> {
  const getSubs = opts.getSubscriptions ?? listSubscriptionsForContract;
  const clearSubs = opts.clearChannelSubscriptions ?? clearSubscriptionsForChannel;
  const limiter = opts.rateLimiter ?? defaultLimiter;

  const result: DispatchAlertResult = {
    delivered: [],
    rateLimited: [],
    deleted: [],
    forbidden: [],
    failed: [],
  };

  const subs = getSubs(alert.contractId);
  if (subs.length === 0) return result;

  const embed = alertNotificationEmbed(alert, {
    contractLabel: opts.contractLabel,
    explorerUrl: alert.explorerUrl,
  });

  for (const sub of subs) {
    if (!matchesSeverity(sub.severity, alert.severity)) {
      continue;
    }

    const rateResult = limiter.check(sub.channelId);
    if (!rateResult.allowed) {
      console.warn(
        `routeAlert: rate limited alert for channel ${sub.channelId} (contract ${alert.contractId})`
      );
      result.rateLimited.push(sub.channelId);
      continue;
    }

    try {
      const channel = await client.channels.fetch(sub.channelId).catch((err: unknown) => {
        const code = (err as { code?: number })?.code;
        const status = (err as { status?: number })?.status;
        if (code === 10003 || status === 404) {
          // Channel was deleted on Discord
          clearSubs(sub.channelId);
          result.deleted.push(sub.channelId);
          return null;
        }
        if (code === 50013 || code === 50001) {
          result.forbidden.push(sub.channelId);
          return null;
        }
        result.failed.push(sub.channelId);
        return null;
      });

      if (!channel) continue;

      if (!("send" in channel) || typeof (channel as { send?: unknown }).send !== "function") {
        result.failed.push(sub.channelId);
        continue;
      }

      await (channel as { send: (options: unknown) => Promise<unknown> }).send({
        embeds: [embed],
      });
      result.delivered.push(sub.channelId);
    } catch (err: unknown) {
      const code = (err as { code?: number })?.code;
      if (code === 10003) {
        clearSubs(sub.channelId);
        result.deleted.push(sub.channelId);
      } else if (code === 50013 || code === 50001) {
        console.warn(`routeAlert: missing permissions in channel ${sub.channelId}`);
        result.forbidden.push(sub.channelId);
      } else {
        console.error(`routeAlert: error sending alert to channel ${sub.channelId}:`, err);
        result.failed.push(sub.channelId);
      }
    }
  }

  return result;
}

/** Verify webhook delivery signature according to docs/webhooks.md. */
export function verifyWebhookSignature(
  secret: string,
  signatureHeader: string | undefined,
  timestampHeader: string | undefined,
  rawBody: Buffer,
  nowMs = Date.now()
): boolean {
  if (!secret || !signatureHeader || !timestampHeader) return false;

  const parts = signatureHeader.split(",");
  let headerTimestamp = "";
  const signatures: string[] = [];

  for (const part of parts) {
    const [k, v] = part.split("=");
    if (!k || !v) continue;
    if (k.trim() === "t") headerTimestamp = v.trim();
    if (k.trim() === "v1") signatures.push(v.trim());
  }

  if (!headerTimestamp || headerTimestamp !== timestampHeader.trim()) {
    return false;
  }

  const tsSec = parseInt(headerTimestamp, 10);
  if (Number.isNaN(tsSec)) return false;

  const nowSec = Math.floor(nowMs / 1000);
  if (Math.abs(nowSec - tsSec) > 300) {
    return false;
  }

  const signedPayload = Buffer.concat([
    Buffer.from(`${headerTimestamp}.`, "utf8"),
    rawBody,
  ]);

  const hmac = crypto.createHmac("sha256", secret);
  hmac.update(signedPayload);
  const expectedSignature = hmac.digest("hex");

  for (const sig of signatures) {
    if (sig.length === expectedSignature.length) {
      if (
        crypto.timingSafeEqual(
          Buffer.from(sig, "utf8"),
          Buffer.from(expectedSignature, "utf8")
        )
      ) {
        return true;
      }
    }
  }

  return false;
}

export interface ContractWatermark {
  lastLedger: number;
  lastTimestamp: string;
  /** Stable identities of alerts already observed at `lastTimestamp`. */
  seenKeys?: Set<string>;
}

export interface PollerState {
  lastSeenByContract: Map<string, ContractWatermark>;
}

export interface AlertPage {
  alerts: ContractAlert[];
  nextCursor?: string | null;
}

export interface AlertPollerApi {
  listAlertsPage?: (
    contractId: string,
    opts?: { limit?: number; cursor?: string }
  ) => Promise<AlertPage>;
  listAlerts?: (
    contractId: string,
    limit?: number
  ) => Promise<ContractAlert[]>;
}

export interface PollContractAlertsOptions extends RouteAlertOptions {
  /** Alerts requested per API page (defaults to 5). */
  pageSize?: number;
  /** Safety limit on pages fetched per contract in a single poll (defaults to 20). */
  maxPages?: number;
}

const DEFAULT_POLL_PAGE_SIZE = 5;
const DEFAULT_MAX_POLL_PAGES = 20;

/**
 * Stable identity for an alert so ties at the same timestamp/ledger can be
 * deduplicated without dropping unseen sibling alerts.
 */
export function alertIdentity(alert: ContractAlert): string {
  if (
    alert.id !== undefined &&
    alert.id !== null &&
    String(alert.id).trim() !== ""
  ) {
    return `id:${alert.contractId}:${String(alert.id).trim()}`;
  }
  return [
    alert.contractId,
    String(alert.ledger),
    alert.timestamp,
    alert.txHash,
    alert.severity,
    alert.message,
  ].join("|");
}

function compareTimestamp(a: string, b: string): number {
  if (a === b) return 0;
  const msA = Date.parse(a);
  const msB = Date.parse(b);
  if (!Number.isNaN(msA) && !Number.isNaN(msB)) {
    return msA - msB;
  }
  return a < b ? -1 : 1;
}

function advanceWatermark(
  current: ContractWatermark | undefined,
  alert: ContractAlert
): ContractWatermark {
  const key = alertIdentity(alert);
  if (!current) {
    return {
      lastLedger: alert.ledger,
      lastTimestamp: alert.timestamp,
      seenKeys: new Set([key]),
    };
  }
  const tsCmp = compareTimestamp(alert.timestamp, current.lastTimestamp);
  if (tsCmp > 0) {
    return {
      lastLedger: alert.ledger,
      lastTimestamp: alert.timestamp,
      seenKeys: new Set([key]),
    };
  }
  if (tsCmp === 0) {
    const seenKeys = new Set(current.seenKeys);
    seenKeys.add(key);
    return {
      lastLedger: Math.max(current.lastLedger, alert.ledger),
      lastTimestamp: current.lastTimestamp,
      seenKeys,
    };
  }
  return current;
}

async function fetchAlertPage(
  api: AlertPollerApi,
  contractId: string,
  limit: number,
  cursor?: string
): Promise<{ alerts: ContractAlert[]; nextCursor: string | null }> {
  if (typeof api.listAlertsPage === "function") {
    const page = await api.listAlertsPage(contractId, { limit, cursor });
    const next =
      typeof page.nextCursor === "string" && page.nextCursor.trim() !== ""
        ? page.nextCursor.trim()
        : null;
    return { alerts: page.alerts, nextCursor: next };
  }
  if (typeof api.listAlerts === "function") {
    if (cursor) return { alerts: [], nextCursor: null };
    const alerts = await api.listAlerts(contractId, limit);
    return { alerts, nextCursor: null };
  }
  throw new Error("Alert poller API must implement listAlertsPage or listAlerts");
}

/**
 * Polls the Sorolens API for contracts that have active subscriptions, pages
 * back to the last observed boundary, and dispatches unseen alerts in
 * chronological order.
 */
export async function pollContractAlerts(
  client: Client,
  api: AlertPollerApi,
  state: PollerState = { lastSeenByContract: new Map() },
  options: PollContractAlertsOptions = {}
): Promise<number> {
  const allSubs = options.getSubscriptions
    ? options.getSubscriptions("")
    : listAllSubscriptions();
  const uniqueContracts = [...new Set(allSubs.map((s) => s.contractId))];
  const pageSize = Math.max(1, Math.floor(options.pageSize ?? DEFAULT_POLL_PAGE_SIZE));
  const maxPages = Math.max(1, Math.floor(options.maxPages ?? DEFAULT_MAX_POLL_PAGES));
  let dispatchedCount = 0;

  for (const contractId of uniqueContracts) {
    try {
      const seen = state.lastSeenByContract.get(contractId);
      if (!seen) {
        // Initialize baseline quietly on first poll to avoid replaying historic alerts.
        const firstPage = await fetchAlertPage(api, contractId, pageSize);
        if (firstPage.alerts.length === 0) continue;

        let baseline: ContractWatermark | undefined;
        for (const alert of firstPage.alerts) {
          baseline = advanceWatermark(baseline, alert);
        }

        // If the first page ended on a tie at the baseline timestamp, collect
        // remaining ties on subsequent pages so they are not replayed next poll.
        let cursor = firstPage.nextCursor;
        const visitedCursors = new Set<string>();
        let pageNum = 1;
        while (
          baseline &&
          cursor &&
          !visitedCursors.has(cursor) &&
          pageNum < maxPages
        ) {
          const oldestOnPrev = firstPage.alerts[firstPage.alerts.length - 1];
          if (
            pageNum === 1 &&
            compareTimestamp(oldestOnPrev.timestamp, baseline.lastTimestamp) < 0
          ) {
            break;
          }
          visitedCursors.add(cursor);
          const nextPage = await fetchAlertPage(api, contractId, pageSize, cursor);
          pageNum += 1;
          if (nextPage.alerts.length === 0) break;
          let stillAtBaseline = false;
          for (const alert of nextPage.alerts) {
            if (compareTimestamp(alert.timestamp, baseline.lastTimestamp) === 0) {
              baseline = advanceWatermark(baseline, alert);
              stillAtBaseline = true;
            } else {
              stillAtBaseline = false;
            }
          }
          if (!stillAtBaseline) break;
          cursor = nextPage.nextCursor;
        }

        if (baseline) {
          state.lastSeenByContract.set(contractId, baseline);
        }
        continue;
      }

      // Catch up by paging backwards until we pass the previous watermark boundary.
      // Fetch all pages before dispatching so a mid-catch-up page failure never
      // delivers newer alerts out of order or advances the checkpoint past missed ones.
      const unseen: Array<{ alert: ContractAlert; feedIndex: number }> = [];
      const collectedKeys = new Set<string>();
      const visitedCursors = new Set<string>();
      let cursor: string | undefined = undefined;
      let feedIndex = 0;

      for (let pageNum = 0; pageNum < maxPages; pageNum++) {
        const page = await fetchAlertPage(api, contractId, pageSize, cursor);
        if (page.alerts.length === 0) break;

        let crossedBoundary = false;
        for (const alert of page.alerts) {
          const key = alertIdentity(alert);
          const tsCmp = compareTimestamp(alert.timestamp, seen.lastTimestamp);
          if (tsCmp < 0) {
            crossedBoundary = true;
            continue;
          }
          if (tsCmp === 0) {
            const alreadySeen = seen.seenKeys
              ? seen.seenKeys.has(key)
              : alert.ledger <= seen.lastLedger;
            if (alreadySeen) continue;
          }
          if (!collectedKeys.has(key)) {
            collectedKeys.add(key);
            unseen.push({ alert, feedIndex });
          }
          feedIndex += 1;
        }

        if (
          crossedBoundary ||
          !page.nextCursor ||
          visitedCursors.has(page.nextCursor)
        ) {
          break;
        }
        visitedCursors.add(page.nextCursor);
        cursor = page.nextCursor;
      }

      // Deliver chronologically (oldest unseen alert first).
      unseen.sort((a, b) => {
        const tsCmp = compareTimestamp(a.alert.timestamp, b.alert.timestamp);
        if (tsCmp !== 0) return tsCmp;
        if (a.alert.ledger !== b.alert.ledger) {
          return a.alert.ledger - b.alert.ledger;
        }
        // Within identical timestamp+ledger ties, reverse feed order (oldest first).
        return b.feedIndex - a.feedIndex;
      });

      let checkpoint: ContractWatermark = {
        lastLedger: seen.lastLedger,
        lastTimestamp: seen.lastTimestamp,
        seenKeys: new Set(seen.seenKeys),
      };

      for (const { alert } of unseen) {
        const res = await routeAlert(client, alert, options);
        if (res.delivered.length > 0) dispatchedCount += res.delivered.length;

        // If delivery hit a transient failure or rate limit with zero deliveries,
        // stop here so the checkpoint remains recoverable in chronological order.
        if (
          res.delivered.length === 0 &&
          (res.failed.length > 0 || res.rateLimited.length > 0)
        ) {
          break;
        }

        checkpoint = advanceWatermark(checkpoint, alert);
        state.lastSeenByContract.set(contractId, checkpoint);
      }
    } catch (err) {
      console.warn(`polling alerts failed for contract ${contractId}:`, err);
    }
  }

  return dispatchedCount;
}

/** Start a periodic background poller. */
export function startAlertPoller(
  client: Client,
  api: AlertPollerApi,
  intervalMs = 60_000,
  options: PollContractAlertsOptions = {}
): NodeJS.Timeout {
  const state: PollerState = { lastSeenByContract: new Map() };
  return setInterval(() => {
    pollContractAlerts(client, api, state, options).catch((err) => {
      console.warn("alert poller error:", err);
    });
  }, intervalMs);
}
