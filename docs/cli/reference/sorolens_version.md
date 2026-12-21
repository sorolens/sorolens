## sorolens version

Print the sorolens CLI version

### Synopsis

Print the sorolens CLI version.

With --json (or --output json|yaml|jsonl) it prints the version, commit, build
date, Go version, OS and architecture as structured data with no styling. Keys
are always present; a value the build did not record is an empty string.

```
sorolens version [flags]
```

### Options

```
  -h, --help   help for version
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
