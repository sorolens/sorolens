## sorolens plugin list

List plugins found on PATH (nothing is executed)

### Synopsis

List the plugin executables (sorolens-*) found on PATH. Nothing is executed.

With --all, every executable for a name is listed in PATH order, so a name
collision shows which file runs ("active") and which are never reached
("shadowed", with the path that wins).

```
sorolens plugin list [flags]
```

### Options

```
      --all    Also list executables hidden by an earlier one with the same name, in PATH order
  -h, --help   help for list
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

* [sorolens plugin](sorolens_plugin.md)	 - Inspect external subcommand plugins
