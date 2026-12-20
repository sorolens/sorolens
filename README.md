[![CI](https://github.com/sorolens/sorolens/actions/workflows/ci.yml/badge.svg)](https://github.com/sorolens/sorolens/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/sorolens/sorolens/branch/main/graph/badge.svg)](https://codecov.io/gh/sorolens/sorolens)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](./LICENSE)
[![Latest Release](https://img.shields.io/github/v/release/sorolens/sorolens)](https://github.com/sorolens/sorolens/releases/latest)
[![Discord](https://img.shields.io/badge/Discord-Join-5865F2?logo=discord&logoColor=white)](https://discord.gg/D9jATUezYX)
[![Telegram](https://img.shields.io/badge/Telegram-Join-26A5E4?logo=telegram&logoColor=white)](https://t.me/sorolens_community)
[![Go Report Card (API)](https://goreportcard.com/badge/github.com/sorolens/sorolens/apps/api)](https://goreportcard.com/report/github.com/sorolens/sorolens/apps/api)
[![Go Report Card (Indexer)](https://goreportcard.com/badge/github.com/sorolens/sorolens/services/indexer)](https://goreportcard.com/report/github.com/sorolens/sorolens/services/indexer)
[![Discussions](https://img.shields.io/badge/Discussions-Ask%20a%20question-181717?logo=github&logoColor=white)](https://github.com/sorolens/sorolens/discussions)
[![Go Report Card (API)](https://goreportcard.com/badge/github.com/sorolens/sorolens/apps/api)](https://goreportcard.com/report/github.com/sorolens/sorolens/apps/api)
[![Go Report Card (Indexer)](https://goreportcard.com/badge/github.com/sorolens/sorolens/services/indexer)](https://goreportcard.com/report/github.com/sorolens/sorolens/services/indexer)

# Sorolens

Real-time monitoring, alerting, and on-chain health checks for Soroban smart contracts on Stellar. The only observability tool in the Stellar ecosystem with a deployed Soroban **watchdog** contract for proactive contract monitoring.
---

## The problem

Soroban RPC nodes retain events and transaction data for a limited window, 7 days by default. There is no persistent index of what your contract did, what it cost, or which storage entries are close to expiring. The Stellar Lab contract explorer is excellent for point-in-time inspection but has no history, no API, and no way to know when a contract you depend on is unhealthy. Sorolens fills that gap.
---

## What it does

- **Contract event indexing**: every event your contract emits, with decoded topics and values, indexed into Postgres and queryable via REST.
- **Invocation tracing**: per-transaction CPU instructions, memory, ledger I/O bytes, and fees charged.
- **Storage tracking**: snapshot of every temporary, persistent, and instance storage entry, with TTL health.
- **Watchdog monitoring** _(new)_: the on-chain `sorolens-watchdog` Soroban contract lets any contract owner register a contract, push health status, and raise alerts. Sorolens indexes those events and materialises them into a dashboard, giving you the only proactive-monitoring path on Stellar without a centralised heartbeat service.
- **Alerting**: when persistent storage entries are within a configurable number of ledgers of expiry, or when a monitored contract goes `Unresponsive`.
- **Custom alert rules**: a small expression language lets each team encode its own SLOs without a code change — `fee_per_invocation > 0.5 XLM for 5m on network testnet`. Rules are validated on save, editable with syntax highlighting and a live preview in the dashboard, and evaluated by the indexer every pass. See [`docs/rule-language.md`](docs/rule-language.md).
- **Multi-network**: track and query testnet, mainnet, and futurenet contracts side by side, with a network selector in the dashboard header and a `?network=` filter on every list endpoint.
- **Snapshot / replay**: `GET /api/v1/contracts/:id/snapshot?ledger=N` replays a contract's storage state and last known event as of any ledger, with a ledger scrubber on the contract page for time-travel debugging.
- **Scoped API keys**: per-key permissions (`read:contracts`, `write:contracts`, `read:watchdog`, `admin:*`) enforced by route metadata, so a monitoring bot can hold a read-only watchdog key. See [`docs/authentication.md`](docs/authentication.md) for the complete authentication guide, scopes, roles, and API key management.
- **API playground**: an interactive `/playground` page to explore every endpoint, send requests, and copy them as curl.
- **Build introspection**: `GET /api/version` returns the running API's `version`, `git_sha`, and `built_at` (injected at build time via `-ldflags`, falling back to `dev` locally). It is unauthenticated and does no database or Redis work, so deploy checks and uptime monitors can poll it cheaply.

## Quickstart

### Prerequisites

- Docker and Docker Compose
- Go 1.26+
- Node 22+ and pnpm 9+

### 1. Start local dependencies

```bash
docker compose up -d
```

This starts Postgres 16 and Redis locally. The `docker-compose.yml` at the repo root maps Postgres to `localhost:5432` and Redis to `localhost:6379`.

### 2. Apply the database schema

The one-shot `migrate` service applies `apps/api/internal/db/migrations/*.up.sql` on first start, so the schema is ready once it finishes (`docker compose logs -f migrate`). To reset to an empty database instead, run `docker compose down -v` and start again.

### 3. Track a contract and run the indexer

```bash
# Register a contract (uses the local API)
go run ./cli track CDLZFC3SYJYDZT7K67VZ75HPJVIEUVNIXF47ZG2FB2RMQQVU2HHGCYSC --network testnet
# Run one indexer cycle manually
go run ./services/indexer --mode once
```

The dashboard is at `http://localhost:3000` after `pnpm dev` in `apps/web`.

### Authenticating the CLI

Commands that write to the API (`track`, `label`, `tui`, ...) authenticate
with an API key. Provide it one of these ways, in precedence order:

1. `--api-key` flag, accepted before or after the subcommand:
   `sorolens --api-key <key> track <contract-id>`
2. `SOROLENS_API_KEY` environment variable.
3. `api_key` entry in `~/.sorolens.yml` — stored in plaintext, so prefer
   one of the options above or a profile key.
4. The active profile's stored key (`sorolens config profile add <name>
   --api-key-stdin`), which lives in the OS keyring.

`sorolens config show` reports whether a key is configured (masked, never
printed). See [`docs/authentication.md`](docs/authentication.md) for scopes
and key management, and [`docs/configuration.md`](docs/configuration.md) for
every CLI option. The [CLI command reference](docs/cli/README.md) documents
every command and flag.

### 4. Optional: local metrics stack

```bash
docker compose --profile observability up -d
./scripts/observability-smoke.sh
```

Prometheus (<http://localhost:9090>) and Grafana (<http://localhost:3001>) start with the
`Sorolens Overview` dashboard and the alert rules already provisioned. Grafana's admin
password is generated on first start; see
[docs/observability.md](./docs/observability.md) for how to read it and what is scraped.

The indexer processes contracts concurrently. Set `INDEXER_WORKERS` to tune
the worker count; it defaults to `GOMAXPROCS`. Each contract is handled by one
worker at a time, preserving that contract's processing order.

The indexer needs `DATABASE_URL` and a Soroban RPC endpoint (`SOROBAN_RPC_URL`, or
`SOROBAN_RPC_URL_<NETWORK>` per network). See
[`docs/indexer.md`](docs/indexer.md) for every setting.
---

## How to contribute

1. **Find an issue** – Browse the [open issues](https://github.com/sorolens/sorolens/issues) and pick one that interests you. Look for labels like `good first issue` or `help wanted`.
2. **Claim it** – Comment "I'd like to work on this" on the issue. A maintainer will assign it to you.
3. **Open a PR** – Follow the branch naming and commit conventions in [CONTRIBUTING.md](./CONTRIBUTING.md) and open a pull request against `main`.

See [CONTRIBUTING.md](./CONTRIBUTING.md) for the full walkthrough, including local setup, running tests, and the PR checklist.

Real-time chat with maintainers and other contributors: [**join the Sorolens Discord**](https://discord.gg/D9jATUezYX). Announcements, PR reviews, weekly office hours, and a live GitHub activity feed all live there. Prefer Telegram? Mirror is at [t.me/sorolens_community](https://t.me/sorolens_community); Discord is the primary hub.

---

## Community

Sorolens is developed in the open, and most of the conversation happens in real time:

| Channel                | Where                                                                             | What it is for                                                                                                                                                                                 |
| ---------------------- | --------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Discord**            | [discord.gg/D9jATUezYX](https://discord.gg/D9jATUezYX)                            | Primary hub — live chat with maintainers, PR reviews, weekly office hours, and the live GitHub activity feed. Setup and code questions go in `#help`; PRs that need eyes in `#reviews-wanted`. |
| **Telegram**           | [t.me/sorolens_community](https://t.me/sorolens_community)                        | Mirror group with topic-based channels, for those who prefer Telegram.                                                                                                                         |
| **GitHub Discussions** | [sorolens/sorolens/discussions](https://github.com/sorolens/sorolens/discussions) | Long-form questions, design proposals, and show-and-tell that should stay searchable beyond chat scrollback.                                                                                   |

The GitHub issue thread remains the source of truth for any individual change. For behaviour expectations in these spaces, see [CODE_OF_CONDUCT.md](./CODE_OF_CONDUCT.md).

---

## Architecture

```
             +-------------------+       +--------------------+
             |   Soroban RPC     | <---- |  Sorolens indexer  |
             +-------------------+       |  (Go, GH Actions)  |
                                         +--------+-----------+
                                                  |
                                                  v
     +-----------------+     +-------+     +---------------+     +-------------+
     |  Watchdog       |     |       |     |  Postgres 16  | <-- |  REST API   |
     |  (Soroban)      |==>events==>|     |  (Neon)       |     |  (Go, Vercel)|
     +-----------------+     +-------+     +---------------+     +------+------+
                                                                        |
                                                                        v
                                                                +---------------+
                                                                |  Next.js 15   |
                                                                |  dashboard    |
                                                                |  (Vercel)     |
                                                                +---------------+
```

## Screenshots

### Landing page

![Sorolens landing page](docs/screenshots/landing.png)

### Contracts list

![Contracts list](docs/screenshots/contracts.png)

### Contract detail

![Contract detail](docs/screenshots/contract-detail.png)

### Watchdog overview

![Watchdog overview](docs/screenshots/watchdog.png)

### Watchdog contract detail

![Watchdog contract detail](docs/screenshots/watchdog-contract-detail.png)

The **watchdog contract** at `contracts/watchdog/` is the piece that makes Sorolens unique: contracts you operate emit `HealthCheckEvent`, `ContractAlert`, `ContractRegistered`, and `ContractDeregistered` on-chain, the indexer picks them up along with everything else, and the dashboard renders your fleet's live health.

> See `ARCHITECTURE.md` for the full system diagram, data flows, schema DDL, and REST API reference.

### API reference

The REST API is described by an OpenAPI 3.0 spec at [`docs/openapi.yaml`](docs/openapi.yaml). Load it into Swagger UI, Redoc or Postman, or generate a client from it (the Go client in `packages/go-client` is generated this way). Run `make openapi` after changing a route: it fails if any route is undocumented, lints the spec with Redocly, and regenerates the Go client.

For full details on authentication, scopes, roles, and how to create or rotate API keys with curl examples, see the [Authentication and API Keys Guide](docs/authentication.md).

---

## Deployed contracts

### Testnet

| Contract | ID                                                         | Explorer                                                                                                                    |
| -------- | ---------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| Watchdog | `CACXRL67WL5KRD6HKWGYADHEUF6RQOCODUN26UQE7MGFZEMIR7PAX6R7` | [Stellar Expert](https://stellar.expert/explorer/testnet/contract/CACXRL67WL5KRD6HKWGYADHEUF6RQOCODUN26UQE7MGFZEMIR7PAX6R7) |

Admin: `GAZ3HN2QNDKWLOI2OQEG65KBJEAUP4PROR3FJNXNDY34UH547MN4CJUI`

### Mainnet

| Contract | ID                       | Explorer | Status         |
| -------- | ------------------------ | -------- | -------------- |
| Watchdog | _TBA — not deployed yet_ | —        | ⏳ Coming soon |

> ⏳ **Coming soon.** Mainnet is on the roadmap. The row above is a placeholder: the mainnet contract ID and explorer link will be published here once the deployment is live.

---

## Run the full stack with Docker Compose

From the repository root, run:

```sh
docker compose --profile full up --build
# Or run in the background and include Git build metadata:
make full
```

The dashboard listens on http://localhost:3000 and the API on
http://localhost:8080. Compose applies the database schema before starting
the API and indexer. The stack runs against Stellar testnet by default. Copy
`.env.example` to `.env` to change the network, ports, or push settings.
When changing the API or web port, update `NEXT_PUBLIC_API_URL` or
`CORS_ALLOWED_ORIGINS` respectively and rebuild the web image if its API URL
changed. Build and start the optional MinIO archive service with
`docker compose --profile archive up --build -d minio`. Its Dockerfile builds
the server and client from pinned upstream source revisions. MinIO publishes
the [October 2025 security release](https://github.com/minio/minio/releases/tag/RELEASE.2025-10-15T17-29-55Z)
as source and documents building a container locally.

Build and report the local image sizes with:

```sh
docker compose --profile full build api indexer web
docker image ls --format '{{.Repository}}:{{.Tag}} {{.Size}}' 'sorolens/*:local'
docker compose --profile full down
```

The API and indexer run as non-root and have image health checks. The API
checks `/readyz`, and the continuously running indexer checks `/metrics`.
Their image definitions are shared by the integration suite and release
workflow.

## Deploying the API as a standalone Docker service

The Go API ships with a multi-stage `apps/api/Dockerfile` that produces a
minimal, non-root image (~20 MB) ready to run anywhere Docker is available.

### Build the image

```bash
# From the repo root:
docker build \
  --build-arg VERSION=$(git describe --tags --always) \
  --build-arg GIT_SHA=$(git rev-parse --short HEAD) \
  --build-arg BUILT_AT=$(date -u +%Y-%m-%dT%H:%M:%SZ) \
  -t sorolens/api:latest \
  -f apps/api/Dockerfile \
  .
```

### Run with docker-compose (production profile)

`docker-compose.prod.yml` wires the API, Postgres, Redis, and a one-shot
migration service together:

```bash
cp .env.example .env          # fill in DATABASE_URL, REDIS_URL, etc.
docker compose -f docker-compose.prod.yml up -d
```

Required environment variables:

| Variable               | Description                                                                                                    |
| ---------------------- | -------------------------------------------------------------------------------------------------------------- |
| `DATABASE_URL`         | Pooled Postgres connection string                                                                              |
| `REDIS_URL`            | Redis connection string                                                                                        |
| `STELLAR_NETWORK`      | `testnet`, `mainnet`, or `futurenet`                                                                           |
| `SOROBAN_RPC_URL`      | Soroban JSON-RPC endpoint                                                                                      |
| `WATCHDOG_CONTRACT_ID` | Deployed watchdog contract address                                                                             |
| `CORS_ALLOWED_ORIGINS` | Comma-separated allowed origins (e.g. `https://sorolens.xyz`); omit or set to `*` to allow all |

The API is healthy once `GET /health` returns `{"status":"ok"}`. `GET /readyz`
additionally checks Postgres and Redis reachability.

### One-click deploy to Railway

A `railway.toml` at the repo root points Railway at the Dockerfile and health
check. Click **New Project → Deploy from GitHub** in the Railway dashboard,
select this repo, and Railway will pick up `railway.toml` automatically.
Set the required environment variables in the Variables panel before the first
deploy.

### Full Deployment Guide

For end-to-end production deployment across managed cloud platforms (**Neon**, **Upstash**, **Vercel**), self-hosted **Docker Compose** stacks, complete environment variable reference, and **Stellar Mainnet** configuration, see the [Deployment Guide](docs/deployment.md). Every configuration option of each component is listed in the generated [configuration reference](docs/configuration.md).

To run Sorolens on a Kubernetes cluster you already have, use the Helm chart: see [Self-hosting on Kubernetes](docs/self-hosting/kubernetes.md). Release images and CLI binaries are signed with cosign and carry SLSA provenance; [Verifying releases](docs/verifying-releases.md) has the commands to check them.

---

## Operations

For step-by-step incident response, troubleshooting, and maintenance procedures, see the [Operations Runbook](docs/runbook.md):

- **[Indexer Lag](docs/runbook.md#1-indexer-lag)**: Diagnose RPC rate limits, worker bottlenecks, and lag recovery.
- **[DLQ Drain](docs/runbook.md#2-dead-letter-queue-dlq-drain)**: Inspect and requeue dead-lettered events from `failed_events`.
- **[Backup Restore](docs/runbook.md#3-backup-and-disaster-recovery-restore)**: Point-In-Time-Recovery (PITR) via WAL replay and logical restores (`scripts/restore.sh`, `scripts/backup.sh`).
- **[Key Rotation](docs/runbook.md#4-key-and-secret-rotation)**: Zero-downtime rotation of API keys, webhook signing secrets, and server environment secrets.

See also [`docs/metrics.md`](docs/metrics.md) for Prometheus metrics and alerting rules, [`docs/backups.md`](docs/backups.md) for backup configurations, [`docs/indexer.md`](docs/indexer.md) for indexer options, and [`docs/hubble-import.md`](docs/hubble-import.md) for importing history older than the RPC window.

---

## Tech stack

| Layer             | Technology                                                                                                                         |
| ----------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| API               | Go 1.26, chi, pgx v5, deployed as Vercel serverless functions                                                                      |
| Indexer           | Go 1.26, runs as a GitHub Actions scheduled workflow (5-minute cron)                                                               |
| Database          | Postgres 16, hosted on Neon                                                                                                        |
| Cache / locks     | Redis, hosted on Upstash                                                                                                           |
| Dashboard         | Next.js 15, TypeScript, Tailwind CSS, deployed on Vercel                                                                           |
| XDR decoder       | TypeScript package (`packages/xdr`), wraps `@stellar/stellar-sdk`                                                                  |
| CLI               | Go 1.26, cobra                                                                                                                     |
| Go client         | Generated from [`docs/openapi.yaml`](docs/openapi.yaml) into `packages/go-client`                                                  |
| Python client     | Generated from [`docs/openapi.yaml`](docs/openapi.yaml) into `packages/python-sdk` (sync + async, published to PyPI as `sorolens`) |
| Fixture contract  | Rust (stable), Soroban SDK, deployed to Stellar testnet                                                                            |
| Watchdog contract | Rust (stable), Soroban SDK, on-chain health tracking (`contracts/watchdog`)                                                        |

---

## Monorepo layout

```
sorolens/
  apps/
    api/          Go API (Vercel serverless functions)
    api/rulelang/ Alert-rule language: parser, validator, evaluator (imported by the indexer)
    web/          Next.js 15 dashboard (landing page + /contracts + /watchdog + /playground)
  services/
    indexer/      Go indexer worker (+ internal/watchdog event classifier)
  packages/
    xdr/          TypeScript XDR decoder
    ui/           Shared React UI primitives
    go-client/    Auto-generated Go API client (from docs/openapi.yaml)
    python-sdk/   Official Python API client, sync + async (from docs/openapi.yaml)
  cli/            Go CLI (cobra)
  contracts/
    counter/      Rust Soroban fixture contract
    watchdog/     Rust Soroban watchdog contract (on-chain health tracking)
  deploy/
    terraform/    Self-hosting Terraform modules (AWS; see docs/self-hosting/aws.md)
    pulumi/       Self-hosting Pulumi (TypeScript) components, mirroring terraform/
    helm/         Helm chart for Kubernetes (see docs/self-hosting/kubernetes.md)
  docs/
    authentication.md Authentication & API keys guide (scopes, roles, sessions, curl examples)
    deployment.md Deployment guide (Neon, Upstash, Vercel, Docker, Mainnet)
    runbook.md    Incident response & operations runbook (lag, DLQ, restore, key rotation)
    screenshots/  Screenshot placeholders
```

### Python SDK

[`packages/python-sdk`](./packages/python-sdk) ships the official `sorolens` Python client: a generated
low-level layer built from [`docs/openapi.yaml`](docs/openapi.yaml) plus a hand-written facade with sync
and async transports.

```python
from sorolens import Client

with Client(api_key="sk_live_...") as client:
    print(client.stats.global_stats().tracked_contracts)
    for contract in client.contracts.list(limit=10).contracts:
        print(contract.id, contract.status)
```

See [`packages/python-sdk/README.md`](./packages/python-sdk/README.md) for the quickstart, API reference
and release process.

### The watchdog vertical

| Layer             | Location                                                                                                             |
| ----------------- | -------------------------------------------------------------------------------------------------------------------- |
| On-chain contract | `contracts/watchdog/src/lib.rs` (`register_contract`, `report_status`, `report_alert`, `get_all_monitored`, ...)     |
| Deploy script     | `contracts/watchdog/scripts/deploy-testnet.sh`                                                                       |
| Event classifier  | `services/indexer/internal/watchdog/classifier.go`                                                                   |
| Postgres schema   | `apps/api/internal/db/migrations/000003_watchdog.up.sql` (`monitored_contracts`, `health_checks`, `contract_alerts`) |
| Store methods     | `apps/api/internal/store/watchdog.go`                                                                                |
| REST endpoints    | `GET /api/v1/watchdog/{stats,contracts,alerts,contracts/{id}/{health,alerts}}`                                       |
| Dashboard pages   | `apps/web/app/(app)/watchdog/*`                                                                                      |

---

## Contributing

### See [CONTRIBUTING.md](./CONTRIBUTING.md) for local setup, branch conventions, commit format, and a full walkthrough of adding a new XDR type decoder.

---

## Code of conduct

### See [CODE_OF_CONDUCT.md](./CODE_OF_CONDUCT.md).

---

## Contributors

Thanks to everyone who has contributed to Sorolens!

[![Contributors](https://contrib.rocks/image?repo=sorolens/sorolens)](https://github.com/sorolens/sorolens/graphs/contributors)

## License

MIT. See [LICENSE](./LICENSE).
