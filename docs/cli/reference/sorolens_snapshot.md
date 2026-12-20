## sorolens snapshot

Show a storage and state snapshot for a contract

### Synopsis

Display a snapshot of a contract's storage entries and state.

By default, fetches the current state snapshot export. Supply --ledger to view
a historical storage snapshot as of a specific ledger sequence number.

Use --summary to print only the storage and event counts of the current
snapshot, without any storage rows. It also works with structured output
(--json, --output, --query). --summary cannot be combined with --ledger,
because historical snapshots carry no summary.

```
sorolens snapshot <contract-id> [flags]
```

### Examples

```
  # View current contract snapshot
  sorolens snapshot CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA

  # View snapshot at a historical ledger
  sorolens snapshot CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA --ledger 123456

  # Print only the storage and event counts
  sorolens snapshot CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA --summary

  # Output in machine-readable JSON format
  sorolens snapshot CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA --json
```

### Options

```
  -h, --help            help for snapshot
      --ledger uint32   Ledger sequence number to snapshot at
      --summary         Print only storage and event counts for the current snapshot (not with --ledger)
```

### Options inherited from parent commands

```
      --api-key string     API key for authenticating with the Sorolens API
      --api-url string     Sorolens API base URL
      --json               Output machine-readable JSON
      --network string     Stellar network (testnet, mainnet, futurenet, standalone)
      --no-color           Disable color output
      --output string      Output format (table, json, yaml or jsonl)
      --plugin-api-key     When dispatching to a plugin, pass the active profile's API key as SOROLENS_API_KEY (off by default)
      --profile string     Configuration profile name (default: $SOROLENS_PROFILE, then the default profile)
      --query string       jq-style path filter applied to structured output (e.g. '.items[].name')
      --timeout duration   Request timeout (default 10s)
```

### SEE ALSO

* [sorolens](sorolens.md)	 - Sorolens - Soroban smart contract observability CLI
