import type { operations } from "./api.types.generated";
export interface TokenMetadata {
  asset_code: string;
  issuer: string;
  decimals: number;
  symbol: string;
  name: string;
}

export interface Contract {
  id: string;
  network: string;
  label: string | null;
  status: string;
  wasm_hash: string | null;
  created_at_ledger: number;
  backfill_complete_at: string | null;
  tags: string[];
  token?: TokenMetadata | null;
}

export interface ContractDetail extends Contract {
  added_at: string;
}

export interface ContractEvent {
  id: string;
  /** The API has always returned this; the type was missing it. */
  contract_id: string;
  network: string;
  ledger: number;
  ledger_closed_at: string;
  tx_hash: string;
  type: string;
  topic_decoded: unknown[] | null;
  topic_xdr: string[];
  value_decoded: unknown | null;
  value_xdr: string;
  in_successful_call: boolean;
}

/** An event from the cross-contract feed (GET /api/v1/events). */
export interface GlobalEvent extends ContractEvent {
  contract_id: string;
  network: string;
}

export interface GlobalEventsResponse {
  events: GlobalEvent[];
  /** Opaque cursor for the next (older) page; empty on the last page. */
  next_cursor: string;
}

export type EventType = "contract" | "system" | "diagnostic";

export interface EventsResponse {
  events: ContractEvent[];
  /** Opaque cursor for the next (older) page; empty on the last page. */
  next_cursor: string;
}

export interface Invocation {
  tx_hash: string;
  contract_id: string;
  network: string;
  ledger: number;
  ledger_closed_at: string;
  status: string;
  function_name: string | null;
  args_decoded: Record<string, unknown> | null;
  result_decoded: unknown | null;
  resource_fee_charged: number;
  cpu_insn: number;
  mem_byte: number;
  ledger_read_byte: number;
  ledger_write_byte: number;
}

export interface InvocationsResponse {
  invocations: Invocation[];
  // The API returns `next_cursor` (empty when there are no further pages).
  next_cursor: string | null;
}

export interface StorageEntry {
  key_xdr: string;
  key_decoded: string | null;
  value_xdr: string | null;
  value_decoded: unknown | null;
  durability: string;
  live_until_ledger: number | null;
  ledgers_until_expiry: number | null;
  status: string;
  last_modified_ledger: number | null;
}

export interface StorageResponse {
  storage: StorageEntry[];
  /** Opaque cursor for the next page; empty on the last page. */
  next_cursor: string;
}

/** p50/p95/p99 of one per-invocation resource metric, and its sample count. */
export interface PercentileValues {
  p50: number;
  p95: number;
  p99: number;
  /** Observations in the window with a value for this metric; 0 when none. */
  sample_count: number;
}

/** Resource usage percentiles over the requested stats window (issue #329). */
export interface ResourcePercentiles {
  cpu_insn: PercentileValues;
  mem_byte: PercentileValues;
  fee: PercentileValues;
}

/** Documented shape of GET /api/v1/contracts/{id}/stats. */
export interface ContractStats {
  event_count: number;
  invocation_count: number;
  storage_count: number;
  last_synced_ledger: number;
  window_event_count: number;
  window_invocation_count: number;
  window_duration: string;
  resource_percentiles?: ResourcePercentiles;
}

export interface VolumePoint {
  date: string;
  ledger: number;
  count: number;
}

export type StatsResponse = ContractStats;

/**
 * One day of averaged per-invocation resource usage (issue #184).
 *
 * Generated from docs/openapi.yaml (issue #599) so the chart cannot drift
 * from the endpoint it calls.
 */
export type ResourceTrendResponse =
  operations["getContractResourceTrend"]["responses"][200]["content"]["application/json"];
export type ResourceTrendPoint = ResourceTrendResponse["points"][number];

export interface ContractForecastPoint {
  date: string;
  value: number;
  lower: number;
  upper: number;
}

export interface ContractForecastSeries {
  metric: "fees" | "invocations" | "events" | string;
  horizon: number;
  daily_count: number;
  points: ContractForecastPoint[];
}

