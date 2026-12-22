import type { OpenAPIDocument } from "./openapi";

export const generatedOpenApiDocument: OpenAPIDocument = {
  openapi: "3.0.3",
  info: {
    title: "Sorolens API",
    version: "1.0.0",
  },
  paths: {
    "/api/v1/invocations/{tx_hash}/trace": {
      get: {
        operationId: "getInvocationTrace",
        summary: "Cross-contract call graph trace for a transaction",
        tags: ["Contracts"],
        parameters: [
          {
            name: "tx_hash",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchdog/subscriptions/{id}/signing-secret": {
      get: {
        operationId: "getSubscriptionSigningSecret",
        summary: "Reveal a subscription signing secret",
        tags: ["Watchdog"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchdog/subscriptions/{id}/rotate": {
      post: {
        operationId: "rotateSubscriptionSigningSecret",
        summary: "Rotate a subscription signing secret",
        tags: ["Watchdog"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/health": {
      get: {
        operationId: "health",
        summary: "Service health probe",
        tags: ["Health"],
        parameters: [],
      },
    },
    "/readyz": {
      get: {
        operationId: "readyz",
        summary: "Readiness probe for postgres and redis",
        tags: ["Health"],
        parameters: [],
      },
    },
    "/graphql": {
      post: {
        operationId: "graphql",
        summary: "Read-only GraphQL endpoint",
        tags: ["GraphQL"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/watched-accounts": {
      get: {
        operationId: "listWatchedAccounts",
        summary: "List watched accounts",
        tags: ["Watched Accounts"],
        parameters: [],
      },
      post: {
        operationId: "addWatchedAccount",
        summary: "Watch an account for new contract deployments",
        tags: ["Watched Accounts"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/watched-accounts/{id}": {
      delete: {
        operationId: "deleteWatchedAccount",
        summary: "Stop watching an account",
        tags: ["Watched Accounts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Stellar account ID to stop watching.",
            type: "string",
          },
        ],
      },
    },
    "/admin/audit": {
      get: {
        operationId: "listAuditEventsRoot",
        summary: "List audit events (admin role only)",
        tags: ["Audit"],
        parameters: [
          {
            name: "from",
            in: "query",
            required: false,
            description:
              "Inclusive lower bound on audit event timestamp (RFC 3339 timestamp with timezone offset, normalized to UTC). Precedes `since` if both are sent.",
            type: "string",
          },
          {
            name: "to",
            in: "query",
            required: false,
            description:
              "Inclusive upper bound on audit event timestamp (RFC 3339 timestamp with timezone offset, normalized to UTC).",
            type: "string",
          },
          {
            name: "since",
            in: "query",
            required: false,
            description:
              "Deprecated alias for `from`. Only events at or after this RFC 3339 timestamp.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque cursor from next_cursor of the previous page.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/admin/audit": {
      get: {
        operationId: "listAuditEvents",
        summary: "List audit events (admin role only)",
        tags: ["Audit"],
        parameters: [
          {
            name: "from",
            in: "query",
            required: false,
            description:
              "Inclusive lower bound on audit event timestamp (RFC 3339 timestamp with timezone offset, normalized to UTC). Precedes `since` if both are sent.",
            type: "string",
          },
          {
            name: "to",
            in: "query",
            required: false,
            description:
              "Inclusive upper bound on audit event timestamp (RFC 3339 timestamp with timezone offset, normalized to UTC).",
            type: "string",
          },
          {
            name: "since",
            in: "query",
            required: false,
            description:
              "Deprecated alias for `from`. Only events at or after this RFC 3339 timestamp.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque cursor from next_cursor of the previous page.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/stats/global": {
      get: {
        operationId: "getGlobalStats",
        summary: "Global index statistics",
        tags: ["Stats"],
        parameters: [],
      },
    },
    "/api/v1/exports": {
      post: {
        operationId: "createExportJob",
        summary: "Create an asynchronous export job",
        tags: ["Exports"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/exports/{id}": {
      get: {
        operationId: "getExportJob",
        summary: "Get export job status and progress",
        tags: ["Exports"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
      delete: {
        operationId: "deleteExportJob",
        summary: "Delete an export job",
        tags: ["Exports"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/exports/{id}/download": {
      get: {
        operationId: "downloadExport",
        summary: "Download completed export file",
        tags: ["Exports"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
          {
            name: "token",
            in: "query",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts": {
      get: {
        operationId: "listContracts",
        summary: "List tracked contracts",
        tags: ["Contracts"],
        parameters: [
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "status",
            in: "query",
            required: false,
            description:
              "Filter by contract status (pending, active, backfilling, error, paused).",
            type: "string",
          },
          {
            name: "tag",
            in: "query",
            required: false,
            description: "Show only contracts carrying this tag.",
            type: "string",
          },
          {
            name: "sort",
            in: "query",
            required: false,
            description:
              "Column to sort by. Defaults to id when omitted; values outside the enum are rejected with 422.",
            type: "string",
          },
          {
            name: "dir",
            in: "query",
            required: false,
            description:
              "Sort direction. Defaults to asc when omitted; values outside the enum are rejected with 422.",
            type: "string",
          },
        ],
      },
      post: {
        operationId: "registerContract",
        summary: "Register a contract for tracking",
        tags: ["Contracts"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/contracts/batch": {
      post: {
        operationId: "batchContracts",
        summary: "Apply a bulk action to many contracts",
        tags: ["Contracts"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/contracts/{id}": {
      get: {
        operationId: "getContract",
        summary: "Get one contract",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
      delete: {
        operationId: "deleteContract",
        summary: "Untrack one contract",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/tags": {
      post: {
        operationId: "addContractTag",
        summary: "Add a tag to a contract",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/contracts/{id}/tags/{tag}": {
      delete: {
        operationId: "removeContractTag",
        summary: "Remove a tag from a contract",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "tag",
            in: "path",
            required: true,
            description: "Tag to remove.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/notes": {
      get: {
        operationId: "listContractNotes",
        summary: "List a contract's notes",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "format",
            in: "query",
            required: false,
            description:
              "Export format (default json). markdown returns one heading per note.",
            type: "string",
            default: "json",
          },
        ],
      },
      post: {
        operationId: "createContractNote",
        summary: "Add a note to a contract",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/contracts/{id}/notes/{noteID}": {
      patch: {
        operationId: "updateContractNote",
        summary: "Rewrite a note",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "noteID",
            in: "path",
            required: true,
            description: "Contract note ID.",
            type: "string",
          },
        ],
        requestBody: {
          example: "{}",
        },
      },
      delete: {
        operationId: "deleteContractNote",
        summary: "Delete a note",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "noteID",
            in: "path",
            required: true,
            description: "Contract note ID.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/events": {
      get: {
        operationId: "listContractEvents",
        summary: "List contract events",
        tags: ["Events"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "type",
            in: "query",
            required: false,
            description: "Event type filter.",
            type: "string",
          },
          {
            name: "from",
            in: "query",
            required: false,
            description: "Lower ledger bound (inclusive).",
            type: "integer",
          },
          {
            name: "to",
            in: "query",
            required: false,
            description: "Upper ledger bound (inclusive).",
            type: "integer",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/events.csv": {
      get: {
        operationId: "exportContractEventsCSV",
        summary: "Export contract events as CSV",
        tags: ["Events"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "type",
            in: "query",
            required: false,
            description: "Event type filter.",
            type: "string",
          },
          {
            name: "from",
            in: "query",
            required: false,
            description:
              "Lower ledger bound (inclusive). Must not exceed `to`.",
            type: "integer",
          },
          {
            name: "to",
            in: "query",
            required: false,
            description:
              "Upper ledger bound (inclusive). Must not be below `from`.",
            type: "integer",
          },
          {
            name: "in_successful_call",
            in: "query",
            required: false,
            description:
              "Filter by successful-call status, using the literal true or false. Omit for either status.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/invocations": {
      get: {
        operationId: "listContractInvocations",
        summary: "List contract invocations",
        tags: ["Invocations"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "status",
            in: "query",
            required: false,
            description: "Invocation status filter.",
            type: "string",
          },
          {
            name: "function_name",
            in: "query",
            required: false,
            description: "Function name filter.",
            type: "string",
          },
          {
            name: "from",
            in: "query",
            required: false,
            description: "Lower ledger bound (inclusive).",
            type: "integer",
          },
          {
            name: "to",
            in: "query",
            required: false,
            description: "Upper ledger bound (inclusive).",
            type: "integer",
          },
          {
            name: "failure_category",
            in: "query",
            required: false,
            description:
              "Show only failed invocations of this category (case-insensitive). Invocations indexed before failure classification existed have no category and never match. An unknown value returns 422.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/invocations/stats": {
      get: {
        operationId: "getContractInvocationStats",
        summary:
          "Aggregate invocation outcomes and resource usage for a contract",
        tags: ["Invocations"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/invocations/{tx_hash}": {
      get: {
        operationId: "getContractInvocation",
        summary: "Get contract invocation details with associated events",
        tags: ["Invocations"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "tx_hash",
            in: "path",
            required: true,
            description: "Hex-encoded transaction hash.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/resource-trend": {
      get: {
        operationId: "getContractResourceTrend",
        summary: "Daily resource usage trend for a contract",
        tags: ["Invocations"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "days",
            in: "query",
            required: false,
            description:
              "Number of trailing UTC days to bucket, including today.",
            type: "integer",
            default: "30",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/storage": {
      get: {
        operationId: "listContractStorage",
        summary: "List contract storage entries",
        tags: ["Storage"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "durability",
            in: "query",
            required: false,
            description: "Storage durability filter.",
            type: "string",
          },
          {
            name: "status",
            in: "query",
            required: false,
            description: "Storage entry status filter.",
            type: "string",
          },
          {
            name: "expiring_within",
            in: "query",
            required: false,
            description:
              "Nonnegative ledger horizon. Selects live entries whose live_until_ledger is inclusively between the contract's last synced ledger and that ledger plus the horizon, before cursor pagination. Missing or zero synced ledger yields an empty page. Zero horizon selects entries expiring at the synced ledger.",
            type: "integer",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/stats": {
      get: {
        operationId: "getContractStats",
        summary: "Per-contract statistics",
        tags: ["Stats"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "window",
            in: "query",
            required: false,
            description:
              "Aggregation window. 7d and 30d map to 7/30 days; anything else is 24 hours.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/forecast": {
      get: {
        operationId: "getContractForecast",
        summary: "Forecast contract usage over the next N days",
        tags: ["Forecast"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "horizon",
            in: "query",
            required: false,
            description:
              "Number of days to forecast (default 30; optional trailing d accepted).",
            type: "integer",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/storage/diff": {
      get: {
        operationId: "getContractStorageDiff",
        summary: "Storage entry diff between two ledgers",
        tags: ["Storage"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "from",
            in: "query",
            required: true,
            description: "Starting ledger sequence.",
            type: "integer",
          },
          {
            name: "to",
            in: "query",
            required: true,
            description:
              "Ending ledger sequence, greater than or equal to from.",
            type: "integer",
          },
          {
            name: "prefix",
            in: "query",
            required: false,
            description:
              "Only include keys whose decoded form or XDR starts with this prefix.",
            type: "string",
          },
          {
            name: "durability",
            in: "query",
            required: false,
            description: "Only include entries of this durability.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/invocations/simulate": {
      post: {
        operationId: "simulateContractInvocation",
        summary: "Dry-run an invocation against indexed state",
        tags: ["Invocations"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/contracts/{id}/snapshot": {
      get: {
        operationId: "getContractSnapshot",
        summary: "Snapshot of contract storage at a historical ledger",
        tags: ["Snapshots"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "ledger",
            in: "query",
            required: true,
            description: "Ledger to snap (greater than zero).",
            type: "integer",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/verify": {
      post: {
        operationId: "verifyContractSource",
        summary: "Verify contract source against the on-chain Wasm hash",
        tags: ["Verification"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/contracts/{id}/verification": {
      get: {
        operationId: "getContractVerification",
        summary: "Read the stored source verification for a contract",
        tags: ["Verification"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/stream": {
      get: {
        operationId: "streamContractEvents",
        summary: "Poll the most recent contract events",
        tags: ["Events"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/me/api-keys": {
      get: {
        operationId: "listMyApiKeys",
        summary: "List the signed-in user's API keys",
        tags: ["API Keys"],
        parameters: [],
      },
      post: {
        operationId: "createMyApiKey",
        summary: "Create an API key for the signed-in user",
        tags: ["API Keys"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/me/api-keys/{id}": {
      delete: {
        operationId: "revokeMyApiKey",
        summary: "Revoke one of the signed-in user's API keys",
        tags: ["API Keys"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/api-keys": {
      get: {
        operationId: "listApiKeys",
        summary: "List API keys",
        tags: ["API Keys"],
        parameters: [
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
        ],
      },
      post: {
        operationId: "createApiKey",
        summary: "Create an API key",
        tags: ["API Keys"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/api-keys/{id}": {
      get: {
        operationId: "getApiKey",
        summary: "Get an API key",
        tags: ["API Keys"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "API key ID.",
            type: "string",
          },
        ],
      },
      delete: {
        operationId: "revokeApiKey",
        summary: "Revoke an API key",
        tags: ["API Keys"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "API key ID.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/api-keys/{id}/rotate": {
      post: {
        operationId: "rotateApiKey",
        summary: "Rotate an API key",
        tags: ["API Keys"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "API key ID.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/usage": {
      get: {
        operationId: "getApiKeyUsage",
        summary: "Get API key usage metrics and quota status",
        tags: ["API Keys"],
        parameters: [
          {
            name: "key_id",
            in: "query",
            required: false,
            description:
              "API key ID to query. Required when calling with user/session auth; optional when authenticating with an API key (defaults to calling key). Querying another key requires admin:* scope.",
            type: "string",
          },
          {
            name: "from",
            in: "query",
            required: false,
            description:
              "Start of date range (RFC3339 timestamp or YYYY-MM-DD). Defaults to 30 days ago.",
            type: "string",
          },
          {
            name: "to",
            in: "query",
            required: false,
            description:
              "End of date range (RFC3339 timestamp or YYYY-MM-DD). Defaults to now.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/admin/keys": {
      get: {
        operationId: "listApiKeysAdmin",
        summary: "List API keys (admin role only)",
        tags: ["API Keys"],
        parameters: [
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
        ],
      },
      post: {
        operationId: "createApiKeyAdmin",
        summary: "Create an API key (admin role only)",
        tags: ["API Keys"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/admin/keys/{id}": {
      get: {
        operationId: "getApiKeyAdmin",
        summary: "Get an API key (admin role only)",
        tags: ["API Keys"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
      delete: {
        operationId: "revokeApiKeyAdmin",
        summary: "Revoke an API key (admin role only)",
        tags: ["API Keys"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/admin/keys/{id}/rotate": {
      post: {
        operationId: "rotateApiKeyAdmin",
        summary: "Rotate an API key (admin role only)",
        tags: ["API Keys"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchlist": {
      get: {
        operationId: "listWatchlist",
        summary: "List the caller's watchlist",
        tags: ["Watchlist"],
        parameters: [],
      },
      post: {
        operationId: "addToWatchlist",
        summary: "Add a contract to the caller's watchlist",
        tags: ["Watchlist"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/watchlist/{contractId}": {
      delete: {
        operationId: "removeFromWatchlist",
        summary: "Remove a contract from the caller's watchlist",
        tags: ["Watchlist"],
        parameters: [
          {
            name: "contractId",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchlist/{contractId}/status": {
      get: {
        operationId: "getWatchlistStatus",
        summary: "Check watchlist membership for a contract",
        tags: ["Watchlist"],
        parameters: [
          {
            name: "contractId",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/groups": {
      get: {
        operationId: "listGroups",
        summary: "List the caller's contract groups with aggregate statistics",
        tags: ["Groups"],
        parameters: [],
      },
      post: {
        operationId: "createGroup",
        summary: "Create a contract group",
        tags: ["Groups"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/groups/{id}": {
      get: {
        operationId: "getGroup",
        summary: "Get a group with its member contracts",
        tags: ["Groups"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Group ID.",
            type: "string",
          },
          {
            name: "format",
            in: "query",
            required: false,
            description: "Response format. Accept: text/csv also selects CSV.",
            type: "string",
            default: "json",
          },
        ],
      },
      patch: {
        operationId: "updateGroup",
        summary: "Rename a group",
        tags: ["Groups"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Group ID.",
            type: "string",
          },
        ],
        requestBody: {
          example: "{}",
        },
      },
      delete: {
        operationId: "deleteGroup",
        summary: "Delete a group and its memberships",
        tags: ["Groups"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Group ID.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/groups/{id}/contracts": {
      post: {
        operationId: "addGroupContract",
        summary: "Add a contract to a group",
        tags: ["Groups"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Group ID.",
            type: "string",
          },
        ],
        requestBody: {
          example: "{}",
        },
      },
      delete: {
        operationId: "removeGroupContract",
        summary: "Remove a contract from a group",
        tags: ["Groups"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Group ID.",
            type: "string",
          },
        ],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/groups/{id}/contracts/{contractId}": {
      delete: {
        operationId: "removeGroupContractByPath",
        summary: "Remove a contract from a group (path form)",
        tags: ["Groups"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Group ID.",
            type: "string",
          },
          {
            name: "contractId",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/groups/{id}/stats": {
      get: {
        operationId: "getGroupStats",
        summary: "Aggregate statistics across a group's contracts",
        tags: ["Groups"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Group ID.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchdog/stats": {
      get: {
        operationId: "getWatchdogStats",
        summary: "Watchdog statistics",
        tags: ["Watchdog"],
        parameters: [
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchdog/alerts": {
      get: {
        operationId: "listWatchdogAlerts",
        summary: "List watchdog alerts",
        tags: ["Watchdog"],
        parameters: [
          {
            name: "severity",
            in: "query",
            required: false,
            description: "Severity filter.",
            type: "string",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Maximum alerts to return (default 100).",
            type: "integer",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description:
              "Opaque alert cursor from a previous page's next_cursor.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchdog/contracts": {
      get: {
        operationId: "listMonitoredContracts",
        summary: "List monitored contracts",
        tags: ["Watchdog"],
        parameters: [
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchdog/contracts/{id}": {
      get: {
        operationId: "getMonitoredContract",
        summary: "Get one monitored contract",
        tags: ["Watchdog"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchdog/contracts/{id}/health": {
      get: {
        operationId: "listContractHealthChecks",
        summary: "List health checks for a monitored contract",
        tags: ["Watchdog"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Maximum checks to return (default 100).",
            type: "integer",
          },
        ],
      },
    },
    "/api/v1/watchdog/contracts/{id}/alerts": {
      get: {
        operationId: "listContractAlerts",
        summary: "List alerts for a monitored contract",
        tags: ["Watchdog"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "severity",
            in: "query",
            required: false,
            type: "string",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            type: "integer",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description:
              "Opaque alert cursor from a previous page's next_cursor.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/events/recent": {
      get: {
        operationId: "recentEvents",
        summary: "Newest events across every tracked contract",
        tags: ["Live"],
        parameters: [
          {
            name: "limit",
            in: "query",
            required: false,
            type: "integer",
            default: "50",
          },
        ],
      },
    },
    "/api/v1/stats/activity": {
      get: {
        operationId: "liveActivity",
        summary: "Per-contract events per minute (sparklines and leaderboard)",
        tags: ["Live"],
        parameters: [
          {
            name: "minutes",
            in: "query",
            required: false,
            type: "integer",
            default: "30",
          },
        ],
      },
    },
    "/api/v1/contracts/validate": {
      post: {
        operationId: "validateContract",
        summary: "Validate a contract id before tracking it",
        tags: ["Contracts"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v2/stats/global": {
      get: {
        operationId: "v2GlobalStats",
        summary: "Network-wide summary",
        tags: ["API v2"],
        parameters: [],
      },
    },
    "/api/v2/stats/activity": {
      get: {
        operationId: "v2LiveActivity",
        summary: "Per-contract events per minute",
        tags: ["API v2"],
        parameters: [
          {
            name: "minutes",
            in: "query",
            required: false,
            description: "Window size in one-minute buckets.",
            type: "integer",
            default: "30",
          },
        ],
      },
    },
    "/api/v2/events/recent": {
      get: {
        operationId: "v2RecentEvents",
        summary: "Newest events across every tracked contract",
        tags: ["API v2"],
        parameters: [
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
        ],
      },
    },
    "/api/v2/exports": {
      post: {
        operationId: "createExportJobV2",
        summary: "Create an asynchronous export job",
        tags: ["Exports"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v2/exports/{id}": {
      get: {
        operationId: "getExportJobV2",
        summary: "Get export job status and progress",
        tags: ["Exports"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
      delete: {
        operationId: "deleteExportJobV2",
        summary: "Delete an export job",
        tags: ["Exports"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v2/exports/{id}/download": {
      get: {
        operationId: "downloadExportV2",
        summary: "Download completed export file",
        tags: ["Exports"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
          {
            name: "token",
            in: "query",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v2/contracts": {
      get: {
        operationId: "v2ListContracts",
        summary: "List tracked contracts",
        tags: ["API v2"],
        parameters: [
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque cursor taken from `pagination.next_cursor`.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description:
              "Network filter; omitted or `all` means every network.",
            type: "string",
          },
          {
            name: "status",
            in: "query",
            required: false,
            description: "Status filter, e.g. `active`.",
            type: "string",
          },
        ],
      },
      post: {
        operationId: "v2RegisterContract",
        summary: "Register a contract for tracking",
        tags: ["API v2"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v2/contracts/validate": {
      post: {
        operationId: "v2ValidateContract",
        summary: "Validate a contract id before tracking it",
        tags: ["API v2"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v2/contracts/{id}": {
      get: {
        operationId: "v2GetContract",
        summary: "Get one contract",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
      delete: {
        operationId: "v2DeleteContract",
        summary: "Untrack one contract",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/events": {
      get: {
        operationId: "v2ListEvents",
        summary: "List a contract's events",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque cursor taken from `pagination.next_cursor`.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description:
              "Network filter; omitted or `all` means every network.",
            type: "string",
          },
          {
            name: "type",
            in: "query",
            required: false,
            type: "string",
          },
          {
            name: "from",
            in: "query",
            required: false,
            type: "integer",
          },
          {
            name: "to",
            in: "query",
            required: false,
            type: "integer",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/invocations": {
      get: {
        operationId: "v2ListInvocations",
        summary: "List a contract's invocations",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque cursor taken from `pagination.next_cursor`.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description:
              "Network filter; omitted or `all` means every network.",
            type: "string",
          },
          {
            name: "status",
            in: "query",
            required: false,
            type: "string",
          },
          {
            name: "function_name",
            in: "query",
            required: false,
            description: "Renamed from v1's `fn`; `fn` is still accepted.",
            type: "string",
          },
          {
            name: "from",
            in: "query",
            required: false,
            type: "integer",
          },
          {
            name: "to",
            in: "query",
            required: false,
            type: "integer",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/storage": {
      get: {
        operationId: "v2ListStorageEntries",
        summary: "List a contract's storage entries",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque cursor taken from `pagination.next_cursor`.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description:
              "Network filter; omitted or `all` means every network.",
            type: "string",
          },
          {
            name: "durability",
            in: "query",
            required: false,
            type: "string",
          },
          {
            name: "status",
            in: "query",
            required: false,
            type: "string",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/resource-trend": {
      get: {
        operationId: "getContractResourceTrendV2",
        summary: "Daily resource usage trend for a contract (v2)",
        tags: ["Invocations"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "days",
            in: "query",
            required: false,
            description:
              "Number of trailing UTC days to bucket, including today.",
            type: "integer",
            default: "30",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/stats": {
      get: {
        operationId: "v2ContractStats",
        summary: "Per-contract statistics",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "window",
            in: "query",
            required: false,
            type: "string",
            default: "24h",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/upgrades": {
      get: {
        operationId: "v2ListContractUpgrades",
        summary: "Wasm-hash upgrade history",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "wasm_hash",
            in: "query",
            required: false,
            description:
              "Optional 64-character hex Wasm hash filter matching the recorded new hash (to_hash).",
            type: "string",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/health-score": {
      get: {
        operationId: "v2GetContractHealthScore",
        summary: "Cached composite health score",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/forecast": {
      get: {
        operationId: "v2ContractForecast",
        summary: "Cost and usage forecast (v1 shape)",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "horizon",
            in: "query",
            required: false,
            type: "string",
            default: "30d",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/snapshot": {
      get: {
        operationId: "v2ContractSnapshot",
        summary: "Storage snapshot at a ledger (v1 shape)",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "ledger",
            in: "query",
            required: true,
            type: "integer",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/stream": {
      get: {
        operationId: "v2StreamEvents",
        summary: "The 20 newest events, bounded (v1 shape)",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/graph": {
      get: {
        operationId: "v2ContractGraph",
        summary: "Contract dependency graph (v1 shape)",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "direction",
            in: "query",
            required: false,
            description:
              "Limit edges to direct callers (incoming), direct callees (outgoing), or both (default).",
            type: "string",
            default: "both",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/event-schemas": {
      get: {
        operationId: "v2ContractEventSchemas",
        summary: "Inferred and declared event schemas for a contract (v2)",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "topic",
            in: "query",
            required: false,
            description:
              "Exact decoded topic name to match against event schemas.",
            type: "string",
          },
        ],
      },
    },
    "/api/v2/watchlist": {
      get: {
        operationId: "v2ListWatchlist",
        summary: "List the caller's watchlist",
        tags: ["API v2"],
        parameters: [],
      },
      post: {
        operationId: "v2AddToWatchlist",
        summary: "Add a contract to the caller's watchlist",
        tags: ["API v2"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v2/watchlist/{contractId}": {
      delete: {
        operationId: "v2RemoveFromWatchlist",
        summary: "Remove a contract from the caller's watchlist",
        tags: ["API v2"],
        parameters: [
          {
            name: "contractId",
            in: "path",
            required: true,
            description: "Contract ID in the watchlist path.",
            type: "string",
          },
        ],
      },
    },
    "/api/v2/watchlist/{contractId}/status": {
      get: {
        operationId: "v2WatchlistStatus",
        summary: "Whether a contract is in the caller's watchlist",
        tags: ["API v2"],
        parameters: [
          {
            name: "contractId",
            in: "path",
            required: true,
            description: "Contract ID in the watchlist path.",
            type: "string",
          },
        ],
      },
    },
    "/api/v2/watchdog/stats": {
      get: {
        operationId: "v2WatchdogStats",
        summary: "Watchdog monitoring summary",
        tags: ["API v2"],
        parameters: [
          {
            name: "network",
            in: "query",
            required: false,
            description:
              "Network filter; omitted or `all` means every network.",
            type: "string",
          },
        ],
      },
    },
    "/api/v2/watchdog/alerts": {
      get: {
        operationId: "v2ListWatchdogAlerts",
        summary: "All watchdog alerts",
        tags: ["API v2"],
        parameters: [
          {
            name: "network",
            in: "query",
            required: false,
            description:
              "Network filter; omitted or `all` means every network.",
            type: "string",
          },
          {
            name: "severity",
            in: "query",
            required: false,
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
        ],
      },
    },
    "/api/v2/watchdog/contracts": {
      get: {
        operationId: "v2ListMonitoredContracts",
        summary: "List monitored contracts",
        tags: ["API v2"],
        parameters: [
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque cursor taken from `pagination.next_cursor`.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description:
              "Network filter; omitted or `all` means every network.",
            type: "string",
          },
        ],
      },
    },
    "/api/v2/watchdog/contracts/{id}": {
      get: {
        operationId: "v2GetMonitoredContract",
        summary: "Get one monitored contract",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v2/watchdog/contracts/{id}/health": {
      get: {
        operationId: "v2ListHealthChecks",
        summary: "Health checks for a monitored contract",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
        ],
      },
    },
    "/api/v2/watchdog/contracts/{id}/alerts": {
      get: {
        operationId: "v2ListContractAlerts",
        summary: "Alerts for one monitored contract",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
          },
        ],
      },
    },
    "/api/v2/integrations": {
      get: {
        operationId: "v2ListIntegrations",
        summary: "List notification integrations (v2 passthrough)",
        tags: ["Integrations"],
        parameters: [],
      },
    },
    "/api/v2/integrations/{id}/test": {
      post: {
        operationId: "v2TestIntegration",
        summary: "Send a test message through an integration (v2 passthrough)",
        tags: ["Integrations"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v2/me/api-keys": {
      get: {
        operationId: "v2ListMyApiKeys",
        summary: "List the signed-in user's API keys (v2 passthrough)",
        tags: ["API Keys"],
        parameters: [],
      },
      post: {
        operationId: "v2CreateMyApiKey",
        summary: "Create an API key for the signed-in user (v2 passthrough)",
        tags: ["API Keys"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v2/me/api-keys/{id}": {
      delete: {
        operationId: "v2RevokeMyApiKey",
        summary: "Revoke one of the signed-in user's API keys (v2 passthrough)",
        tags: ["API Keys"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v2/push/subscriptions": {
      get: {
        operationId: "v2ListPushSubscriptions",
        summary: "List the caller's push subscriptions (v2 passthrough)",
        tags: ["Push"],
        parameters: [],
      },
      post: {
        operationId: "v2CreatePushSubscription",
        summary: "Register a push subscription (v2 passthrough)",
        tags: ["Push"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
      delete: {
        operationId: "v2DeletePushSubscription",
        summary: "Unsubscribe a push endpoint (v2 passthrough)",
        tags: ["Push"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v2/push/subscriptions/dispatch": {
      get: {
        operationId: "v2ListPushSubscriptionsForDispatch",
        summary: "List every subscription for the dispatcher (v2 passthrough)",
        tags: ["Push"],
        parameters: [],
      },
      delete: {
        operationId: "v2DeletePushSubscriptionForDispatch",
        summary: "Prune an expired subscription (v2 passthrough)",
        tags: ["Push"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v2/api-keys": {
      get: {
        operationId: "v2ListAPIKeys",
        summary: "List API key metadata (admin)",
        tags: ["API v2"],
        parameters: [],
      },
      post: {
        operationId: "v2CreateAPIKey",
        summary: "Create an API key (admin)",
        tags: ["API v2"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v2/api-keys/{id}": {
      get: {
        operationId: "v2GetAPIKey",
        summary: "Get an API key (admin)",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
      delete: {
        operationId: "v2RevokeAPIKey",
        summary: "Revoke an API key (admin)",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v2/api-keys/{id}/rotate": {
      post: {
        operationId: "v2RotateAPIKey",
        summary: "Rotate an API key (admin)",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v2/usage": {
      get: {
        operationId: "v2GetApiKeyUsage",
        summary: "Get API key usage metrics and quota status (v2 passthrough)",
        tags: ["API v2"],
        parameters: [
          {
            name: "key_id",
            in: "query",
            required: false,
            type: "string",
          },
          {
            name: "from",
            in: "query",
            required: false,
            type: "string",
          },
          {
            name: "to",
            in: "query",
            required: false,
            type: "string",
          },
        ],
      },
    },
    "/api/v2/admin/keys": {
      get: {
        operationId: "v2AdminListKeys",
        summary: "List API keys (admin role, v1 shape)",
        tags: ["API v2"],
        parameters: [],
      },
      post: {
        operationId: "v2AdminCreateKey",
        summary: "Create an API key (admin role, v1 shape)",
        tags: ["API v2"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v2/admin/keys/{id}": {
      get: {
        operationId: "v2AdminGetKey",
        summary: "Get an API key (admin role, v1 shape)",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
      delete: {
        operationId: "v2AdminRevokeKey",
        summary: "Revoke an API key (admin role, v1 shape)",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v2/admin/keys/{id}/rotate": {
      post: {
        operationId: "v2AdminRotateKey",
        summary: "Rotate an API key (admin role, v1 shape)",
        tags: ["API v2"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/dlq": {
      get: {
        operationId: "listFailedEvents",
        summary: "List dead-lettered indexer events",
        tags: ["DLQ"],
        parameters: [
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50).",
            type: "integer",
          },
        ],
      },
    },
    "/api/v1/dlq/{id}/requeue": {
      post: {
        operationId: "requeueFailedEvent",
        summary: "Requeue a dead-lettered event",
        tags: ["DLQ"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "The DLQ row's surrogate id.",
            type: "integer",
          },
        ],
      },
    },
    "/api/v1/indexer/parked/requeue": {
      post: {
        operationId: "requeueParkedTransactions",
        summary: "Requeue parked indexer transactions",
        tags: ["DLQ"],
        parameters: [
          {
            name: "network",
            in: "query",
            required: false,
            description: "Only requeue transactions of this network.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/labels": {
      get: {
        operationId: "get_/api/v1/labels",
        summary: "Search visible account labels",
        tags: ["Other"],
        parameters: [
          {
            name: "query",
            in: "query",
            required: false,
            type: "string",
          },
          {
            name: "scope",
            in: "query",
            required: false,
            type: "string",
          },
        ],
      },
      post: {
        operationId: "post_/api/v1/labels",
        summary: "Create or update an account label",
        tags: ["Other"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/push/subscriptions": {
      get: {
        operationId: "listPushSubscriptions",
        summary: "List the caller's persistent Web Push subscriptions",
        tags: ["Push"],
        parameters: [],
      },
      post: {
        operationId: "createPushSubscription",
        summary: "Register or update a browser Web Push subscription",
        tags: ["Push"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
      delete: {
        operationId: "deletePushSubscription",
        summary: "Unsubscribe a browser endpoint",
        tags: ["Push"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/push/subscriptions/dispatch": {
      get: {
        operationId: "listPushSubscriptionsForDispatch",
        summary: "List every subscription for the internal push dispatcher",
        tags: ["Push"],
        parameters: [],
      },
      delete: {
        operationId: "deletePushSubscriptionForDispatch",
        summary: "Prune an expired subscription reported by a push service",
        tags: ["Push"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/resolve": {
      get: {
        operationId: "get_/api/v1/resolve",
        summary: "Resolve a visible label to its Stellar identifier",
        tags: ["Other"],
        parameters: [
          {
            name: "query",
            in: "query",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/health": {
      get: {
        operationId: "apiHealth",
        summary: "Health probe with postgres and redis reachability",
        tags: ["Health"],
        parameters: [],
      },
    },
    "/api/v1/auth/session": {
      post: {
        operationId: "createSession",
        summary: "Mint a workspace session token",
        tags: ["Auth"],
        parameters: [],
      },
    },
    "/api/version": {
      get: {
        operationId: "getVersion",
        summary: "Build metadata for the running API instance",
        tags: ["Version"],
        parameters: [],
      },
    },
    "/metrics": {
      get: {
        operationId: "getMetrics",
        summary: "Prometheus metrics",
        tags: ["Operations"],
        parameters: [],
      },
    },
    "/integrations/slack/commands": {
      post: {
        operationId: "slackCommand",
        summary: "Slack slash command",
        tags: ["Integrations"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/events": {
      get: {
        operationId: "listAllEvents",
        summary: "List events across all tracked contracts",
        tags: ["Events"],
        parameters: [
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            type: "integer",
            default: "50",
          },
          {
            name: "contract_id",
            in: "query",
            required: false,
            description:
              "Contract ID prefix (case-insensitive); a full ID matches one contract.",
            type: "string",
          },
          {
            name: "type",
            in: "query",
            required: false,
            type: "string",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "from",
            in: "query",
            required: false,
            description:
              "Inclusive lower bound on ledger_closed_at (RFC 3339 timestamp with timezone offset, normalized to UTC). Precedes `since` if both are sent.",
            type: "string",
          },
          {
            name: "to",
            in: "query",
            required: false,
            description:
              "Inclusive upper bound on ledger_closed_at (RFC 3339 timestamp with timezone offset, normalized to UTC). Precedes `until` if both are sent.",
            type: "string",
          },
          {
            name: "since",
            in: "query",
            required: false,
            description:
              "Deprecated alias for `from`. Inclusive lower bound on ledger_closed_at (RFC 3339).",
            type: "string",
          },
          {
            name: "until",
            in: "query",
            required: false,
            description:
              "Deprecated alias for `to`. Inclusive upper bound on ledger_closed_at (RFC 3339).",
            type: "string",
          },
          {
            name: "filter",
            in: "query",
            required: false,
            description:
              "Advanced filter expression (issue #787). Supports topic equality\n(`topic[N]=VALUE`) and decoded-value numeric comparisons\n(`value.field>=number`). Multiple clauses may be combined with `;`.\n",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/events/search": {
      get: {
        operationId: "searchEventValues",
        summary: "Full-text search over decoded event values",
        tags: ["Events"],
        parameters: [
          {
            name: "q",
            in: "query",
            required: true,
            description:
              "Full-text search query (simple dictionary, prefix matching).",
            type: "string",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            type: "integer",
            default: "50",
          },
        ],
      },
    },
    "/api/v1/invocations": {
      get: {
        operationId: "listAllInvocations",
        summary: "List invocations across all tracked contracts",
        tags: ["Invocations"],
        parameters: [
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            type: "integer",
            default: "50",
          },
          {
            name: "contract_id",
            in: "query",
            required: false,
            description: "Filter to a specific contract ID.",
            type: "string",
          },
          {
            name: "fn",
            in: "query",
            required: false,
            description: "Function name filter.",
            type: "string",
          },
          {
            name: "status",
            in: "query",
            required: false,
            description: "Invocation status filter.",
            type: "string",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "from",
            in: "query",
            required: false,
            description: "Lower ledger bound (inclusive).",
            type: "integer",
          },
          {
            name: "to",
            in: "query",
            required: false,
            description: "Upper ledger bound (inclusive).",
            type: "integer",
          },
          {
            name: "since",
            in: "query",
            required: false,
            description:
              "Inclusive lower bound on ledger_closed_at (RFC 3339).",
            type: "string",
          },
          {
            name: "until",
            in: "query",
            required: false,
            description:
              "Inclusive upper bound on ledger_closed_at (RFC 3339).",
            type: "string",
          },
          {
            name: "failure_category",
            in: "query",
            required: false,
            description:
              "Show only failed invocations of this category (case-insensitive). Invocations indexed before failure classification existed have no category and never match. An unknown value returns 422.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/transactions/{hash}": {
      get: {
        operationId: "getTransaction",
        summary: "Get transaction details",
        tags: ["Transactions"],
        parameters: [
          {
            name: "hash",
            in: "path",
            required: true,
            description: "64-character lowercase hex transaction hash.",
            type: "string",
          },
          {
            name: "summary",
            in: "query",
            required: false,
            description:
              "Return activity counts instead of the invocation, events and trace.",
            type: "string",
            default: "false",
          },
        ],
      },
    },
    "/api/v2/transactions/{hash}": {
      get: {
        operationId: "getTransactionV2",
        summary: "Get transaction details (v2)",
        tags: ["Transactions"],
        parameters: [
          {
            name: "hash",
            in: "path",
            required: true,
            type: "string",
          },
          {
            name: "summary",
            in: "query",
            required: false,
            description:
              "Return activity counts instead of the invocation, events and trace.",
            type: "string",
            default: "false",
          },
        ],
      },
    },
    "/api/v1/ledgers/{sequence}": {
      get: {
        operationId: "getLedger",
        summary: "Get ledger summary",
        tags: ["Ledgers"],
        parameters: [
          {
            name: "sequence",
            in: "path",
            required: true,
            description: "Ledger sequence number.",
            type: "integer",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
        ],
      },
    },
    "/api/v2/ledgers/{sequence}": {
      get: {
        operationId: "getLedgerV2",
        summary: "Get ledger summary (v2)",
        tags: ["Ledgers"],
        parameters: [
          {
            name: "sequence",
            in: "path",
            required: true,
            type: "integer",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/transfers": {
      get: {
        operationId: "listTokenTransfers",
        summary: "List SEP-41 token transfers",
        tags: ["Tokens"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "type",
            in: "query",
            required: false,
            description: "Filter by transfer type.",
            type: "string",
          },
          {
            name: "from",
            in: "query",
            required: false,
            description: "Lower ledger bound (inclusive).",
            type: "integer",
          },
          {
            name: "to",
            in: "query",
            required: false,
            description: "Upper ledger bound (inclusive).",
            type: "integer",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            type: "integer",
            default: "50",
          },
          {
            name: "tx_hash",
            in: "query",
            required: false,
            description:
              "Exact transaction hash match; case-insensitive hexadecimal input is normalized to lowercase.",
            type: "string",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/transfers": {
      get: {
        operationId: "listTokenTransfersV2",
        summary: "List SEP-41 token transfers (v2)",
        tags: ["Tokens"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "tx_hash",
            in: "query",
            required: false,
            description:
              "Exact transaction hash match; case-insensitive hexadecimal input is normalized to lowercase.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/holders": {
      get: {
        operationId: "listTokenHolders",
        summary: "List SEP-41 token holders",
        tags: ["Tokens"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description:
              "Holder address of the last entry on the previous page.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            type: "integer",
            default: "50",
          },
        ],
      },
    },
    "/api/v2/contracts/{id}/holders": {
      get: {
        operationId: "listTokenHoldersV2",
        summary: "List SEP-41 token holders (v2)",
        tags: ["Tokens"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/search": {
      get: {
        operationId: "get_/api/v1/search",
        summary: "Search contracts",
        tags: ["Contracts"],
        parameters: [
          {
            name: "q",
            in: "query",
            required: true,
            description: "Search query",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Maximum number of results",
            type: "integer",
            default: "10",
          },
        ],
      },
    },
    "/api/v1/compare": {
      get: {
        operationId: "compareContracts",
        summary: "Compare up to four contracts side by side",
        tags: ["Stats"],
        parameters: [
          {
            name: "ids",
            in: "query",
            required: true,
            description: "1 to 4 comma-separated contract IDs.",
            type: "string",
          },
          {
            name: "window",
            in: "query",
            required: false,
            type: "string",
            default: "24h",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/snapshot.json": {
      get: {
        operationId: "exportContractSnapshot",
        summary: "Portable JSON export of a contract's current state",
        tags: ["Snapshots"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/upgrades": {
      get: {
        operationId: "listContractUpgrades",
        summary: "List Wasm code upgrades for a contract",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Page size (default 50, clamped to 200).",
            type: "integer",
            default: "50",
          },
          {
            name: "wasm_hash",
            in: "query",
            required: false,
            description:
              "Optional 64-character hex Wasm hash filter matching the recorded new hash (to_hash).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/health-score": {
      get: {
        operationId: "getContractHealthScore",
        summary: "Get a contract's composite 0-100 health score",
        tags: ["Stats"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "history_limit",
            in: "query",
            required: false,
            description:
              "Maximum number of recorded hourly snapshots to return, oldest first. Omit together with history_since to skip history.",
            type: "integer",
          },
          {
            name: "history_since",
            in: "query",
            required: false,
            description:
              "Inclusive RFC 3339 computed-at cutoff, applied before history_limit. Requests history with a default limit of 24 when history_limit is omitted; the current score is unchanged.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/summary": {
      get: {
        operationId: "getContractSummary",
        summary: "Get a contract's dashboard summary",
        tags: ["Stats"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/graph": {
      get: {
        operationId: "getContractGraph",
        summary: "Get the contract's cross-contract call graph",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "direction",
            in: "query",
            required: false,
            description:
              "Limit edges to direct callers (incoming), direct callees (outgoing), or both (default).",
            type: "string",
            default: "both",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/changelog": {
      get: {
        operationId: "getContractChangelog",
        summary: "Get a contract's Wasm hash changelog",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/changelog/feed": {
      get: {
        operationId: "getContractChangelogFeed",
        summary: "Atom feed of a contract's Wasm hash changes",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/changelog/badge": {
      get: {
        operationId: "getContractChangelogBadge",
        summary: "Get a Wasm hash badge SVG for a contract",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/spec": {
      get: {
        operationId: "getContractSpec",
        summary: "Get a contract's parsed SEP-48 interface spec",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "metadata",
            in: "query",
            required: false,
            description:
              "Return only the contract ID, Wasm hash and parse time; omit the spec tree.",
            type: "string",
            default: "false",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/event-schemas": {
      get: {
        operationId: "getContractEventSchemas",
        summary: "Get inferred and declared event schemas for a contract",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "topic",
            in: "query",
            required: false,
            description:
              "Exact decoded topic name to match against event schemas.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/wasm": {
      get: {
        operationId: "getContractWasm",
        summary: "Download the contract's cached Wasm binary",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/contracts/{id}/ttl-history": {
      get: {
        operationId: "listContractTTLHistory",
        summary: "List TTL extension and restore operations for a contract",
        tags: ["Contracts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            type: "integer",
            default: "50",
          },
          {
            name: "key_xdr",
            in: "query",
            required: false,
            description:
              "Exact base64 storage key match. Omit or leave empty for all keys; cursor format is unchanged.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/stream/events": {
      get: {
        operationId: "streamAllEvents",
        summary: "Stream new events (Server-Sent Events)",
        tags: ["Events"],
        parameters: [
          {
            name: "contract_id",
            in: "query",
            required: false,
            description: "Only stream events for this contract.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/subscribe": {
      get: {
        operationId: "subscribeEventsWS",
        summary: "Subscribe to real-time events (WebSocket)",
        tags: ["Events"],
        parameters: [],
      },
    },
    "/api/v1/watchdog/contracts/{id}/uptime": {
      get: {
        operationId: "getContractUptime",
        summary: "Get uptime percentage for a monitored contract",
        tags: ["Watchdog"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "window",
            in: "query",
            required: false,
            description:
              "Time window over which to compute uptime (default 24h).",
            type: "string",
          },
          {
            name: "as_of",
            in: "query",
            required: false,
            description:
              "Optional RFC 3339 UTC endpoint for the window calculation (defaults to now).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchdog/subscriptions": {
      get: {
        operationId: "listAlertSubscriptions",
        summary: "List alert notification subscriptions",
        tags: ["Notifications"],
        parameters: [],
      },
      post: {
        operationId: "createAlertSubscription",
        summary: "Subscribe a channel to a contract's alerts",
        tags: ["Notifications"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/watchdog/subscriptions/{id}": {
      delete: {
        operationId: "deleteAlertSubscription",
        summary: "Delete an alert subscription",
        tags: ["Notifications"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchdog/subscriptions/{id}/deliveries": {
      get: {
        operationId: "listWebhookDeliveries",
        summary: "List webhook deliveries for a subscription",
        tags: ["Notifications"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Subscription ID",
            type: "string",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            type: "integer",
            default: "50",
          },
          {
            name: "status_class",
            in: "query",
            required: false,
            description:
              "Narrows the page to one HTTP response class, or to deliveries with no response at all (a timeout or connection refusal).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchdog/subscriptions/{id}/deliveries/{deliveryID}": {
      get: {
        operationId: "getWebhookDelivery",
        summary: "Get a single webhook delivery record",
        tags: ["Notifications"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Subscription ID",
            type: "string",
          },
          {
            name: "deliveryID",
            in: "path",
            required: true,
            description: "Delivery ID",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/watchdog/subscriptions/{id}/deliveries/{deliveryID}/retry": {
      post: {
        operationId: "retryWebhookDelivery",
        summary: "Manually retry a failed webhook delivery",
        tags: ["Notifications"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Subscription ID",
            type: "string",
          },
          {
            name: "deliveryID",
            in: "path",
            required: true,
            description: "Delivery ID",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/integrations": {
      get: {
        operationId: "listIntegrations",
        summary: "List notification integrations",
        tags: ["Integrations"],
        parameters: [],
      },
    },
    "/api/v1/integrations/{id}/test": {
      post: {
        operationId: "testIntegration",
        summary: "Send a test message through an integration",
        tags: ["Integrations"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/alerts": {
      get: {
        operationId: "listAlerts",
        summary: "List deduplicated alert groups",
        tags: ["Alerts"],
        parameters: [
          {
            name: "flat",
            in: "query",
            required: false,
            description:
              "Return the raw ContractAlert feed instead of grouped alerts.",
            type: "string",
          },
          {
            name: "contract_id",
            in: "query",
            required: false,
            description: "Filter by contract ID.",
            type: "string",
          },
          {
            name: "severity",
            in: "query",
            required: false,
            description: "Severity filter.",
            type: "string",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
          {
            name: "cursor",
            in: "query",
            required: false,
            description:
              "Opaque alert cursor from a previous page's next_cursor.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            description: "Maximum results to return (default 100).",
            type: "integer",
          },
          {
            name: "from",
            in: "query",
            required: false,
            description:
              "Inclusive lower ledger bound for the flat=true feed; must not exceed to.",
            type: "integer",
          },
          {
            name: "to",
            in: "query",
            required: false,
            description:
              "Inclusive upper ledger bound for the flat=true feed; must not precede from.",
            type: "integer",
          },
        ],
      },
    },
    "/api/v1/alerts/counts": {
      get: {
        operationId: "getAlertCounts",
        summary: "Get alert counts broken down by state",
        tags: ["Alerts"],
        parameters: [
          {
            name: "contract_id",
            in: "query",
            required: false,
            description: "Optional contract ID filter.",
            type: "string",
          },
          {
            name: "network",
            in: "query",
            required: false,
            description: "Network filter; empty means all networks.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/alerts/{id}/ack": {
      post: {
        operationId: "acknowledgeAlert",
        summary: "Acknowledge an alert",
        tags: ["Alerts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Alert ID",
            type: "integer",
          },
        ],
      },
    },
    "/api/v1/alerts/{id}/snooze": {
      post: {
        operationId: "snoozeAlert",
        summary: "Snooze an alert",
        tags: ["Alerts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Alert ID",
            type: "integer",
          },
        ],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/alerts/{id}/resolve": {
      post: {
        operationId: "resolveAlert",
        summary: "Resolve an alert",
        tags: ["Alerts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Alert ID",
            type: "integer",
          },
        ],
      },
    },
    "/api/v1/maintenance-windows": {
      get: {
        operationId: "listMaintenanceWindows",
        summary: "List maintenance windows",
        tags: ["Maintenance"],
        parameters: [
          {
            name: "scope",
            in: "query",
            required: false,
            description: "Scope filter",
            type: "string",
          },
          {
            name: "target_id",
            in: "query",
            required: false,
            description: "Target ID filter",
            type: "string",
          },
        ],
      },
      post: {
        operationId: "createMaintenanceWindow",
        summary: "Create a maintenance window",
        tags: ["Maintenance"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/maintenance-windows/{id}": {
      get: {
        operationId: "getMaintenanceWindow",
        summary: "Get a maintenance window by ID",
        tags: ["Maintenance"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Maintenance window ID",
            type: "integer",
          },
        ],
      },
      put: {
        operationId: "updateMaintenanceWindow",
        summary: "Update a maintenance window",
        tags: ["Maintenance"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Maintenance window ID",
            type: "integer",
          },
        ],
        requestBody: {
          example: "{}",
        },
      },
      delete: {
        operationId: "deleteMaintenanceWindow",
        summary: "Delete a maintenance window",
        tags: ["Maintenance"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            description: "Maintenance window ID",
            type: "integer",
          },
        ],
      },
    },
    "/api/v1/escalation-policies": {
      get: {
        operationId: "listEscalationPolicies",
        summary: "List alert escalation policies",
        tags: ["Alerts"],
        parameters: [
          {
            name: "cursor",
            in: "query",
            required: false,
            description: "Opaque pagination cursor from a previous response.",
            type: "string",
          },
          {
            name: "limit",
            in: "query",
            required: false,
            type: "integer",
            default: "50",
          },
        ],
      },
      post: {
        operationId: "createEscalationPolicy",
        summary: "Create an alert escalation policy",
        tags: ["Alerts"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/escalation-policies/{id}": {
      get: {
        operationId: "getEscalationPolicy",
        summary: "Get an escalation policy by ID",
        tags: ["Alerts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
      put: {
        operationId: "updateEscalationPolicy",
        summary: "Update an escalation policy",
        tags: ["Alerts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
        requestBody: {
          example: "{}",
        },
      },
      delete: {
        operationId: "deleteEscalationPolicy",
        summary: "Delete an escalation policy",
        tags: ["Alerts"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/reports/subscriptions": {
      get: {
        operationId: "listReportSubscriptions",
        summary: "List a subscriber's digest subscriptions",
        tags: ["Reports"],
        parameters: [
          {
            name: "email",
            in: "query",
            required: true,
            type: "string",
          },
        ],
      },
      post: {
        operationId: "createReportSubscription",
        summary: "Subscribe to an email digest",
        tags: ["Reports"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/reports/subscriptions/{id}": {
      delete: {
        operationId: "deleteReportSubscription",
        summary: "Delete a digest subscription",
        tags: ["Reports"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/reports/unsubscribe": {
      get: {
        operationId: "unsubscribeReport",
        summary: "One-click unsubscribe from digest emails",
        tags: ["Reports"],
        parameters: [
          {
            name: "token",
            in: "query",
            required: true,
            type: "string",
          },
        ],
      },
    },
    "/api/v1/reports/{contract_id}": {
      get: {
        operationId: "getContractReport",
        summary: "Get a contract's monthly SLA report",
        tags: ["Reports"],
        parameters: [
          {
            name: "contract_id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "month",
            in: "query",
            required: false,
            description:
              "Reporting month as YYYY-MM (UTC). Defaults to the current month.",
            type: "string",
          },
          {
            name: "format",
            in: "query",
            required: false,
            description: "Export format (default json).",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/reports/{contract_id}/history": {
      get: {
        operationId: "getContractReportHistory",
        summary: "Get a contract's SLA history across months",
        tags: ["Reports"],
        parameters: [
          {
            name: "contract_id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "months",
            in: "query",
            required: false,
            description: "Number of trailing months to include (default 12).",
            type: "integer",
          },
          {
            name: "through_month",
            in: "query",
            required: false,
            description:
              "Inclusive YYYY-MM month to end the history window at.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/reports/{contract_id}/badge.svg": {
      get: {
        operationId: "getContractSLABadge",
        summary: "Get an SLA badge SVG for a contract",
        tags: ["Reports"],
        parameters: [
          {
            name: "contract_id",
            in: "path",
            required: true,
            description: "Contract ID (starts with C).",
            type: "string",
          },
          {
            name: "month",
            in: "query",
            required: false,
            description:
              "Reporting month as YYYY-MM (UTC). Defaults to the current month.",
            type: "string",
          },
        ],
      },
    },
    "/api/v1/rules": {
      get: {
        operationId: "listAlertRules",
        summary: "List alert rules",
        tags: ["Alert rules"],
        parameters: [],
      },
      post: {
        operationId: "createAlertRule",
        summary: "Create an alert rule",
        tags: ["Alert rules"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/rules/validate": {
      post: {
        operationId: "validateAlertRule",
        summary: "Validate a rule without storing it",
        tags: ["Alert rules"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/rules/preview": {
      post: {
        operationId: "previewAlertRule",
        summary: "Evaluate a rule against live metric samples",
        tags: ["Alert rules"],
        parameters: [],
        requestBody: {
          example: "{}",
        },
      },
    },
    "/api/v1/rules/metrics": {
      get: {
        operationId: "listRuleMetrics",
        summary: "Rule metric catalog",
        tags: ["Alert rules"],
        parameters: [],
      },
    },
    "/api/v1/rules/library": {
      get: {
        operationId: "listRuleLibrary",
        summary: "Curated sample rules",
        tags: ["Alert rules"],
        parameters: [],
      },
    },
    "/api/v1/rules/{id}": {
      patch: {
        operationId: "setAlertRuleEnabled",
        summary: "Enable or pause a rule",
        tags: ["Alert rules"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "integer",
          },
        ],
        requestBody: {
          example: "{}",
        },
      },
      delete: {
        operationId: "deleteAlertRule",
        summary: "Delete a rule",
        tags: ["Alert rules"],
        parameters: [
          {
            name: "id",
            in: "path",
            required: true,
            type: "integer",
          },
        ],
      },
    },
  },
};
