# sorolens-sdk

Typed Rust client for the [Sorolens](../../) API — Soroban contract events,
invocations, storage, contract analytics, and on-chain watchdog monitoring.

The crate is hand-written from [`docs/openapi.yaml`](../../docs/openapi.yaml)
and mirrors the surface of the generated Go client at
[`packages/go-client`](../go-client). It is meant for Soroban contract test
harnesses, off-chain workers, and CLIs written in Rust.

## Features

| Feature    | Default | Description                                                                |
| ---------- | ------- | -------------------------------------------------------------------------- |
| `async`    | yes     | Asynchronous `Client` built on `reqwest`.                                  |
| `blocking` | no      | Blocking `BlockingClient` for CLIs and harnesses without an async runtime. |

Both transports share the same request builders and response models, so a call
made by one is byte-for-byte the same request as the other.

## Installation

```toml
[dependencies]
sorolens-sdk = "0.1"
```

With the blocking transport as well:

```toml
[dependencies]
sorolens-sdk = { version = "0.1", features = ["blocking"] }
```

## Quickstart

```rust
use sorolens_sdk::{
    Client, ClientConfig, Error, ListContractsParams, ListWatchdogAlertsParams,
};

#[tokio::main]
async fn main() -> Result<(), Error> {
    let client = Client::new(
        ClientConfig::builder()
            .base_url("https://api.sorolens.xyz")
            .api_key("sl_your_api_key")
            .timeout(std::time::Duration::from_secs(10))
            .build()?,
    )?;

    let page = client.list_contracts(&ListContractsParams::default()).await?;
    for contract in &page.contracts {
        println!("{} is {}", contract.id, contract.status);
    }

    let alerts = client
        .list_watchdog_alerts(&ListWatchdogAlertsParams::default())
        .await?;
    println!("{} alerts", alerts.alerts.len());

    Ok(())
}
```

### Blocking

```rust
use sorolens_sdk::{BlockingClient, Error, GlobalStats};

fn main() -> Result<(), Error> {
    let client = BlockingClient::builder()
        .base_url("https://api.sorolens.xyz")
        .api_key("sl_your_api_key")
        .build()?;

    let GlobalStats { tracked_contracts, .. } = client.get_global_stats()?;
    println!("{tracked_contracts} contracts tracked");

    Ok(())
}
```

### Pagination

`Client::contract_events_stream` and `Client::contract_invocations_stream` return an
async pager (`while let Some(item) = stream.next().await`) of `Result` items that follows `next_cursor` for you; with the `blocking`
feature, `BlockingClient::contract_events_iter` and `contract_invocations_iter` do the same
as an `Iterator`. Pages are fetched lazily, the walk stops on the last page, `limit` is
clamped to `MAX_PAGE_SIZE` (200), and a failed request is yielded as an `Err` after the
items already received. A repeated cursor ends the walk with `Error::Pagination`.

Storage entries are walked the same way with `Client::contract_storage_stream` and
`BlockingClient::contract_storage_iter`. The `network`, `durability` and `status` filters in
`ListContractStorageParams` apply to every page.

```rust
use sorolens_sdk::{Client, Error, ListContractEventsParams};

async fn print_events(client: &Client, contract_id: &str) -> Result<(), Error> {
    let mut events =
        client.contract_events_stream(contract_id, ListContractEventsParams::default().limit(200));
    while let Some(event) = events.next().await {
        println!("{}", event?.id);
    }
    Ok(())
}
```

## Authentication

Most read endpoints accept an optional API key, sent as
`Authorization: Bearer <token>`. Configure it with `ClientConfigBuilder::api_key`
(or `Client::builder().api_key(..)`). Anonymous reads are allowed on the public
endpoints, and the header is simply omitted when no key is set.

Watchlist endpoints use an identity header instead; set it with
`ClientConfigBuilder::user_id` once those routes are covered.

## Endpoint coverage

| Module        | Endpoints                                         |
| ------------- | ------------------------------------------------- |
| `contracts`   | list, get, register                               |
| `events`      | list, stream                                      |
| `invocations` | list                                              |
| `storage`     | list, snapshot                                    |
| `stats`       | global stats, contract stats, forecast            |
| `watchdog`    | stats, alerts, monitored contracts, health checks |
| `health`      | `/health`, `/readyz`                              |

Admin API-key management and the per-user watchlist routes are not covered yet.

Every path is taken verbatim from `docs/openapi.yaml`; nothing is invented.

## Errors

Every operation returns `Result<T, Error>`. Non-2xx responses become
`Error::Api(ApiError)`, carrying:

- `status` — the HTTP status code,
- `code` — the machine-readable code (`INVALID_INPUT`, `RATE_LIMITED`, ...),
- `message` — the message from the API, or a synthesised fallback,
- `request_id` — the server-side request id when the API supplies one.

Local validation failures (an empty contract ID, an out-of-range `horizon` or
`limit`) are rejected with `Error::InvalidRequest` **before** any network call.

## Examples

Four runnable examples live in [`examples/`](examples). Each one runs offline
out of the box (a local `httpmock` server) and against a live API when
`SOROLENS_API_URL` is set:

| Example                                              | Shows                                                                        |
| ---------------------------------------------------- | ---------------------------------------------------------------------------- |
| [`examples/pagination.rs`](examples/pagination.rs)   | Paging contracts by hand, then `Client::contract_events_stream`.             |
| [`examples/errors.rs`](examples/errors.rs)           | `Error::Api` (404, structured body) and `Error::InvalidRequest`.             |
| [`examples/sse.rs`](examples/sse.rs)                 | Streaming `GET /api/v1/stream/events` with `reqwest::Response::chunk`.      |
| [`examples/webhooks.rs`](examples/webhooks.rs)       | Verifying `X-Sorolens-Signature` HMAC-SHA256 webhook deliveries.            |

```sh
cd packages/rust-sdk
cargo run --example pagination
SOROLENS_API_URL=https://api.sorolens.xyz cargo run --example errors
```

The webhook example carries a minimal SHA-256/HMAC implementation (the crate has
no crypto dependency) whose vectors are checked against FIPS 180-4 and RFC 4231
at runtime. CI runs every example, so they are always executable.

## Testing

The suite runs entirely offline: recorded responses shaped like the schemas in
`docs/openapi.yaml` live in `tests/fixtures/` and are served by
[`httpmock`](https://crates.io/crates/httpmock).

```sh
cargo test --all-features   # unit tests, integration tests, and doctests
cargo test --doc            # doctests only
```

## Publishing

The crate carries the metadata needed to publish (`description`, `license`,
`repository`, `keywords`, `categories`). Releases are cut from a
`rust-sdk-v<version>` tag by `.github/workflows/rust-sdk.yml`, which runs
`cargo publish` against the `CARGO_REGISTRY_TOKEN` repository secret.