export interface ContractForecastResponse {
  contract_id: string;
  lookback_days: number;
  series: ContractForecastSeries[];
}

export interface APIHealthResponse {
  status: string;
  db: string;
  redis: string;
  timestamp: string;
}

export interface APIVersionResponse {
  version: string;
  git_sha: string;
  built_at: string;
}

export interface IndexerNetworkStatus {
  network: string;
  last_indexed_ledger: number | null;
  lag_ledgers: number | null;
}

export interface IndexerStatusResponse {
  networks: IndexerNetworkStatus[];
}

export interface ContractSummary {
  id: string;
  network: string;
  label: string | null;
  status: string;
  wasm_hash: string | null;
  added_at: string;
  last_activity_at: string | null;
  /** User-defined tags. Absent on optimistic rows built before a response. */
  tags?: string[];
  token?: TokenMetadata | null;
}

export interface ContractsListResponse {
  contracts: ContractSummary[];
  /** Opaque cursor for the next page; empty on the last page. */
  next_cursor: string;
  cursor?: string | null;
  has_more?: boolean;
}

/** One contract as returned by GET /api/v1/search (OpenAPI `Contract`, issue #619). */
export interface SearchContract {
  id: string;
  network: string;
  label: string | null;
  status: string;
  wasm_hash: string | null;
  created_at_ledger: number;
  backfill_complete_at: string | null;
  added_at: string;
  tags: string[] | null;
  token?: TokenMetadata | null;
}

/** Response of GET /api/v1/search: `{ "items": [...] }` per docs/openapi.yaml. */
export interface SearchResponse {
  items: SearchContract[];
}

/** Body of POST /api/v1/contracts/:id/tags — the contract's full tag list. */
export interface ContractTagsResponse {
  contract_id: string;
  tags: string[];
}

// ---- bulk contract actions (#176) ------------------------------------------

export type BatchContractsAction = "untrack" | "tag";

export interface BatchContractsRequest {
  preview?: boolean;
  ids: string[];
  action: BatchContractsAction;
  // args.label is the tag to apply for action "tag".
  args?: { label?: string };
}

export interface BatchContractsResponse {
  preview?: boolean;
  eligible_ids?: string[];
  skipped_ids?: string[];
  action: BatchContractsAction;
  requested: number;
  affected: number;
}

export interface TrackContractRequest {
  id: string;
  label?: string;
  /** Network the contract lives on: testnet | mainnet | futurenet | standalone. */
  network?: string;
}

/**
 * Result of the tracking wizard's pre-flight check
 * (POST /api/v1/contracts/validate). `valid` reflects the id's StrKey format
 * and the network; `already_tracked` is advisory so the wizard can redirect to
 * the existing entry instead of creating a duplicate.
 */
export interface ValidateContractResponse {
  valid: boolean;
  contract_id: string;
  network: string;
  already_tracked: boolean;
  label: string | null;
  reason: string | null;
}

export interface LabelResolution {
  label: string;
  value: string;
  scope: string;
}

export type LabelScope = "public" | "workspace";

/** A readable account/contract name from the label registry. */
export interface LabelEntry {
  label: string;
  value: string;
  scope: LabelScope | string;
}

export interface LabelsResponse {
  labels: LabelEntry[];
}

export interface CreateLabelRequest {
  label: string;
  value: string;
  scope: LabelScope;
}

export type TimeWindow = "24h" | "7d" | "30d" | "all";

// ---- watchdog --------------------------------------------------------------

export type HealthStatus = "Healthy" | "Degraded" | "Unresponsive" | string;
export type AlertSeverity = "Info" | "Warning" | "Critical";
export type UptimeWindow = "24h" | "7d" | "30d";

export interface UptimeResponse {
  contract_id: string;
  window: UptimeWindow;
  /** Uptime percentage in the range [0, 100] with up to 2 decimal places. */
  uptime_pct: number;
}

/**
 * One contract's service-level summary for a calendar month (issue #266).
 * Derived from watchdog health checks and alerts, not from a separate source.
 */
