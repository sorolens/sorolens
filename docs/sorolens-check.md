# CI/CD Contract Health Assertions with `sorolens-check`

`sorolens-check` is an official GitHub Action that asserts Soroban smart contract storage TTL and composite health scores in deploy and test pipelines.

## Motivation

On Stellar Soroban, contract storage entries have finite TTLs. If entries expire, contract state becomes archived or restored at high cost, potentially breaking dApps or dependent smart contracts. Deploy pipelines should verify that contracts maintain sufficient live ledgers and acceptable health scores before executing new deployments or routine tasks.

## Quickstart

Add this step to your GitHub Actions workflow:

```yaml
name: Contract Health Verification
on:
  schedule:
    - cron: '0 0 * * *' # Daily check
  workflow_dispatch:

jobs:
  assert-contract-health:
    runs-on: ubuntu-latest
    steps:
      - name: Verify Contract TTL and Health
        uses: sorolens/sorolens/.github/actions/sorolens-check@main
        with:
          contract-id: ${{ vars.CONTRACT_ID }}
          api-url: 'https://api.sorolens.xyz'
          api-key: ${{ secrets.SOROLENS_API_KEY }}
          min-ttl-ledgers: 50000 # ~3.5 days of ledgers
          min-health-score: 80
```

## Action Inputs and Outputs

See [.github/actions/sorolens-check/README.md](https://github.com/sorolens/sorolens/blob/main/.github/actions/sorolens-check/README.md) for full configuration options.

## Worked example: TTL ledger arithmetic (sample data)

This example uses **sample numbers** to show how the action compares a storage
entry's expiry with a reference ledger. It describes the current behavior of
[`check.mjs`](https://github.com/sorolens/sorolens/blob/main/.github/actions/sorolens-check/check.mjs).

### How the reference ledger is chosen

- `current-ledger` input (if provided) is used as the reference ledger.
- Otherwise the action uses `last_synced_ledger` from
  `GET /api/v1/contracts/{contract_id}/stats` (and falls back to `0` if missing).

For each storage entry from `GET /api/v1/contracts/{contract_id}/storage?limit=200`,
the action computes remaining TTL like this:

- use `ledgers_until_expiry` when the API provides it;
- otherwise compute `live_until_ledger - currentLedger` when `live_until_ledger` is present.

The action fails when `min-ttl-ledgers > 0` and any computed remaining TTL is
below that threshold.

### Example A: passing check (sample)

Sample inputs:

- `min-ttl-ledgers: 50000`
- `current-ledger` not set
- stats response sample: `last_synced_ledger = 100000`
- one storage entry sample: `live_until_ledger = 160000` (no `ledgers_until_expiry` field)

Arithmetic:

- reference ledger = `100000` (from `last_synced_ledger`)
- remaining TTL = `live_until_ledger - currentLedger = 160000 - 100000 = 60000` ledgers
- threshold comparison = `60000 < 50000` is **false**

Result: this entry passes the TTL assertion (60000 remaining ledgers is above the
50000-ledger minimum).

### Example B: below threshold (sample)

Sample inputs:

- `min-ttl-ledgers: 50000`
- `current-ledger: 100000` (explicit reference ledger)
- one storage entry sample: `ledgers_until_expiry = 12000`

Arithmetic/check:

- reference ledger = `100000` (explicit input)
- remaining TTL = `12000` (used directly because `ledgers_until_expiry` is present)
- threshold comparison = `12000 < 50000` is **true**

Result: the action records a failure for that storage entry and exits non-zero.
The `min-ttl` output/report reflects the lowest remaining TTL seen across entries.

### Troubleshooting: missing reference / unavailable sync data

If the reference ledger is missing or stale, TTL math can be misleading:

1. **Check the reference ledger first.** Confirm `last_synced_ledger` in the
   stats response, or pass `current-ledger` explicitly.
2. **Watch for `0` fallback.** If `current-ledger` is not set and stats do not
   provide `last_synced_ledger`, the action currently falls back to `0`, which can
   make remaining TTL look much larger than it really is.
3. **Check entry fields.** If a storage entry has neither `ledgers_until_expiry`
   nor `live_until_ledger`, the action cannot compute a remaining TTL for that
   entry.
4. **Confirm the contract is synced.** Re-run after the indexer/API has a recent
   `last_synced_ledger`, or supply a known current ledger via `current-ledger`.

When reporting an issue, include the `current-ledger` input (or stats
`last_synced_ledger`), the storage entry's `live_until_ledger` / `ledgers_until_expiry`,
and the action's reported `min-ttl`.