# Watchdog monitoring policies

The watchdog contract can store one bounded monitoring policy per registered
contract so thresholds are auditable and portable between operators.

## Layout

Policies live in **persistent** storage under `DataKey::Policy(contract_id)`:

| Field                | Type    | Rule                                              |
| -------------------- | ------- | ------------------------------------------------- |
| `warning_threshold`  | u32     | `>= 1`, alerts per window that mark a contract degraded |
| `critical_threshold` | u32     | `>= warning_threshold`, `<= 1_000_000`            |
| `expected_interval`  | u64     | seconds between status reports, `1..=31_536_000`  |
| `owner`              | Address | operator the policy belongs to                    |

The struct is fixed-size, so oversized policies cannot be expressed. Invalid
values fail with `Error::InvalidPolicy`; batches must hold 1..=20 entries
(`Error::BatchSizeInvalid`).

## Entry points

- `set_policy(admin, contract_id, policy)`: admin only (`require_auth` plus an
  admin check). The contract must be registered. Emits `PolicyUpdated`.
- `set_policies_batch(admin, entries)`: atomic; one invalid entry aborts all.
- `get_policy(contract_id) -> Option<MonitoringPolicy>` and
  `get_policies_batch(contract_ids)`: read-only.

Every write and read extends the policy entry TTL (and the instance TTL) with
the contract's standard thresholds. `deregister_contract` removes the policy.

## Writing a policy (admin)

```bash
soroban contract invoke --id $WATCHDOG --network testnet \
  --source-account $ADMIN_SECRET -- set_policy --admin $ADMIN \
  --contract_id $MONITORED \
  --policy '{"warning_threshold":3,"critical_threshold":10,"expected_interval":300,"owner":"'$OWNER'"}'
```

Writes are intentionally not exposed by the Sorolens CLI or SDK.

## Reading a policy

```bash
sorolens watchdog policy get $MONITORED --watchdog-contract-id $WATCHDOG \
  --source-account $ADDRESS
```

The Rust SDK exposes `sorolens_sdk::policy::MonitoringPolicy` to parse the
JSON result and validate it against the same bounds.

## Reading several policies at once

The Rust read interface (`contracts/watchdog/src/lib.rs`) exposes two
read-only entry points:

- `get_policy(contract_id) -> Option<MonitoringPolicy>` — one contract,
  `None` when no policy is set.
- `get_policies_batch(contract_ids) -> Vec<Option<MonitoringPolicy>>` — up to
  `MAX_BATCH_SIZE` contracts, with results in **request order**: the i-th
  result corresponds to the i-th requested address, so callers correlate
  returned positions with contract addresses themselves.

`None` means "no policy configured for this contract" — not an error, and
distinct from a policy whose thresholds would fail validation (the validator
rejects out-of-bounds values on write). To tell "registered but unconfigured"
apart from "unknown to the watchdog", check the contract registry separately.

### Annotated three-address example

Given these monitored contracts:

| Position | Contract | Configured? | `get_policies_batch` result |
| --- | --- | --- | --- |
| 0 | `CACAAA…A` | yes | `Some({warning_threshold: 2, critical_threshold: 5, expected_interval: 60, owner: <owner A>})` |
| 1 | `CACAAA…B` | no (registered, no policy) | `None` |
| 2 | `CACAAA…C` | no (not registered) | `None` |

A request `[A, B, C]` yields `[Some(policy_A), None, None]`; reordering the
request to `[C, A, B]` yields `[None, Some(policy_A), None]` — positions move
with the request order, which is how you map a result back to an address.

### Batch size limit

Batches hold 1..=20 entries: `MAX_BATCH_SIZE = 20`, matching the contract
constant, and the same limit applies to `set_policies_batch`. An empty batch or
more than 20 ids fails with `Error::BatchSizeInvalid` before anything is
processed; the stored policies are left untouched.

Tests: see
`get_policies_batch_preserves_positions_and_rejects_oversized` in
[contracts/watchdog/src/lib.rs#L2669](https://github.com/sorolens/sorolens/blob/main/contracts/watchdog/src/lib.rs#L2669)
(issue #1068), which covers the empty lower boundary, a full 20-entry mixed
batch of configured, unconfigured and unknown addresses, and the 21-entry
rejection.

The Sorolens CLI exposes single-contract reads with
`sorolens watchdog policy get <contract-id>` (read-only, nothing is signed or
submitted); batch reads require simulating `get_policies_batch` on the watchdog
contract directly.
