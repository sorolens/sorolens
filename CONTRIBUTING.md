# Contributing to Sorolens

Thank you for your interest. This document covers everything you need to make a contribution: local setup, how to claim an issue, branch naming, commit format, PR requirements, and a full walkthrough of the most common first contribution (adding an XDR type decoder).

Before you start, skim [MAINTAINER.md](MAINTAINER.md) to understand who reviews what and how decisions are made, and use the [new-decoder issue template](.github/ISSUE_TEMPLATE/new-decoder.yml) when proposing a new XDR type decoder.

## Quick Start: run Sorolens locally

Postgres 16, Redis, and the database schema all come from Docker, so there is nothing to install or configure by hand.

```bash
# 1. Start Postgres 16 + Redis and apply the schema (migrations run once, on first start)
docker compose up -d

# 2. Run the Go API against them, using the .env.example defaults
make api                # http://localhost:8080

# 3. Stop everything again (pass -v to also delete the Postgres/Redis data)
docker compose down
```

What `docker compose up -d` starts:

| Service    | Address               | Notes                                                          |
| ---------- | --------------------- | -------------------------------------------------------------- |
| `postgres` | `localhost:5432`      | user `sorolens`, password `sorolens`, db `sorolens`            |
| `redis`    | `localhost:6379`      |                                                                |
| `migrate`  | –                     | applies `apps/api/internal/db/migrations/*.up.sql`, then exits |
| `adminer`  | http://localhost:8081 | database UI, not needed for development                        |

`docker compose ps` shows whether the services are healthy and `docker compose logs -f` tails their logs. If you prefer to run the API directly instead of through `make api`, export the same values yourself — the API reads its configuration from the process environment, not from a `.env` file:

```bash
cd apps/api
export DATABASE_URL="postgres://sorolens:sorolens@localhost:5432/sorolens?sslmode=disable"
export DIRECT_DATABASE_URL="$DATABASE_URL"
export REDIS_URL="redis://localhost:6379"
go run .                # http://localhost:8080
```

Postgres and Redis data live in named volumes, so `docker compose down` keeps your data. To start over from an empty database, run `docker compose down -v` followed by `docker compose up -d`; the migrations are re-applied automatically.