export interface MonthlySLA {
  contract_id: string;
  /** Reporting period, YYYY-MM (UTC). */
  month: string;
  /** Healthy checks / total checks * 100. Zero when there are no checks. */
  uptime_pct: number;
  total_checks: number;
  healthy_checks: number;
  /** Outages: transitions from Healthy into any other status. */
  incidents: number;
  /** Mean time to recovery in seconds, across incidents that recovered. */
  mttr_seconds: number;
  total_downtime_seconds: number;
  longest_outage_seconds: number;
  /** True when the month ends mid-incident, so MTTR excludes that incident. */
  ongoing_outage: boolean;
  critical_alerts: number;
  warning_alerts: number;
  info_alerts: number;
  total_alerts: number;
  first_check: string | null;
  last_check: string | null;
}

export interface SLAHistoryResponse {
  contract_id: string;
  /** Oldest first, so it maps straight onto a chart's x-axis. */
  months: MonthlySLA[];
}

export type ReportFormat = "json" | "csv" | "pdf";

export interface MonitoredContract {
  contract_id: string;
  network: string;
  name: string;
  owner: string;
  status: HealthStatus;
  last_check: string | null;
  check_interval: number;
  registered_at: string;
  updated_at: string;
}

export interface MonitoredContractsResponse {
  contracts: MonitoredContract[];
  next_cursor: string;
}

export interface HealthCheck {
  contract_id: string;
  status: HealthStatus;
  metadata: string;
  ledger: number;
  tx_hash: string;
  timestamp: string;
}

export interface HealthChecksResponse {
  health_checks: HealthCheck[];
}

export interface ContractAlert {
  contract_id: string;
  severity: AlertSeverity;
  message: string;
  ledger: number;
  tx_hash: string;
  timestamp: string;
}

export interface AlertsResponse {
  alerts: ContractAlert[];
  /** Cursor for the next page; empty when the feed is exhausted. */
  next_cursor: string;
}

/**
 * One deduplicated alert group from GET /api/v1/alerts: every raw
 * ContractAlert sharing the (contract, severity, rule) tuple collapses into a
 * single row carrying the aggregate count and the first/last seen bounds.
 */
export interface AlertGroup {
  id: number;
  /** Opaque grouping key: "contractID|severity|rule". */
  group_key: string;
  contract_id: string;
  severity: AlertSeverity;
  /** Optional rule tag; empty when the producer set none. */
  rule: string;
  count: number;
  dedupe_window_secs: number;
  first_seen: string;
  last_seen: string;
  last_message: string;
  backfill_eligible: boolean;
}

export interface AlertGroupsResponse {
  groups: AlertGroup[];
  /** Cursor for the next page; empty when the feed is exhausted. */
  next_cursor: string;
}

export interface WatchdogStats {
  total_monitored: number;
  healthy: number;
  degraded: number;
  unresponsive: number;
  total_alerts: number;
  critical_alerts: number;
}

// ---- snapshot / replay ------------------------------------------------------

export interface SnapshotStorageEntry extends StorageEntry {
  network: string;
}

export interface HealthScoreResponse {
  contract_id: string;
  score: number;
  components: {
    uptime: number;
    error_rate: number;
    performance: number;
    storage_ttl: number;
  };
  computed_at: string;
  history?: { computed_at: string; score: number }[];
}

export interface ContractUpgradeMarker {
  ledger: number;
  at: string;
}

export interface ContractSnapshot {
  contract_id: string;
  network: string;
  ledger: number;
  first_tracked_ledger: number;
  storage: SnapshotStorageEntry[];
  last_event: {
    id: string;
    ledger: number;
    tx_hash: string;
    type: string;
    ledger_closed_at: string;
    value_decoded: unknown;
    value_xdr: string;
  } | null;
}

export interface GlobalStats {
  tracked_contracts: number;
  total_events: number;
  total_invocations: number;
  total_storage_entries: number;
  approximate?: boolean;
}

// ---- live dashboard (#139) --------------------------------------------------

export interface RecentEventsResponse {
  events: ContractEvent[];
}

