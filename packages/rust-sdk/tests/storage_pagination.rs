#![cfg(any(feature = "async", feature = "blocking"))]

//! Auto-pagination over contract storage (issue #1050).

use httpmock::prelude::*;
use httpmock::Mock;
use serde_json::{json, Value};
use sorolens_sdk::*;

const CONTRACT_ID: &str = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABSC4";
const STORAGE_PATH: &str =
    "/api/v1/contracts/CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABSC4/storage";

fn params() -> ListContractStorageParams {
    ListContractStorageParams::default()
        .limit(2)
        .network(Network::Testnet)
        .durability(Durability::Persistent)
        .status(StorageStatus::Live)
}

fn body(keys: &[&str], next_cursor: &str) -> String {
    let fixture: Value = serde_json::from_str(include_str!("fixtures/storage_page.json")).unwrap();
    let entries: Vec<Value> = keys
        .iter()
        .map(|key| {
            let mut entry = fixture["storage"][0].clone();
            entry["key_xdr"] = json!(key);
            entry
        })
        .collect();
    json!({ "storage": entries, "next_cursor": next_cursor }).to_string()
}

/// Mounts one page. It only matches when every filter is on the request.
fn mount<'a>(
    server: &'a MockServer,
    cursor: Option<&'static str>,
    keys: &[&str],
    next_cursor: &str,
) -> Mock<'a> {
    let body = body(keys, next_cursor);
    server.mock(|when, then| {
        let when = when
            .method(GET)
            .path(STORAGE_PATH)
            .query_param("limit", "2")
            .query_param("network", "testnet")
            .query_param("durability", "persistent")
            .query_param("status", "live");
        match cursor {
            Some(cursor) => {
                when.query_param("cursor", cursor);
            }
            None => {
                when.matches(|req| {
                    !req.query_params
                        .iter()
                        .flatten()
                        .any(|(name, _)| name == "cursor")
                });
            }
        }
        then.status(200)
            .header("content-type", "application/json")
            .body(body);
    })
}

/// Two full pages followed by an empty terminal page.
fn multi_page(server: &MockServer) -> [Mock<'_>; 3] {
    [
        mount(server, None, &["k1", "k2"], "p1"),
        mount(server, Some("p1"), &["k3", "k4"], "p2"),
        mount(server, Some("p2"), &[], ""),
    ]
}

/// A to B to A: the second page points back at the first cursor.
fn cycle(server: &MockServer) -> [Mock<'_>; 2] {
    [
        mount(server, Some("A"), &["k1"], "B"),
        mount(server, Some("B"), &["k2"], "A"),
    ]
}

#[cfg(feature = "async")]
mod asynchronous {
    use super::*;

    async fn drain(
        server: &MockServer,
        params: ListContractStorageParams,
    ) -> Vec<Result<String, Error>> {
        let client = Client::builder()
            .base_url(server.base_url())
            .build()
            .expect("client builds");
        let mut entries = client.contract_storage_stream(CONTRACT_ID, params);
        let mut out = Vec::new();
        while let Some(entry) = entries.next().await {
            out.push(entry.map(|entry| entry.key_xdr));
        }
        out
    }

    #[tokio::test]
    async fn storage_stream_walks_to_the_empty_terminal_page() {
        let server = MockServer::start_async().await;
        let mocks = multi_page(&server);

        let keys: Vec<String> = drain(&server, params())
            .await
            .into_iter()
            .map(Result::unwrap)
            .collect();

        assert_eq!(keys, ["k1", "k2", "k3", "k4"]);
        assert_eq!(mocks.map(|mock| mock.hits()), [1, 1, 1]);
    }

    #[tokio::test]
    async fn storage_stream_reports_a_repeated_cursor() {
        let server = MockServer::start_async().await;
        let mocks = cycle(&server);

        let out = drain(&server, params().cursor("A")).await;

        assert_eq!(out.len(), 3);
        assert!(matches!(out[2], Err(Error::Pagination(_))));
        assert_eq!(mocks.map(|mock| mock.hits()), [1, 1]);
    }
}

#[cfg(feature = "blocking")]
mod blocking {
    use super::*;

    fn drain(server: &MockServer, params: ListContractStorageParams) -> Vec<Result<String, Error>> {
        let client = BlockingClient::builder()
            .base_url(server.base_url())
            .build()
            .expect("client builds");
        client
            .contract_storage_iter(CONTRACT_ID, params)
            .map(|entry| entry.map(|entry| entry.key_xdr))
            .collect()
    }

    #[test]
    fn storage_iter_walks_to_the_empty_terminal_page() {
        let server = MockServer::start();
        let mocks = multi_page(&server);

        let keys: Vec<String> = drain(&server, params())
            .into_iter()
            .map(Result::unwrap)
            .collect();

        assert_eq!(keys, ["k1", "k2", "k3", "k4"]);
        assert_eq!(mocks.map(|mock| mock.hits()), [1, 1, 1]);
    }

    #[test]
    fn storage_iter_reports_a_repeated_cursor() {
        let server = MockServer::start();
        let mocks = cycle(&server);

        let out = drain(&server, params().cursor("A"));

        assert_eq!(out.len(), 3);
        assert!(matches!(out[2], Err(Error::Pagination(_))));
        assert_eq!(mocks.map(|mock| mock.hits()), [1, 1]);
    }
}
