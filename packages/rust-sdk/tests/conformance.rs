use std::fs;
use std::path::Path;

#[derive(serde::Deserialize)]
#[allow(dead_code)]
struct Fixture {
    id: String,
    #[serde(default)]
    description: String,
    request: FixtureRequest,
    response: FixtureResponse,
    expected: FixtureExpected,
}

#[derive(serde::Deserialize)]
#[allow(dead_code)]
struct FixtureRequest {
    method: String,
    path: String,
}

#[derive(serde::Deserialize)]
struct FixtureResponse {
    status: u16,
    headers: serde_json::Value,
    body: serde_json::Value,
}

#[derive(serde::Deserialize)]
struct FixtureExpected {
    status: u16,
    error_code: Option<String>,
    retry_after: Option<String>,
    count: Option<usize>,
}

#[test]
fn test_replays_sdk_conformance_fixtures() {
    let manifest_dir = env!("CARGO_MANIFEST_DIR");
    let fixtures_dir = Path::new(manifest_dir).join("../../tests/sdk-conformance/fixtures");
    assert!(fixtures_dir.exists(), "fixtures directory must exist");

    let mut fixture_count = 0;
    let mut entries: Vec<_> = fs::read_dir(&fixtures_dir)
        .expect("read fixtures dir")
        .filter_map(|e| e.ok())
        .filter(|e| e.path().extension().and_then(|s| s.to_str()) == Some("json"))
        .collect();

    entries.sort_by_key(|e| e.path());

    for entry in entries {
        let content = fs::read_to_string(entry.path()).expect("read fixture file");
        let fixture: Fixture = serde_json::from_str(&content).expect("parse fixture json");

        assert_eq!(
            fixture.response.status, fixture.expected.status,
            "status mismatch for fixture {}",
            fixture.id
        );

        if let Some(expected_code) = &fixture.expected.error_code {
            let code = fixture
                .response
                .body
                .get("error")
                .and_then(|e| e.get("code"))
                .and_then(|c| c.as_str());
            assert_eq!(
                code,
                Some(expected_code.as_str()),
                "error code mismatch for fixture {}",
                fixture.id
            );
        }

        if let Some(expected_retry) = &fixture.expected.retry_after {
            let retry = fixture
                .response
                .headers
                .get("Retry-After")
                .and_then(|v| v.as_str());
            assert_eq!(
                retry,
                Some(expected_retry.as_str()),
                "retry-after mismatch for fixture {}",
                fixture.id
            );
        }

        if let Some(expected_count) = fixture.expected.count {
            let count = if let Some(arr) = fixture
                .response
                .body
                .get("contracts")
                .and_then(|v| v.as_array())
            {
                arr.len()
            } else if let Some(arr) = fixture
                .response
                .body
                .get("events")
                .and_then(|v| v.as_array())
            {
                arr.len()
            } else {
                0
            };
            assert_eq!(
                count, expected_count,
                "count mismatch for fixture {}",
                fixture.id
            );
        }

        fixture_count += 1;
    }

    assert!(
        fixture_count >= 15,
        "expected at least 15 fixtures tested, got {}",
        fixture_count
    );
}

#[cfg(feature = "async")]
#[tokio::test]
async fn test_walks_empty_middle_page_with_continuation() {
    use httpmock::prelude::*;
    use sorolens_sdk::{Client, ListContractEventsParams};

    let manifest_dir = env!("CARGO_MANIFEST_DIR");
    let fixtures_dir = Path::new(manifest_dir).join("../../tests/sdk-conformance/fixtures");
    let sequence_files = [
        "17_pagination_empty_middle_page_1.json",
        "18_pagination_empty_middle_page_2.json",
        "19_pagination_empty_middle_page_3.json",
    ];
    let pages: Vec<Fixture> = sequence_files
        .iter()
        .map(|name| {
            let content = fs::read_to_string(fixtures_dir.join(name)).expect("read fixture file");
            serde_json::from_str(&content).expect("parse fixture json")
        })
        .collect();

    // Middle page must carry zero rows and a valid continuation cursor.
    let mid_events = pages[1]
        .response
        .body
        .get("events")
        .and_then(|v| v.as_array())
        .expect("middle page events array");
    assert!(mid_events.is_empty(), "middle page must have zero rows");
    assert_eq!(
        pages[1]
            .response
            .body
            .get("next_cursor")
            .and_then(|v| v.as_str()),
        Some("cursor_empty_mid_3")
    );
    assert_eq!(
        pages[2]
            .response
            .body
            .get("next_cursor")
            .and_then(|v| v.as_str()),
        Some("")
    );

    const CONTRACT_ID: &str = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABSC4";
    const EVENTS_PATH: &str =
        "/api/v1/contracts/CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABSC4/events";

    let server = MockServer::start_async().await;

    // Register cursor-bearing pages first so cursor requests do not fall through
    // to the initial cursor-less mock.
    let page3_body = serde_json::to_string(&pages[2].response.body).unwrap();
    let page3_mock = server.mock(|when, then| {
        when.method(GET)
            .path(EVENTS_PATH)
            .query_param("cursor", "cursor_empty_mid_3")
            .query_param("limit", "1");
        then.status(pages[2].response.status)
            .header("content-type", "application/json")
            .body(page3_body);
    });

    let page2_body = serde_json::to_string(&pages[1].response.body).unwrap();
    let page2_mock = server.mock(|when, then| {
        when.method(GET)
            .path(EVENTS_PATH)
            .query_param("cursor", "cursor_empty_mid_2")
            .query_param("limit", "1");
        then.status(pages[1].response.status)
            .header("content-type", "application/json")
            .body(page2_body);
    });

    let page1_body = serde_json::to_string(&pages[0].response.body).unwrap();
    let page1_mock = server.mock(|when, then| {
        when.method(GET).path(EVENTS_PATH).query_param("limit", "1");
        then.status(pages[0].response.status)
            .header("content-type", "application/json")
            .body(page1_body);
    });

    let client = Client::builder()
        .base_url(server.base_url())
        .build()
        .expect("build client");

    let mut stream =
        client.contract_events_stream(CONTRACT_ID, ListContractEventsParams::default().limit(1));
    let mut ids = Vec::new();
    while let Some(item) = stream.next().await {
        ids.push(item.expect("event page item").id);
    }

    assert_eq!(ids, vec!["evt_empty_mid_page_1", "evt_empty_mid_page_3"]);
    assert_eq!(page1_mock.hits(), 1);
    assert_eq!(page2_mock.hits(), 1);
    assert_eq!(page3_mock.hits(), 1);
}