/**
 * One contract's event activity over the live window.
 *
 * `per_minute` always has exactly `minutes` buckets, oldest first, so the
 * sparkline's x-axis stays contiguous and does not shift between refreshes.
 */
export interface ContractEventRate {
  contract_id: string;
  label: string;
  network: string;
  total: number;
  per_minute: number[];
}

export interface LiveActivityResponse {
  minutes: number;
  window_start: string;
  contracts: ContractEventRate[];
}

export interface WatchlistItem {
  contract_id: string;
  added_at: string;
}

export interface WatchlistResponse {
  items: WatchlistItem[];
}

export interface WatchlistStatusResponse {
  in_watchlist: boolean;
}

// ---- comparison ------------------------------------------------------------

/** One hour bucket of event volume for the comparison sparkline. */
export interface CompareVolumePoint {
  /** RFC3339 UTC hour start. */
  timestamp: string;
  count: number;
}

/** One contract's unified comparison metrics from GET /api/v1/compare. */
export interface CompareContractEntry {
  id: string;
  network: string;
  label: string;
  status: string;
  /** Whether the contract is registered in Sorolens. */
  tracked: boolean;
  /** Whether any indexed data (or a health score) exists yet. */
  has_data: boolean;
  event_count: number;
  invocation_count: number;
  /**
   * Window averages. Null when the selected window has no lifetime source
   * (the "all" comparison, issue #607): they render as "—" instead of a
   * misleading zero. The API always sends numbers for 24h/7d/30d.
   */
  avg_cpu: number | null;
  avg_fee: number | null;
  /** Cached composite health score, or null when not computed yet. */
  health_score: number | null;
  health_components?: HealthScoreResponse["components"];
  last_synced_ledger: number;
  event_volume: CompareVolumePoint[];
  /** Set when this contract's lookups failed while others succeeded. */
  error?: string;
}

export interface CompareResponse {
  window: string;
  contracts: CompareContractEntry[];
}

export type ChannelType = "webhook" | "slack" | "discord" | "pagerduty";

export interface CreateSubscriptionRequest {
  contract_id: string;
  channel_type?: ChannelType;
  /** Required for webhook, slack and discord; optional for pagerduty. */
  webhook_url?: string;
  /** PagerDuty integration key (pagerduty only). */
  routing_key?: string;
  severity_filter?: string;
}

/** Secrets are never returned: webhook_url is masked for slack/discord. */
export interface AlertSubscription {
  id: string;
  contract_id: string;
  channel_type: ChannelType;
  webhook_url: string;
  has_routing_key: boolean;
  severity_filter: string;
  created_at: string;
  updated_at: string;
}

export interface SubscriptionsResponse {
  subscriptions: AlertSubscription[];
}

export type DeliveryStatus = "pending" | "delivered" | "failed";

export interface WebhookDelivery {
  id: string;
  subscription_id: string;
  attempt_number: number;
  status: DeliveryStatus;
  signed_payload?: Record<string, unknown>;
  response_status?: number;
  response_body?: string;
  last_error?: string;
  next_retry_at?: string;
  created_at: string;
  updated_at: string;
}

export interface DeliveriesResponse {
  deliveries: WebhookDelivery[];
  next_cursor: string;
}

// ---- groups (contract portfolios) ------------------------------------------

export interface Group {
  id: string;
  owner_id: string;
  name: string;
  created_at: string;
}

export interface GroupStats {
  group_id: string;
  contract_count: number;
  event_count: number;
  invocation_count: number;
  storage_entry_count: number;
  average_health_score: number;
}

export interface GroupSummary extends Group {
  stats: GroupStats;
}

export interface GroupContract {
  contract_id: string;
  network: string;
  label: string;
  status: string;
  health_score: number | null;
  last_activity_at: string | null;
}

export interface GroupDetail extends Group {
  contracts: GroupContract[];
}

export interface GroupsListResponse {
  groups: GroupSummary[];
}

export interface GroupMembershipResponse {
  group_id: string;
  contract_id: string;
}

export interface GroupDeletedResponse {
  deleted: boolean;
}

// ---- source verification ---------------------------------------------------

