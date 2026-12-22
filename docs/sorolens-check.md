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

## Worked TTL check (sample data)

All numbers below are **sample data** — replace them with your contract's
actual API responses. The examples document the action's current behavior; no
API or action change is proposed.

### The reference ledger

The action first fetches `GET /api/v1/contracts/{id}/stats`, whose
`last_synced_ledger` is the reference ledger every absolute expiry is measured
against:

```json
{
  "event_count": 12340,
  "invocation_count": 890,
  "storage_count": 4,
  "last_synced_ledger": 4200000,
  "window_event_count": 980,
  "window_invocation_count": 60,
  "window_duration": "24h"
}
```

With a reference ledger of 4,200,000, an entry expiring at ledger 4,260,000
has `4,260,000 - 4,200,000 = 60,000` ledgers remaining. If the synced ledger
is missing or you are checking against a known ledger, pass
`current-ledger` to override it.

### Threshold comparison

Then it fetches `GET /api/v1/contracts/{id}/storage?limit=200`. Each entry
carries either a relative `ledgers_until_expiry` or an absolute
`live_until_ledger`; absolute expiries convert to remaining ledgers as:

```
ledgers_remaining = live_until_ledger - current_ledger
```

With `min-ttl-ledgers: 50000` and reference ledger 4,200,000:

| entry key_xdr | expiry data | remaining | vs 50,000 | result |
| --- | --- | --- | --- | --- |
| `AAAA1111…` | `live_until_ledger: 4260000` | 60,000 | ≥ 50,000 | pass |
| `AAAA2222…` | `live_until_ledger: 4240000` | 40,000 | < 50,000 | **fail** |
| `AAAA3333…` | `ledgers_until_expiry: 55000` | 55,000 (relative) | ≥ 50,000 | pass |

The action fails when any entry is below the threshold, and also when a
required TTL check meets an entry with no readable expiry.

### Passing example

```yaml
- name: Verify Contract TTL and Health
  uses: sorolens/sorolens/.github/actions/sorolens-check@main
  with:
    contract-id: CAVRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C3VRQGH5
    api-url: 'https://api.sorolens.xyz'
    api-key: ${{ secrets.SOROLENS_API_KEY }}
    min-ttl-ledgers: 50000
    min-health-score: 80
```

Every entry above has at least 50,000 ledgers remaining and the health score
is ≥ 80, so the step reports `status: passed` and emits `min-ttl` and
`health-score` outputs.

### Below-threshold example

Same inputs, but one entry has `live_until_ledger: 4240000`. That leaves
40,000 ledgers, below the 50,000 threshold, so the step reports
`status: failed`, exits non-zero, and writes `::error::` annotations naming
the offending entry.

### Missing-reference troubleshooting step

If `last_synced_ledger` is unusable and an entry uses an absolute
`live_until_ledger`, the action fails with "has an absolute expiry but no
usable reference ledger" instead of guessing from ledger zero:

- Fix: pass `current-ledger: <ledger you trust>` in the action inputs.
- Or check why the API's synced ledger is missing: the contract may not be
  indexed yet, or you may be querying the wrong network.

The action's own tests cover this case:
[ttl.test.mjs](https://github.com/sorolens/sorolens/blob/main/.github/actions/sorolens-check/ttl.test.mjs)
(missing synced ledger, missing expiry data, the `current-ledger` override,
and empty storage), alongside
[check.test.mjs](https://github.com/sorolens/sorolens/blob/main/.github/actions/sorolens-check/check.test.mjs).

### Entrypoints and outputs

The action calls `GET /api/v1/contracts/{id}/stats`,
`GET /api/v1/contracts/{id}/storage`, and
`GET /api/v1/contracts/{id}/health-score` (defined in
[docs/openapi.yaml](openapi.yaml)) and emits `status`, `health-score`,
`min-ttl` and `storage-count`.
