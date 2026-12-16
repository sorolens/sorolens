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

## Batch reads: ordering and missing results (sample)

`get_policies_batch(contract_ids)` returns one `Option<MonitoringPolicy>` per
input address, in the **same order** as the input vector. It does **not**
reorder, deduplicate, or drop missing entries.

Current interface (from [`contracts/watchdog/src/lib.rs`](https://github.com/sorolens/sorolens/blob/main/contracts/watchdog/src/lib.rs)):

```rust
pub fn get_policy(env: Env, contract_id: Address) -> Option<MonitoringPolicy> { /* ... */ }

pub fn get_policies_batch(
    env: Env,
    contract_ids: Vec<Address>,
) -> Vec<Option<MonitoringPolicy>> {
    if contract_ids.len() > MAX_BATCH_SIZE {
        panic_with_error!(&env, Error::BatchSizeInvalid);
    }
    let mut out: Vec<Option<MonitoringPolicy>> = Vec::new(&env);
    for id in contract_ids.iter() {
        out.push_back(Self::get_policy(env.clone(), id));
    }
    out
}
```

### Annotated 3-address example (sample addresses)

Input (request order matters):

1. `C...ADDR_A` (configured)
2. `C...ADDR_B` (no policy set)
3. `C...ADDR_C` (configured)

Sample returned JSON/value shape (conceptual):

```json
[
  { "warning_threshold": 3, "critical_threshold": 10, "expected_interval": 300, "owner": "G...OWNER" },
  null,
  { "warning_threshold": 1, "critical_threshold": 2, "expected_interval": 60, "owner": "G...OWNER" }
]
```

How to interpret:

- Output index `0` corresponds to `C...ADDR_A` (configured policy).
- Output index `1` corresponds to `C...ADDR_B` and is `null`/`None`, which means
  **no policy is stored** for that contract (not "unknown error").
- Output index `2` corresponds to `C...ADDR_C` (configured policy).

This means callers should correlate by position (or keep their own input list
alongside the result) instead of assuming configured policies are packed to the
front.

### Batch size limit

`get_policies_batch` rejects requests larger than `MAX_BATCH_SIZE` with
`Error::BatchSizeInvalid` (current limit: `20`, defined in
[`contracts/watchdog/src/lib.rs`](https://github.com/sorolens/sorolens/blob/main/contracts/watchdog/src/lib.rs)).

### Relevant local tests

- [`contracts/watchdog/src/lib.rs`](https://github.com/sorolens/sorolens/blob/main/contracts/watchdog/src/lib.rs) — `batch_policies_are_atomic_and_bounded`
  (covers batch reads in request order, `None` for missing policies, and batch-size rejection)
- [`packages/rust-sdk/src/policy.rs`](https://github.com/sorolens/sorolens/blob/main/packages/rust-sdk/src/policy.rs) — `MonitoringPolicy` parsing/validation helpers