export interface VerificationDiagnostic {
  code: string;
  severity: string;
  message: string;
  hint?: string;
}

export interface ContractVerification {
  contract_id: string;
  status: string;
  matched: boolean;
  on_chain_hash?: string;
  compiled_wasm_hash?: string;
  source: {
    kind: string;
    ref?: string;
    digest?: string;
  };
  toolchain: {
    stellar?: string;
    rustc?: string;
    cargo?: string;
  };
  diagnostics: VerificationDiagnostic[];
  build_log?: string;
  submitted_at: string;
  verified_at?: string;
  updated_at: string;
}

/** Aggregated per-contract statistics shown side by side in the compare view. */
export interface CompareStats {
  event_count_24h: number;
  event_count_7d: number;
  invocation_count: number;
  avg_cpu: number;
  avg_fee: number;
  last_activity: string | null;
}

/**
 * One frame of a transaction's cross-contract call tree, as returned by
 * `GET /api/v1/invocations/{tx_hash}/trace`. `span_id` is a deterministic
 * call-path string ("0", "0.0", "0.1", "0.0.0"); the root always has "0" and
 * is backed by the invocations row, every other node by a call_edges row.
 */
export interface TraceNode {
  span_id: string;
  parent_span_id?: string;
  contract_id?: string;
  function_name?: string;
  cpu: number;
  mem: number;
  fee_share: number;
  depth: number;
  children: TraceNode[];
}

export interface TraceResponse {
  tx_hash: string;
  status?: string;
  network?: string;
  ledger: number;
  root: TraceNode;
  edge_count: number;
  /** False when the transaction recorded no cross-contract calls. */
  has_edges: boolean;
  /** True when the indexer's caps dropped frames from the tree. */
  truncated: boolean;
}

// ---- alert rules (rule language) -------------------------------------------

export type RuleSeverity = "Info" | "Warning" | "Critical";

/** A positioned validation problem, rendered next to the editor line. */
export interface RuleDiagnostic {
  message: string;
  hint?: string;
  line: number;
  column: number;
}

/** Response of POST /api/v1/rules/validate and /rules/preview. */
export interface RuleValidation {
  valid: boolean;
  normalized?: string;
  metrics?: string[];
  window?: string;
  errors?: RuleDiagnostic[];
}

/** A stored alert rule. */
export interface AlertRule {
  id: number;
  name: string;
  source: string;
  severity: RuleSeverity;
  contract_id?: string;
  network?: string;
  window?: string;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface RulesResponse {
  rules: AlertRule[];
}

export interface CreateRuleRequest {
  name: string;
  source: string;
  severity?: RuleSeverity;
  contract_id?: string;
  network?: string;
}

/** One entry of the server-side metric catalog. */
export interface RuleMetric {
  name: string;
  unit: string;
  description: string;
}

export interface RuleCatalogResponse {
  metrics: RuleMetric[];
  aggregations: string[];
  networks: string[];
}

/** A curated sample rule from the server-side library. */
export interface RuleLibraryEntry {
  name: string;
  description: string;
  severity: string;
  source: string;
}

export interface RuleLibraryResponse {
  rules: RuleLibraryEntry[];
}

export interface RulePreviewPoint {
  at: string;
  value: number | null;
  fired: boolean;
}

/** Response of POST /api/v1/rules/preview. */
export interface RulePreview {
  valid: boolean;
  fired: boolean;
  op?: string;
  value: number | null;
  threshold: number | null;
  reason?: string;
  window?: string;
  evaluated_at: string;
  points?: RulePreviewPoint[];
  errors?: RuleDiagnostic[];
}

// ---- contract notes (#164) --------------------------------------------------

/** One markdown note attached to a tracked contract. */
export interface ContractNote {
  id: string;
  contract_id: string;
  /** Identity that wrote the note; only they may change it. */
  author: string;
  /** Markdown source. Rendered client-side by lib/markdown.ts. */
  body: string;
  created_at: string;
  updated_at: string;
}

/** Response of GET /api/v1/contracts/{id}/notes. */
export interface ContractNotesResponse {
  contract_id: string;
  notes: ContractNote[];
}