The indexer, dashboard, and CLI are started the same way as before — see [Local setup per package](#local-setup-per-package).

---

## Quickstart: your first PR in 15 minutes

New here? This section gets you from `git clone` to an open pull request in about 15 minutes. Each step links to the detailed section further down if you need more depth.

### 1. Clone and enter the repo (~1 min)

```bash
git clone https://github.com/sorolens/sorolens.git
cd sorolens
```

### 2. Install the prerequisites (~5 min)

You need Go 1.26, Node 22, pnpm 9, and a running Docker daemon. Exact versions and install links are in [Prerequisite versions](#prerequisite-versions); the short check:

```bash
go version       # go1.26.x
node --version   # v22.x.x
pnpm --version   # 9.x.x
docker info      # daemon must be running
```

Missing pnpm? `npm install -g pnpm@9`. For Go, Node, or Docker, use the install links in [Prerequisite versions](#prerequisite-versions).

### 3. Start the infrastructure and run the test suite (~4 min)

```bash
docker compose up -d                                # Postgres 16 + Redis on localhost
cd apps/api && go test -race ./...                  # Go API tests
cd ../../services/indexer && go test -race ./...    # indexer tests
cd ../../packages/xdr && pnpm install && pnpm vitest run   # XDR decoder tests
cd ../..
```

Or, after a one-time `pnpm install` at the repo root, run everything at once with `make test`. If all tests pass before you changed anything, your environment is ready.

### 4. Pick an issue and claim it (~2 min)

1. Browse the [open issues](https://github.com/sorolens/sorolens/issues) and filter by `good first issue` or `help wanted`.
2. Comment **"I'd like to work on this"** and wait for a maintainer to assign it. Details and etiquette: [How to claim an issue](#how-to-claim-an-issue).

### 5. Branch, code, commit, open the PR (the rest is your change)

```bash
git checkout -b feat/your-short-description
# ...make your change and add tests...
git commit -m "feat(scope): short imperative description"
git push origin feat/your-short-description
```

Then open a PR against `main` with `Closes #<issue-number>` in the description. The [Branch naming](#branch-naming), [Commit format](#commit-format), and [PR checklist](#pr-checklist) sections are short and strictly enforced by CI and reviewers — give them a skim before you push.

### Stuck?

Ask in the [Sorolens Discord](https://discord.gg/D9jATUezYX): setup and code questions in `#help`, PRs that need eyes in `#reviews-wanted`. You'll get help there faster than in an issue thread. For deeper setup, see [Local setup per package](#local-setup-per-package).

---

## Table of contents

1. [Quick Start](#quick-start-run-sorolens-locally)
2. [Prerequisite versions](#prerequisite-versions)
3. [Local setup per package](#local-setup-per-package)
4. [Where a contribution belongs: monorepo, CLI, or SDK](#where-a-contribution-belongs-monorepo-cli-or-sdk)
5. [How to claim an issue](#how-to-claim-an-issue)
6. [Branch naming](#branch-naming)
7. [Commit format](#commit-format)
8. [PR checklist](#pr-checklist)
9. [Running tests](#running-tests)
10. [Documentation](#documentation)
11. [Release process](#release-process)
12. [Walkthrough: adding a new XDR type decoder](#walkthrough-adding-a-new-xdr-type-decoder)

See also: [MAINTAINER.md](MAINTAINER.md) for maintainer responsibilities and process, and the [new-decoder issue template](.github/ISSUE_TEMPLATE/new-decoder.yml) for proposing a new decoder.

---

## Prerequisite versions

| Tool                 | Required version | Install                                  |
| -------------------- | ---------------- | ---------------------------------------- |
| Go                   | 1.26.x           | https://go.dev/dl/                       |
| Node                 | 22.x             | https://nodejs.org/ or `nvm install 22`  |
| pnpm                 | 9.x              | `npm install -g pnpm@9`                  |
| Rust                 | stable (latest)  | `rustup install stable`                  |
| Docker               | any recent       | https://docs.docker.com/get-docker/      |
| golangci-lint        | 1.59.x           | https://golangci-lint.run/welcome/install/ |
| Check your versions: |

```bash
go version          # go1.26.x
node --version      # v22.x.x
pnpm --version      # 9.x.x
rustc --version     # rustc 1.xx.x (stable)
golangci-lint --version
```

---

## Local setup per package

### Start shared infrastructure

```bash
docker compose up -d
# Postgres 16 on localhost:5432 (user: sorolens, password: sorolens, db: sorolens)
# Redis on localhost:6379
# The one-shot `migrate` service applies the schema, then exits.
```

### `apps/api` - Go API

```bash
make api                     # runs `go run .` with the .env.example defaults
# or, from apps/api, after exporting DATABASE_URL / REDIS_URL yourself:
cd apps/api && go run .      # starts on :8080
```

Environment variables (see `.env.example` at the repo root):

| Variable          | Default                                                | Notes                 |
| ----------------- | ------------------------------------------------------ | --------------------- |
| `DATABASE_URL`    | `postgres://sorolens:sorolens@localhost:5432/sorolens` | pgx connection string |
| `REDIS_URL`       | `redis://localhost:6379`                               |                       |
| `SOROBAN_RPC_URL` | `https://soroban-testnet.stellar.org`                  |                       |
| `PORT`            | `8080`                                                 |                       |

### `services/indexer` - Go indexer

```bash
cd services/indexer
# The schema is applied by the compose `migrate` service (see Quick Start).
go run . --mode once         # run one indexer cycle and exit
```

To run continuously (equivalent to the cron in production):

```bash
go run . --mode continuous --poll-interval 5m
```

### `apps/web` - Next.js dashboard

For comprehensive frontend architecture, route maps, environment variables, scripts, and E2E mock guides, see [`apps/web/README.md`](apps/web/README.md).

```bash
cd apps/web
cp .env.example .env.local   # configure NEXT_PUBLIC_API_URL, etc.
pnpm install
pnpm dev     # starts on :3000
```

### `packages/xdr` - TypeScript XDR decoder

```bash
cd packages/xdr
pnpm install
pnpm build   # compiles TypeScript to dist/
pnpm test    # runs vitest
```

### `cli/` - Go CLI

```bash
cd cli
go build -o sorolens .
./sorolens --help
```

### `contracts/counter` - Rust fixture contract

```bash
cd contracts/counter
cargo check
cargo test
# To build the WASM:
cargo build --target wasm32v1-none --release
```

---

## Where a contribution belongs: monorepo, CLI, or SDK

Sorolens code lives in three places, and the issue you pick decides which
repository receives the pull request:

| Change targets | Open the issue and PR in | Example tasks |
| --- | --- | --- |
| This monorepo (`apps/api`, `services/indexer`, `contracts/`, `docs/`, `packages/xdr`, `packages/go-client`, …) | `sorolens/sorolens`, branch off `main` | a new API route, an indexer sharding rule, a docs page, an XDR decoder, a regenerated Go client |
| The Go CLI (`cli/`) | `sorolens/sorolens-cli` | a new `sorolens` subcommand, a CLI-only flag, a command's output format |
| The TypeScript SDK (`packages/typescript-sdk/`) | `sorolens/sorolens-sdk` | a new `SorolensClient` method, a poller helper, an edge-runtime fix |

### Follow the issue source path

Open the issue where the code lives, not where you happen to work. Before you
start:

1. **Search for duplicates** — check open and closed issues and open pull
   requests in that repository so the same work is not claimed twice.
2. **Claim it** — comment "I'd like to work on this" and wait for a
   maintainer to assign it; do not open a pull request for an issue assigned
   to someone else (see [How to claim an issue](#how-to-claim-an-issue)).
3. **Ask for a maintainer handoff before changing repos** — if you realize
   the work belongs in a different repository (for example, a CLI flag that
   needs a new API route), ask a maintainer in the issue thread or in Discord
   `#help` to move or re-scope it, rather than opening duplicate claims in
   both repositories.

### Examples

| Task | Where it belongs | Where to open the PR |
| --- | --- | --- |
| Regenerate the Go client from `docs/openapi.yaml` with `oapi-codegen` in `packages/go-client` | Monorepo Go client task | `sorolens/sorolens`, targeting `main` |
| Add a `sorolens watchdog` flag that changes command output | Standalone CLI task | `sorolens/sorolens-cli`, targeting `main` |
| Add paginated `listInvocations` to `@sorolens/sdk` in `packages/typescript-sdk` | Issue scoped to `packages/typescript-sdk` | `sorolens/sorolens-sdk`, targeting `main` |

### Avoid duplicate claims

Check an issue's assignee and its linked pull requests before you start. If
no issue exists for what you want to do, open one first and describe the plan
— that avoids duplicate work. When you open the pull request, target `main`
of the repository that owns the code and include `Closes #<issue-number>` in
the description.

---

## How to claim an issue

1. Find an open issue labeled `good first issue`, `help wanted`, or any other label that matches your interest.
2. Leave a comment: "I'd like to work on this." A maintainer will assign it to you within 48 hours.
3. If no response after 48 hours, go ahead and open a PR referencing the issue.
4. Do not open a PR for an issue assigned to someone else without first checking with them.
   If you want to work on something not yet tracked as an issue, open an issue first and describe what you plan to do. This avoids duplicate work.

To propose a new XDR type decoder, open an issue using the [new-decoder template](.github/ISSUE_TEMPLATE/new-decoder.yml). For how issues are triaged, assigned, and reviewed, see [MAINTAINER.md](MAINTAINER.md).

---

## Getting help

Stuck on setup, unsure how to scope your PR, or waiting on a review? The fastest way to reach the maintainers and other contributors is the Sorolens Discord:

**[Join the Sorolens Discord](https://discord.gg/D9jATUezYX)** (primary hub)

Once you're in:

- Ask setup and code questions in `#help`.
- Post PRs that need eyes in `#reviews-wanted`.
- Follow the live GitHub feed in `#activity`.
- Weekly voice office hours are announced in `#announcements`.

**Prefer Telegram?** A mirror group runs at [t.me/sorolens_community](https://t.me/sorolens_community) with topics matching the Discord channels. Announcements are cross-posted. Discord remains the primary channel for reviews and voice office hours.

For everything asynchronous, the GitHub issue thread is still the source of truth. Chat is for real-time conversation only.
---

## Branch naming

Format: `<type>/<short-description>`
The `<type>` must be one of the Conventional Commits types listed below.
Examples:

```
feat/xdr-decode-map-type
fix/indexer-duplicate-events-on-restart
docs/add-xdr-decoder-walkthrough
chore/upgrade-golangci-lint
test/invocations-api-pagination
refactor/split-indexer-lock-module
```

Use lowercase and hyphens only. No slashes inside the description segment.
---

## Commit format

Sorolens follows [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/).
Commits are checked locally using `commitlint` via a Husky git hook to ensure format compliance before you push.

Format:

```
<type>(<scope>): <short description>
[optional body]
[optional footer(s)]
```

The short description must:

- Be 72 characters or fewer.
- Use the imperative mood ("add", not "adds" or "added").
- Not end with a period.

### Types and examples

| Type       | When to use                                                        | Example                                                         |
| ---------- | ------------------------------------------------------------------ | --------------------------------------------------------------- |
| `feat`     | A new feature visible to users or consumers of the API/CLI/package | `feat(xdr): add decoder for ScMap type`                         |
| `fix`      | A bug fix                                                          | `fix(indexer): prevent duplicate event upsert on cursor retry`  |
| `docs`     | Documentation only (README, CONTRIBUTING, code comments, etc.)     | `docs(contributing): add xdr decoder walkthrough`               |
| `test`     | Adding or correcting tests, no production code changes             | `test(api): add pagination edge case for empty event set`       |
| `refactor` | Code change that neither fixes a bug nor adds a feature            | `refactor(indexer): extract lock logic into its own package`    |
| `chore`    | Maintenance: dependency updates, CI config, build scripts, tooling | `chore: upgrade golangci-lint to 1.59`                          |
| `perf`     | A change that improves performance                                 | `perf(api): add composite index on events(contract_id, ledger)` |
| `ci`       | Changes to GitHub Actions workflows only                           | `ci: cache pnpm store in node job`                              |
| `revert`   | Reverts a previous commit                                          | `revert: feat(xdr): add decoder for ScMap type`                 |

### Breaking changes

Add `BREAKING CHANGE:` in the commit footer, or append `!` after the type:

```
feat(api)!: rename /events cursor field from pagingToken to cursor
BREAKING CHANGE: the cursor field in getEvents responses is now named
`cursor` instead of `pagingToken` to align with the RPC response shape.
```

### Scope values

Use the package or app name as the scope: `api`, `indexer`, `web`, `xdr`, `cli`, `contracts`, `ci`, `docs`.
---

## PR checklist

Before marking your PR ready for review, verify each item:

- [ ] The PR title follows the Conventional Commits format.
- [ ] The PR description includes `Closes #<issue-number>` (or `Refs #<issue-number>` if it partially addresses an issue).
- [ ] All new behavior is covered by tests (unit or integration).
- [ ] Existing tests pass locally (`go test -race ./...` and `pnpm vitest run`).
- [ ] `golangci-lint run` passes with no new warnings for Go changes.
- [ ] TypeScript compiles without errors (`pnpm build` in `packages/xdr` or `apps/web`).
- [ ] No secrets, API keys, or private keys are committed. Check with `git diff --staged`.
- [ ] If you changed the schema, a migration file is included in `services/indexer/migrations/`.
- [ ] If you changed the REST API surface, `ARCHITECTURE.md` is updated.
- [ ] If you changed environment variables, `.env.example` is updated.

### OpenAPI compatibility

Pull requests that change `docs/openapi.yaml` run `oasdiff` against the base
commit. Breaking changes to the frozen `/api/v1` surface must fail CI; normal
breaking API work belongs under `/api/v2` with a migration guide, as described
in [ROADMAP.md](ROADMAP.md).

If a maintainer approves an intentional exception (for example, correcting a
specification that is known to be out of sync with the deployed API), record
the decision in the issue or PR and add only the exact oasdiff finding to
`.oasdiff-ignored.txt`. Include the issue or PR number on the ignore line.
Do not add broad path or component ignores, and remove an exception once the
migration or compatibility work is complete. Contributors should not modify
the ignore file without explicit maintainer approval.

---

## Running tests

### Go (API, indexer, CLI)

Run from the module root of each package:

```bash
# API
cd apps/api
go test -race ./...
# Indexer
cd services/indexer
go test -race ./...
# CLI
cd cli
go test -race ./...
```

To run the linter:

```bash
golangci-lint run ./...
```

Integration tests that require a live database are in files ending `_integration_test.go` and are skipped unless `INTEGRATION=true` is set:

```bash
INTEGRATION=true DATABASE_URL=postgres://... go test -race ./...
```

### TypeScript (XDR package and dashboard)

```bash
# XDR package
cd packages/xdr
pnpm vitest run
# Dashboard
cd apps/web
pnpm vitest run        # unit tests
pnpm build             # verifies the Next.js build succeeds
```

### Rust (fixture contract)

```bash
cd contracts/counter
cargo test
cargo check --target wasm32v1-none
```

---

## Documentation

The documentation site is built with MkDocs (Material) from `docs/` and
`mkdocs.yml`, and published on Read the Docs with one copy per version. The API
reference is generated from `docs/openapi.yaml` on every build, so change the
spec rather than the page.

```bash
make docs-install   # one-time: .venv-docs with the docs toolchain
make docs-serve     # live preview on http://127.0.0.1:8000
make docs-build     # strict build: fails on broken links, anchors or pages missing from nav
```

New pages go in `docs/` and in `nav` in `mkdocs.yml`. The full guide, including
link conventions and how versions work, is
[`docs/contributing/docs.md`](docs/contributing/docs.md).

---

## Release process

Sorolens publishes container images to GitHub Packages (GHCR) and creates GitHub Releases automatically when a semantic version tag is pushed.

### Automated Release Workflow

When a tag following `v*.*.*` (e.g., `v0.2.0`) is pushed to GitHub, `.github/workflows/release.yml` triggers automatically and performs:

1. **Build and push container images to GHCR**:
   - `ghcr.io/<org>/sorolens-api:<tag>`
   - `ghcr.io/<org>/sorolens-indexer:<tag>`
   - Semver tag aliases (`X.Y.Z`, `X.Y`, `X`) and `latest` are published to GHCR.
   - Build metadata (`VERSION`, `GIT_SHA`) is injected into the binary build info.
2. **Artifact & Checksums generation**:
   - Computes SHA256 checksums (`checksums.txt`) for release archives.
3. **GitHub Release creation**:
   - Publishes the GitHub Release corresponding to the semver tag with release notes, source archives, and `checksums.txt`.

### Step-by-step Release Guide

Maintainers cut a release with the following steps:

1. **Verify CI**: Ensure all checks on `main` are passing.
2. **Update CHANGELOG.md**:
   - Move relevant items from `## [Unreleased]` to a new version section (e.g., `## [0.2.0] - YYYY-MM-DD`).
   - Update the comparison links at the bottom of `CHANGELOG.md`.
   - Commit and push the updated changelog to `main`:
     ```bash
     git checkout main && git pull
     git add CHANGELOG.md
     git commit -m "docs: prepare release v0.2.0"
     git push origin main
     ```
3. **Create and push the semver tag**:
   ```bash
   git tag -a v0.2.0 -m "Release v0.2.0"
   git push origin v0.2.0
   ```
4. **Monitor Release Workflow**:
   - Watch `.github/workflows/release.yml` under GitHub Actions.
   - Verify that container images appear on GitHub Packages (`ghcr.io`) and that the GitHub Release is published with `checksums.txt`.

---

## Walkthrough: adding a new XDR type decoder

This is the most common first contribution. The `packages/xdr` package exposes `decodeScVal(base64: string): unknown`, which converts a base64-encoded XDR `ScVal` into a plain JavaScript value. When the decoder encounters an unrecognized `ScVal` type, it returns the raw base64 string unchanged. Adding a new type means handling that case.

Start by opening an issue with the [new-decoder template](.github/ISSUE_TEMPLATE/new-decoder.yml) so the type, motivation, and test plan are captured before you write code. Maintainer review expectations for decoder PRs are described in [MAINTAINER.md](MAINTAINER.md).

### Step 1: understand the ScVal type you are adding

ScVal is defined in [stellar-xdr](https://github.com/stellar/stellar-xdr). Open the XDR source or the `@stellar/stellar-sdk` type definitions and find the `ScVal` union arm you want to handle. For this walkthrough we will add `scvMap` (a key-value map of `ScVal` to `ScVal`).

```typescript
// In @stellar/stellar-sdk, ScVal arms include:
// .switch().name === "scvMap"
// .value() returns xdr.ScMap, which is an array of xdr.ScMapEntry
// each ScMapEntry has .key() and .val(), both of type xdr.ScVal
```

### Step 2: locate the decoder file

```
packages/xdr/
  src/
    decode.ts       <- the main decoder, add your case here
    decode.test.ts  <- tests, add a test here
  index.ts          <- re-exports decodeScVal and decodeTopics
```

Open `src/decode.ts`. You will find a `switch` statement on `scVal.switch().name`:

```typescript
export function decodeScVal(base64: string): unknown {
  const scVal = xdr.ScVal.fromXDR(base64, "base64");
  switch (scVal.switch().name) {
    case "scvBool":
      return scVal.b();
    case "scvU32":
      return scVal.u32();
    case "scvI32":
      return scVal.i32();
    case "scvU64":
      return BigInt(scVal.u64().toString());
    case "scvI64":
      return BigInt(scVal.i64().toString());
    case "scvString":
      return scVal.str().toString("utf8");
    case "scvSymbol":
      return scVal.sym().toString("ascii");
    case "scvBytes":
      return scVal.bytes().toString("hex");
    case "scvAddress":
      return Address.fromScVal(scVal).toString();
    case "scvVec": {
      const vec = scVal.vec();
      return vec ? vec.map((item) => decodeScVal(item.toXDR("base64"))) : [];
    }
    // ... other cases
    default:
      // unrecognized type: return raw base64 so callers can handle it
      return base64;
  }
}
```

### Step 3: add the `scvMap` case

A map should decode to a plain JavaScript object. Keys that decode to a string or symbol become object keys; keys of other types are converted to their string representation.

```typescript
case "scvMap": {
  const entries = scVal.map();
  if (!entries) return {};
  const result: Record<string, unknown> = {};
  for (const entry of entries) {
    const decodedKey = decodeScVal(entry.key().toXDR("base64"));
    const decodedVal = decodeScVal(entry.val().toXDR("base64"));
    // Use the decoded key as a string property name.
    result[String(decodedKey)] = decodedVal;
  }
  return result;
}
```

### Step 4: write a test

Open `src/decode.test.ts` and add a test. The test builds the XDR from scratch using the SDK so it does not depend on a live network.

```typescript
import { describe, it, expect } from "vitest";
import { xdr } from "@stellar/stellar-sdk";
import { decodeScVal } from "./decode";
describe("decodeScVal", () => {
  // ... existing tests ...
  it("decodes scvMap to a plain object", () => {
    const entry = new xdr.ScMapEntry({
      key: xdr.ScVal.scvSymbol("balance"),
      val: xdr.ScVal.scvU32(42),
    });
    const map = xdr.ScVal.scvMap([entry]);
    const base64 = map.toXDR("base64");
    const result = decodeScVal(base64);
    expect(result).toEqual({ balance: 42 });
  });
  it("returns empty object for an empty scvMap", () => {
    const map = xdr.ScVal.scvMap([]);
    const result = decodeScVal(map.toXDR("base64"));
    expect(result).toEqual({});
  });
});
```

### Step 5: run the tests

```bash
cd packages/xdr
pnpm vitest run
```

All tests should pass. If you see a TypeScript error, check that you imported any SDK types you need at the top of `decode.ts`.

### Step 6: build and verify

```bash
pnpm build
```

This compiles TypeScript to `dist/`. Fix any compilation errors before committing.

### Step 7: commit and open a PR

```bash
git checkout -b feat/xdr-decode-map-type
git add packages/xdr/src/decode.ts packages/xdr/src/decode.test.ts
git commit -m "feat(xdr): add decoder for scvMap type"
git push origin feat/xdr-decode-map-type
```

Open a PR against `main`. Title: `feat(xdr): add decoder for scvMap type`. Body: `Closes #<issue-number>`.
That is the full cycle. Most XDR decoder contributions follow exactly this pattern.

For what happens after you open the PR — review turnaround, required approvals, and merge policy — see [MAINTAINER.md](MAINTAINER.md).
---

## Troubleshooting

If setup fails, the quickest fixes are usually environment variables or services not running.

### `go: command not found` after installing Go

The Go binary is often installed under `/usr/local/go/bin` or `$HOME/go/bin`, which may not be on your `PATH`.

```bash
export PATH=$PATH:/usr/local/go/bin
# or
export PATH=$PATH:$HOME/go/bin
```

Verify the change with:

```bash
go version
```

Windows-specific: add the Go install directory (typically `C:\Program Files\Go\bin`) and your user Go bin directory (for example `C:\Users\<you>\go\bin`) to `PATH`, then restart your terminal.

### Docker daemon is not running

If `docker compose up -d` fails or `docker ps` returns an error, the Docker daemon is usually the issue.

- Start Docker Desktop on macOS or Windows.
- On Linux, start the service and ensure your user can access it:

```bash
sudo systemctl start docker
sudo usermod -aG docker "$USER"
```

Then verify the daemon is responsive:

```bash
docker info
```

### `pnpm: command not found`

Node may be installed, but pnpm is not yet available on your `PATH`.

```bash
npm install -g pnpm@9
pnpm --version
```

If `npm` itself is missing, install Node first and then rerun the command above.

### `psql: command not found` (Windows)

The PostgreSQL client tools are not installed or their `bin` directory is not on `PATH`.
Install PostgreSQL or add the PostgreSQL `bin` folder (for example `C:\Program Files\PostgreSQL\<version>\bin`) to `PATH`, then restart the terminal and verify:

```powershell
psql --version
```

## Adding a new API route

Every new route in `apps/api/internal/router/router.go` must have a matching
entry in `apps/api/internal/router/rbac_policy.yaml` before the PR is merged.
The `TestRBACAuthorizationMatrix` test (issue #795) walks the chi router and
the policy file and fails if either has a route the other does not.

### Steps

1. **Add the route** to `router.go` with the appropriate scope and role middleware:
   ```go
   // Open read (scope only):
   get("/my-new-resource", h.ListMyNewResource)
   // Contributor mutation:
   r.With(scope, contributor).Post("/my-new-resource", h.CreateMyNewResource)
   // Admin-only:
   r.With(scope, admin).Get("/admin/my-resource", h.AdminMyResource)
   ```

2. **Add the policy entry** to `rbac_policy.yaml`:
   ```yaml
   - method: GET
     pattern: /my-new-resource
     anonymous: 200
     viewer: 200
     contributor: 200
     admin: 200

   - method: POST
     pattern: /my-new-resource
     anonymous: 401
     viewer: 403
     contributor: 200
     admin: 200
   ```

   Policy codes follow the `RequireRole` middleware convention:
   - `401` � no identity in context (unauthenticated)
   - `403` � authenticated but below the minimum role
   - `200` � the authorization layer passes; the handler may return any status

3. **Run the matrix test** locally to confirm:
   ```bash
   cd apps/api && go test ./internal/router/ -run TestRBACAuthorizationMatrix -v
   ```

4. **If the route is v1-only** (no v2 twin yet), add it to the `v2NotPorted`
   map in `apps/api/internal/handler/v2_test.go` with a short comment
   explaining why.

5. **Update `docs/openapi.yaml`** with the new path and schema, then
   regenerate the Go client:
   ```bash
   cd packages/go-client && oapi-codegen --config oapi-codegen.yaml ../../docs/openapi.yaml
   ```

6. **Run the SDK coverage check**:
   ```bash
   python3 scripts/check_sdk_coverage.py
   ```
   New operations that are not yet exposed by a hand-written SDK must be added
   to `scripts/sdk_coverage_allowlist.json` with a reason.
