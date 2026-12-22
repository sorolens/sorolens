# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- `sorolens snapshot --summary` prints only the storage and event counts of the current snapshot, with no storage rows. It supports structured output and cannot be combined with `--ledger` (#1020).
- `GET /api/v1/stats/global` and `GET /api/v2/stats/global` send an `X-Approximate-Totals: true|false` header mirroring the `approximate` body field, on cached responses too. Error responses do not carry it (#1012).
- Go client: the offline `examples/pagination` sample now shows how to checkpoint a listing safely. It reads whole pages with `NextPage`, saves `NextCursor` only after a page is processed, and resumes with a fresh `IterateContracts` from that token, printing the IDs before and after the checkpoint and asserting neither gaps nor duplicates. A regression test also shows that a cursor saved mid-page skips records (#1063).
- Python SDK: `ValidationError.details` returns the field-level problems of a 422 response as a read-only tuple of `ValidationDetail(field, message, code)`, in response order, so scripts can show validation feedback without parsing the exception string. Plain-text, empty and unstructured bodies give `()` instead of raising (#1062).
- Indexer shard coordinator: `Coordinator.PlanRebalance` previews the next rebalance without writing, listing each shard's old owner, proposed owner and reason (`unowned`, `owner_stale`, `owner_departed`) plus the live and stale workers, so operators can estimate worker movement before changing capacity. `Rebalance` now applies the same deterministic plan, so a preview and a real rebalance of the same state produce the same moves (#1036).
- `sorolens version --json` (and `--output json|yaml|jsonl`) prints build metadata for automation: `version`, `commit`, `build_date`, `dirty`, `go_version`, `os` and `arch`, with no styling. `Commit` and `BuildDate` can be injected with `-ldflags` and otherwise fall back to the VCS stamp Go embeds; keys are always present and are `""` when a local build recorded nothing. The plain `sorolens version` banner is unchanged (#1022).
- `sorolens doctor` checks the config file and active profile, API reachability and TLS, the API key and its scopes, server version compatibility and clock skew, printing pass, warn or fail with a fix hint for each. `--json` gives a stable, documented report, secrets are redacted from all output, and the command exits non-zero when a check fails (#815).
- `sorolens plugin list --all` explains plugin name collisions: every `sorolens-<name>` executable on `PATH` is listed in discovery order, the one that runs marked `active` and the rest `shadowed` with the path that wins (`status` and `shadowed_by` in `--json`). Listing never executes a plugin, and the default `plugin list` output is unchanged (#1023).
- Versioned documentation site (#847): `mkdocs.yml` at the repo root builds `docs/` with MkDocs Material and search, with navigation for getting started, self-hosting, API, SDKs, CLI, operations and contributing. Read the Docs builds it per version (latest, stable, release tags). The API reference is generated from `docs/openapi.yaml` at build time, and the Python SDK pages are pulled in from `packages/python-sdk`. Preview with `make docs-serve`; editing guide in `docs/contributing/docs.md`.
- Docs link checks (#847): the existing *SDKs and contracts* CI job runs a strict MkDocs build (broken internal links and anchors fail) when docs change, and the scheduled `docs-links.yml` workflow checks external links weekly. No new pull request check.
- Automated GitHub Actions release workflow (`release.yml`) for publishing container images to GHCR and creating GitHub Releases with SHA256 checksums on semver tag push (#544).
- Release process documentation in `CONTRIBUTING.md`.
- The browser extension is now discoverable from the product: a callout on the landing page and a **Browser extension** card in Settings that mints a key scoped to exactly the endpoints the extension calls (`read:contracts`, `write:contracts`) for pairing (#764).
- `extension/README.md` documents the pairing contract — the API key is the credential, and since #518 a bare `X-User-ID` header grants nothing. The old "copy `sorolens_user_id` out of localStorage" instructions, which had stopped working, are gone (#764).
- SDK auto-pagination for events and invocations (#770). Python: `Client.iter_events` / `iter_invocations` (async iterators on `AsyncClient`). Rust: `Client::contract_events_stream` / `contract_invocations_stream` (async pagers with `async fn next`, no new dependencies) and, with the `blocking` feature, `BlockingClient::contract_events_iter` / `contract_invocations_iter`. Pages are fetched lazily, the walk stops on the last cursor, the page size is clamped to the server maximum of 200, an error mid-walk is raised after the items already received, and a repeated cursor stops the walk (`PaginationError` / `Error::Pagination`) instead of looping. The `examples/pagination` samples cover the new iterators.

### Changed

- Documentation links (#847): links from `docs/` to repository files outside `docs/` now point at GitHub so they work on the docs site, and the outdated cosign and golangci-lint URLs were updated.
- Python SDK: the `invocations` resource passed its function filter to the generated client as `fn=`, which it does not accept, so every `invocations.list(...)`/`iter(...)` call raised `TypeError`. It now passes `function_name=` (#770).
- One site URL source for the dashboard (#761): `apps/web/lib/siteUrl.ts` reads `NEXT_PUBLIC_APP_URL` (one variable, one fallback) and now drives `metadataBase`, `robots.txt` and `sitemap.xml`, which previously read three different things — `NEXT_PUBLIC_SITE_URL` with a localhost fallback in the sitemap, `NEXT_PUBLIC_APP_URL` with a production fallback in robots, and `NEXT_PUBLIC_APP_URL` again in the root layout. `NEXT_PUBLIC_SITE_URL` is no longer read; deployments that set only it must rename it to `NEXT_PUBLIC_APP_URL`, or the sitemap falls back to `https://sorolens.xyz`. The sitemap now lists every public, non-personal route plus one entry per tracked contract (page-followed from `GET /api/v1/contracts`), and stamps entries with the API's `last_activity_at`/`added_at` instead of a fresh `new Date()` per request. `/events` no longer describes itself as the SSE stream — that is `/events/live`, which got its own metadata.
- Canonical domain consistency (#569): Standardized on canonical domain `sorolens.xyz` (`https://sorolens.xyz` for the web dashboard and `https://api.sorolens.xyz` for the API) across all documentation, metadata, configurations, and defaults, eliminating deprecated domain references (such as legacy `.dev`, Vercel staging preview, and `.com` endpoints). Added a CI grep guard to prevent regressions.
- Landing-page live stats state what they are: a loading skeleton while the first figures are in flight, an explicit age on any figure that is stale, and a distinct unavailable message when nothing could be read. A failed read is never rendered as a zero, and cached figures are no longer presented as current (#764).

## [0.1.0] - 2026-09-25

### Added

- Initial release.
- Contract event indexing: every event a tracked Soroban contract emits, decoded and stored in Postgres, queryable through the REST API.
- Invocation tracing with per-transaction CPU instructions, memory, ledger I/O bytes, and fees charged.
- Storage tracking: snapshots of temporary, persistent, and instance storage entries with TTL health.
- On-chain `sorolens-watchdog` contract integration for proactive contract monitoring and alerting.
- Alert subscriptions for storage-expiry and contract-status transitions.
- Multi-network support (testnet, mainnet, and futurenet) with a `?network=` filter on list endpoints.
- Snapshot / replay endpoints for reconstructing contract state at a historical ledger.
- TypeScript SDK, CLI, and dashboard packages under `packages/` and `apps/`.
- Rust watchdog contract under `contracts/watchdog`.

[Unreleased]: https://github.com/sorolens/sorolens/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/sorolens/sorolens/releases/tag/v0.1.0
