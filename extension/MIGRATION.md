# Proposed migration to `sorolens-extension`

> **Status: PROPOSAL ONLY — all proposed destinations are PENDING.**
> No files have moved, no `sorolens-extension` repository exists yet, and no
> package or store listing has been published from this plan. The current and
> only source of truth is [`extension/`](README.md) in
> [`sorolens/sorolens`](https://github.com/sorolens/sorolens).
>
> This document maps what a future extraction would include and how it can be
> reversed. Do not create the proposed repository, move files or publish
> packages from this document alone; decide that in the tracking issue first.

Tracking issue: [#1082](https://github.com/sorolens/sorolens/issues/1082).

## Scope

The extension is a zero-dependency Manifest V3 package with two browser
targets (Chrome and Firefox). It is not part of the root `pnpm` workspace:
`extension/package.json` is `@sorolens/extension`, `private: true`, and needs no
`npm install` or `pnpm install`.

This guide covers:

- every current source, build, test and documentation path;
- proposed paths in a future `sorolens-extension` repository (all PENDING);
- a clean-checkout local build for both browsers;
- the monorepo CI, release, product-link and ownership dependencies;
- store/publication links and their current gaps;
- a reversible cutover and rollback checklist;
- a claim-routing table and sample issue handoff so one task is never claimed
  in two repositories at once.

## Current inventory (source of truth)

### Paths

| Current path | Contents | Notes |
| --- | --- | --- |
| [`extension/package.json`](package.json) | `@sorolens/extension` scripts and metadata | Private, version `0.1.0`, ESM, Node `>=20`, zero dependencies, no lockfile. |
| [`extension/manifest.json`](manifest.json) | Chrome MV3 manifest | `minimum_chrome_version: 110`, module service worker, popup, options, content script, host permissions. |
| [`extension/manifest.firefox.json`](manifest.firefox.json) | Firefox MV3 manifest | Gecko id `extension@sorolens.xyz`, `strict_min_version: 142.0`, module event page (`background.scripts`), `data_collection_permissions.required: ["none"]`. |
| [`extension/scripts/build.mjs`](scripts/build.mjs) | Builds one target | Copies `src/` and the selected manifest into `dist/<target>/`. |
| [`extension/scripts/check.mjs`](scripts/check.mjs) | Static verification | `node --check` on all JS/MJS files, manifest validation, referenced-file checks, HTML asset checks. |
| [`extension/scripts/package.mjs`](scripts/package.mjs) | Store-ready zips | Builds both targets; refuses mismatched manifest versions; requires the `zip` command. |
| [`extension/scripts/smoke-isolated.mjs`](scripts/smoke-isolated.mjs) | Offline isolated-build harness | Stages only `package.json`, both manifests, `scripts/build.mjs` and `src/` in a temp directory, builds and verifies both targets, then cleans up. |
| [`extension/src/`](src) | Runtime source | `shared/` (`api.js`, `browser.js`, `constants.js`, `contract-id.js`, `messages.js`, `storage.js`), `background/` (`alerts.js`, `service-worker.js`), `content/` (`loader.js`, `content.js`, `content.css`), `popup/` (`popup.html`, `popup.js`, `popup.css`, `batch.js`), `options/` (`options.html`, `options.js`, `options.css`, `preview.js`), `icons/` (four PNGs). |
| [`extension/tests/`](tests) | Node test suites | `fixtures.mjs` plus 10 `*.test.mjs` files: `alerts`, `api`, `content`, `contract-id`, `isolated-build`, `manifest`, `options-preview`, `popup-batch`, `service-worker`, `storage`. Current suite has 84 tests. |
| [`extension/tools/generate-icons.py`](tools/generate-icons.py) | Optional icon generator | Python 3 standard library only. Hard-codes geometry derived from [`apps/web/public/logo.svg`](../apps/web/public/logo.svg); it does not read the monorepo at runtime. |
| [`extension/README.md`](README.md) | User and contributor guide | Install, configure, develop, test, package and manual store submission. |
| [`extension/MIGRATION.md`](MIGRATION.md) | This proposal | Stays with the extension docs while the proposal is pending. |
| `extension/dist/` | Generated build output | Ignored by the [root `.gitignore`](../.gitignore); never copied into a new repository. |

Related files outside `extension/` that are **not** part of the extension
package:

- [`LICENSE`](../LICENSE): repository Apache-2.0 license; copy if the future
  repository is created.
- [`apps/web/lib/extension.ts`](../apps/web/lib/extension.ts): dashboard
  install/release URLs and extension API-key scopes.
- [`apps/web/components/ExtensionCallout.tsx`](../apps/web/components/ExtensionCallout.tsx)
  and [`apps/web/components/settings/ExtensionSection.tsx`](../apps/web/components/settings/ExtensionSection.tsx):
  in-product links and extension-key flow.
- [`SECURITY.md`](../SECURITY.md): currently lists `extension/` in scope.
- [`.github/CODEOWNERS`](../.github/CODEOWNERS): current review ownership.
- [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) and
  [`.github/workflows/extension-release.yml`](../.github/workflows/extension-release.yml):
  current checks and release packaging.

### Proposed destination map (all PENDING)

A future repository is proposed as `sorolens/sorolens-extension` (PENDING). Its
layout should mirror the current `extension/` root so `scripts/check.mjs`,
`scripts/build.mjs`, `scripts/package.mjs` and `scripts/smoke-isolated.mjs`
continue to resolve their relative paths without edits.

| Current path | Proposed destination in `sorolens-extension` | Status |
| --- | --- | --- |
| `extension/package.json` | `package.json` | PENDING |
| `extension/manifest.json` | `manifest.json` | PENDING |
| `extension/manifest.firefox.json` | `manifest.firefox.json` | PENDING |
| `extension/scripts/` | `scripts/` | PENDING |
| `extension/src/` | `src/` | PENDING |
| `extension/tests/` | `tests/` | PENDING |
| `extension/tools/` | `tools/` | PENDING |
| `extension/README.md` | `README.md` | PENDING |
| `extension/MIGRATION.md` | Keep here as history or copy to `docs/migration-from-monorepo.md` | PENDING |
| Root `LICENSE` | `LICENSE` | PENDING |
| New repository CI/release workflows | `.github/workflows/ci.yml` and `.github/workflows/release.yml` | PENDING |
| New repository security/ownership docs | `SECURITY.md`, `CONTRIBUTING.md`, `CODEOWNERS` | PENDING |

Do not copy `extension/dist/`, caches or secrets. There are no runtime or build
imports from `extension/` into `apps/`, `packages/`, `services/` or the Rust
workspace; the only bridge is the API contract the extension calls and the
dashboard links/key flow that point users to it.

### Browser build targets

| Target | Source manifest | Build output | Runtime shape |
| --- | --- | --- | --- |
| Chrome | [`manifest.json`](manifest.json) | `dist/chrome/manifest.json` + `dist/chrome/src/` | MV3 module service worker; Chrome 110+. |
| Firefox | [`manifest.firefox.json`](manifest.firefox.json) | `dist/firefox/manifest.json` + `dist/firefox/src/` | MV3 module event page (`background.scripts`); Firefox 142+; Gecko id `extension@sorolens.xyz`. |

`scripts/build.mjs` validates that the chosen manifest is Manifest V3 before
replacing `dist/<target>/`. `scripts/package.mjs` builds both, refuses to run
if the two manifest versions differ, and writes:

- `dist/sorolens-<version>-chrome.zip`
- `dist/sorolens-<version>-firefox.zip`

Each zip puts `manifest.json` at the archive root for store submission.

## Clean-checkout local build

Prerequisites:

- Node.js 20 or newer (from [`package.json`](package.json) `engines`).
- The `zip` command for packaging only (`scripts/package.mjs`).
- Python 3 for optional icon regeneration only (`tools/generate-icons.py`).
- No package installation or network access for checks, tests and builds.

From a clean checkout, run from the repository root:

```bash
cd extension

node scripts/check.mjs
node --test "tests/*.test.mjs"
node scripts/smoke-isolated.mjs

node scripts/build.mjs chrome
node scripts/build.mjs firefox
```

Expected results:

- `check.mjs` syntax-checks every extension JS/MJS module and validates both
  manifests and their referenced assets.
- `node --test "tests/*.test.mjs"` runs the full `node:test` suite (84 tests at
  the time of writing).
- `smoke-isolated.mjs` copies the build inputs to a temporary directory,
  builds both targets and verifies each bundle's manifest and local asset
  references.
- Builds produce `extension/dist/chrome/` and `extension/dist/firefox/`.

Load and smoke-test the builds:

1. Chrome: open `chrome://extensions`, enable **Developer mode**, choose
   **Load unpacked** and select `extension/dist/chrome/`.
2. Firefox: open `about:debugging#/runtime/this-firefox`, choose **Load
   Temporary Add-on…** and select `extension/dist/firefox/manifest.json`.
3. In each browser, open the extension's options page, save an API key and
   check the popup/options flow described in [`README.md`](README.md).

Package for both stores (requires `zip`):

```bash
node scripts/package.mjs
```

The current version is `0.1.0`, so this writes
`dist/sorolens-0.1.0-chrome.zip` and `dist/sorolens-0.1.0-firefox.zip`.
`npm run build`, `npm run package` and the other script wrappers in
[`package.json`](package.json) call the same Node scripts; none of them install
dependencies.

## Monorepo checks and workflow dependencies

| Monorepo dependency | What it does today | What a future extraction must handle (PENDING) |
| --- | --- | --- |
| [`ci.yml`](../.github/workflows/ci.yml) Web job | Runs `node scripts/check.mjs` and `node --test "tests/*.test.mjs"` with `working-directory: extension`; no install step. These are steps inside an existing job so the five-PR-check cap is preserved. | While the extension stays here, these steps remain. At cutover, remove/redirect them in the same PR and add equivalent required checks to the new repository. |
| [`extension-release.yml`](../.github/workflows/extension-release.yml) | Triggers on `extension-v*` tags and manual dispatch; Node 20; runs check, tests, `npm run build`, `npx --yes web-ext lint --source-dir dist/firefox`, `npm run package`; uploads `sorolens-extension` artifact from `extension/dist/*.zip`; attaches zips to GitHub releases on tags. | New repository needs an equivalent workflow and tag/release convention (PENDING). Keep the monorepo workflow until the new one is proven, then retire it. Existing `extension-v*` tags/releases stay in monorepo history. |
| `scripts/check-canonical-domains.mjs` (`pnpm check:domains`) | Scans tracked repository files, including `extension/`, for banned non-canonical domains. | New repository should add an equivalent check or explicitly accept the canonical-domain policy (PENDING). |
| Root `pnpm-workspace.yaml` and root scripts | The workspace lists `apps/web` and `packages/*`; `extension/` is deliberately excluded. Root `pnpm lint`, `pnpm test`, `pnpm build` and `format:check` do not cover the extension. | Do not rely on root `pnpm -r` commands for extension checks; use the explicit commands above or new-repository CI. |
| [`.github/workflows/docs-links.yml`](../.github/workflows/docs-links.yml) | Checks links under `docs/**/*.md`, root `README.md` and `CONTRIBUTING.md`; it does not check `extension/README.md` or this file. | Add a Markdown link check to the new repository if link checking is required there (PENDING). |
| Supply-chain workflows (`supply-chain.yml`, release automation) | Monorepo gitleaks scans repository history; Node audit runs against locked pnpm/npm workspaces, which do not include this zero-dependency extension. | New repository needs its own secret scanning, workflow dependency updates (Renovate/Dependabot) and release permissions (PENDING). |

The extension's release workflow already states the intended split: packaging
does not run on pull requests, and Chrome Web Store / AMO uploads are manual
with no credentials committed. Any new repository must preserve that boundary.

## Store links and publication

There are **no Chrome Web Store or Firefox AMO listing URLs in this checkout
yet**. Store submission is manual and documented in [`README.md`](README.md).

Current links and publication details:

- [`apps/web/lib/extension.ts`](../apps/web/lib/extension.ts) defines
  `EXTENSION_INSTALL_URL` as
  `https://github.com/sorolens/sorolens/tree/main/extension` and
  `EXTENSION_RELEASES_URL` as
  `https://github.com/sorolens/sorolens/releases/latest`. They are consumed by
  [`ExtensionCallout.tsx`](../apps/web/components/ExtensionCallout.tsx) and
  [`ExtensionSection.tsx`](../apps/web/components/settings/ExtensionSection.tsx)
  and asserted in dashboard tests.
- Proposed Chrome Web Store listing URL: PENDING (not published; the extension
  ID is not assigned or recorded here until the first store upload).
- Proposed Firefox AMO listing URL: PENDING (not published). The manifest's
  Gecko id `extension@sorolens.xyz` is the stable add-on identity and should be
  preserved if the listing is moved to new repository ownership.
- Proposed store-account ownership and release-signer/uploader access: PENDING.
- Account for the future repository and its install/release links: PENDING.

At cutover, update `EXTENSION_INSTALL_URL` and `EXTENSION_RELEASES_URL` in the
same monorepo PR that changes the source of truth, and only after the new
repository/release or store listing exists. Keep old monorepo tags/releases
intact for rollback and historical downloads.

## Ownership and security

Current ownership (verified in this checkout):

- [`.github/CODEOWNERS`](../.github/CODEOWNERS) has no `/extension/` rule;
  the default `* @Emmanuellsensai` rule applies to `extension/`. Workflow
  changes under `.github/` additionally require `@TemiMustapha`.
- `apps/api/` and `apps/web/` changes are owned by `@Emmanuellsensai` and
  `@TemiMustapha`.
- [`SECURITY.md`](../SECURITY.md) lists the browser extension (`extension/`) in
  scope and routes reports to `security@sorolens.xyz`.
- Store accounts, publisher identities and release credentials are not stored
  in the repository.

Proposed ownership (all PENDING, to be decided in the tracking issue before any
new repository is created):

- New-repository `CODEOWNERS` entry and maintainer team.
- Branch protection, required checks, tag/release permissions and release
  reviewers.
- Store-account owner(s) for Chrome Web Store and AMO, and a named backup.
- Security policy/contact for the new repository, plus an update to
  `SECURITY.md` here after cutover.

## Reversible cutover checklist

Every action below is **PENDING** and must be approved in
[#1082](https://github.com/sorolens/sorolens/issues/1082) before execution.

### 1. Approve and baseline

- [ ] Record maintainer approval for the proposed repository name
      (`sorolens/sorolens-extension`, PENDING), visibility, license and owners.
- [ ] Confirm store-account ownership and whether the Firefox Gecko id
      `extension@sorolens.xyz` / existing Chrome item must be preserved.
- [ ] Record the baseline: both manifests are at `0.1.0`; 84 extension tests
      pass; both `node scripts/package.mjs` zips build; run
      `node scripts/build.mjs chrome` and `firefox` successfully.
- [ ] Ensure monorepo `main` is green before freezing extension work.

### 2. Prepare the proposed repository (PENDING)

- [ ] Create `sorolens/sorolens-extension` only when approved (PENDING).
- [ ] Copy the tree preserving relative paths (`package.json`, both manifests,
      `scripts/`, `src/`, `tests/`, `tools/`, `README.md`) and copy
      [`LICENSE`](../LICENSE). Exclude `dist/`, caches and secrets.
- [ ] Add adapted `SECURITY.md`, `CONTRIBUTING.md` and `CODEOWNERS` with the
      approved owners (PENDING).
- [ ] Add equivalent CI checks to the new repository: `node scripts/check.mjs`,
      `node --test "tests/*.test.mjs"`, `node scripts/smoke-isolated.mjs`,
      Chrome and Firefox builds, and the Firefox `web-ext` lint (PENDING).
- [ ] Add an equivalent release workflow with approved tag convention and
      artifact name (PENDING). Keep store uploads manual and credential-free.
- [ ] Verify the clean-checkout commands and packaging outputs in the new
      repository, and compare zip contents/versions with the monorepo build.

### 3. Freeze and cut over

- [ ] Announce a freeze window; apply the routing table below so only one
      repository is canonical for each item.
- [ ] Move open extension issues/PRs with the sample handoff template. Create
      the new issue first, add a `moved-from` link, then close the old issue as
      moved. Never leave two open, claimable copies.
- [ ] Open one atomic monorepo cutover PR that:
      - removes/redirects `extension/` according to the approved option
        (PENDING: remove files or leave a short read-only pointer);
      - removes the two extension steps from `ci.yml` if the source moved;
      - retires `extension-release.yml` in favour of the new repository;
      - updates `EXTENSION_INSTALL_URL` and `EXTENSION_RELEASES_URL` in
        `apps/web/lib/extension.ts` (and any tests that hard-code URLs);
      - updates [`SECURITY.md`](../SECURITY.md), `CODEOWNERS` if needed and
        `CHANGELOG.md`.
- [ ] Merge only after the new repository's checks and a dry-run package
      succeed. Publish the first new-repository release only after merge.

### 4. Verify and close out

- [ ] Verify both new repository build targets and zip names match the
      manifests' `0.1.0` version.
- [ ] Verify dashboard extension links resolve to the new repository/store
      listing and run the relevant `apps/web` tests.
- [ ] Update store listings if applicable; keep the same Gecko id and Chrome
      item identity.
- [ ] Close the migration tracking issue after a short soak period, keeping a
      link to the cutover PR and new repository.

### Rollback steps

Before cutover, rolling back is trivial: leave `extension/` in the monorepo
unchanged, archive/delete the unused proposed repository if one was staged, and
change this document's status back to proposal-only. No user-facing links
should have changed.

After cutover:

1. Freeze the new repository and record its latest commit.
2. If the new repository has commits not in the monorepo, port them back into
   `extension/` first (cherry-pick or patch). Do not drop work during rollback.
3. Revert the atomic monorepo cutover PR. That restores `extension/`, the two
   `ci.yml` steps, `extension-release.yml`, the dashboard URLs,
   `SECURITY.md` and `CODEOWNERS` in one revert.
4. Disable or archive the new repository workflows. Keep any tags/releases
   already published; do not delete store listings or reuse the Gecko id for a
   different add-on.
5. Move open issues back to the monorepo using the handoff template, close the
   new-repository copies as moved, and reopen the relevant monorepo claim
   point.
6. Re-run the clean-checkout validation in the restored monorepo:
   `node scripts/check.mjs`, `node --test "tests/*.test.mjs"`,
   `node scripts/smoke-isolated.mjs`, `node scripts/build.mjs chrome` and
   `node scripts/build.mjs firefox`.

## Routing table: one canonical queue

Rule: every task has exactly one open canonical issue in exactly one
repository. A cross-repository dependency is a link to the canonical issue, not
a second claimable copy. Assign one contributor only after the canonical issue
is confirmed.

| Work item | Canonical location today | Proposed location after cutover (PENDING) | Where to claim |
| --- | --- | --- | --- |
| Extension runtime, manifests, scripts, tests, tools, extension docs | `sorolens/sorolens` → `extension/` | `sorolens/sorolens-extension` (PENDING) | The issue in the canonical repository; do not mirror it in both. |
| Extension CI checks and packaging/release workflow | `.github/workflows/ci.yml` Web steps and `extension-release.yml` | New repository workflows (PENDING) | The single migration/cutover tracking issue until cutover is merged. |
| Store submission, listing text, publisher account access | Manual; tracked in monorepo issues | New repository issue or agreed ops queue (PENDING) | One designated release owner, PENDING; no duplicate issue. |
| API behavior the extension calls | `sorolens/sorolens` → `apps/api/` and `docs/openapi.yaml` | Same monorepo | Monorepo issue. Extension issue, if any, must link to it as blocked/dependency. |
| Dashboard extension-key flow and install/release links | `sorolens/sorolens` → `apps/web/lib/extension.ts`, `apps/web/components/` | Same monorepo | Monorepo issue; coordinate with the cutover PR. |
| Security reports | Monorepo [`SECURITY.md`](../SECURITY.md) | New repository policy (PENDING), with monorepo scope updated | `security@sorolens.xyz` until the new contact is announced. |
| The extraction itself | [#1082](https://github.com/sorolens/sorolens/issues/1082) | Close after cutover verification | Only the tracking issue; do not open a parallel migration issue. |

## Sample issue handoff

Use this sample when moving an open issue from the monorepo to the future
repository. The URLs and paths marked PENDING are placeholders, not live links.
Replace `OLD` with the previous issue number; create the new issue first, then
close the old one as moved only after the new issue exists.

````markdown
Title: [extension] Remove stale Track button when an anchor changes contract (moved from sorolens/sorolens#OLD)

## Handoff / canonical claim

- Canonical claim: this issue only.
- Previous issue: https://github.com/sorolens/sorolens/issues/OLD (closed as moved; do not claim there).
- Proposed source-of-truth repository: sorolens/sorolens-extension (PENDING; remove this note only after cutover).
- Claim rule: one assignee; do not create a duplicate issue in the other repository.

## Scope

- Files before cutover: extension/src/content/content.js, extension/tests/content.test.mjs
- Files in the proposed repository (PENDING): src/content/content.js, tests/content.test.mjs
- Problem: when an anchor changes from contract A to contract B, a stale Track button for A can remain actionable.
- Expected: reconciliation removes the stale A button and keeps only B actionable, with existing coverage extended if needed.

## Verification

```bash
cd extension          # in the proposed repository: repository root (PENDING)
node scripts/check.mjs
node --test "tests/*.test.mjs"
node scripts/smoke-isolated.mjs
```

## Dependencies and rollback

- API/dashboard dependencies stay in sorolens/sorolens: none for this content-script fix.
- Migration status: see https://github.com/sorolens/sorolens/issues/1082.
- If cutover is rolled back, this issue moves back to sorolens/sorolens using
  the same handoff format.
````
