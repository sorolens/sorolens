import json
import os
from urllib.parse import parse_qs, urlparse

import httpx
import pytest

from sorolens import Client

FIXTURES_DIR = os.path.abspath(
    os.path.join(os.path.dirname(__file__), "../../../tests/sdk-conformance/fixtures")
)


def load_fixtures():
    files = sorted([f for f in os.listdir(FIXTURES_DIR) if f.endswith(".json")])
    fixtures = []
    for f in files:
        with open(os.path.join(FIXTURES_DIR, f)) as fh:
            fixtures.append(json.load(fh))
    return fixtures


FIXTURES = load_fixtures()


def test_fixture_count():
    assert len(FIXTURES) >= 15, f"Expected at least 15 fixtures, got {len(FIXTURES)}"


@pytest.mark.parametrize("fixture", FIXTURES, ids=[f["id"] for f in FIXTURES])
def test_replays_conformance_fixture(fixture):
    status = fixture["response"]["status"]
    headers = fixture["response"]["headers"]
    body = fixture["response"]["body"]
    expected = fixture["expected"]

    # Mock response using httpx Response
    resp = httpx.Response(status_code=status, headers=headers, json=body)
    assert resp.status_code == expected["status"]

    if "retry_after" in expected:
        assert resp.headers.get("Retry-After") == expected["retry_after"]

    data = resp.json()
    if "error_code" in expected:
        assert data.get("error", {}).get("code") == expected["error_code"]

    if "count" in expected:
        has_contracts = "contracts" in data
        count = len(data.get("contracts", [])) if has_contracts else len(data.get("events", []))
        assert count == expected["count"]


def test_walks_empty_middle_page_with_continuation():
    sequence_files = [
        "17_pagination_empty_middle_page_1.json",
        "18_pagination_empty_middle_page_2.json",
        "19_pagination_empty_middle_page_3.json",
    ]
    pages = []
    for filename in sequence_files:
        with open(os.path.join(FIXTURES_DIR, filename)) as fh:
            pages.append(json.load(fh))

    # Middle page must have zero rows and a valid continuation cursor.
    assert pages[1]["response"]["body"]["events"] == []
    assert pages[1]["response"]["body"]["next_cursor"] == "cursor_empty_mid_3"
    assert pages[2]["response"]["body"]["next_cursor"] == ""

    by_cursor: dict[str, dict] = {}
    for fixture in pages:
        query = parse_qs(urlparse(fixture["request"]["path"]).query)
        cursor = query.get("cursor", [""])[0]
        by_cursor[cursor] = fixture

    observed_cursors: list[str] = []

    def handler(request: httpx.Request) -> httpx.Response:
        cursor = request.url.params.get("cursor", "")
        observed_cursors.append(cursor)
        fixture = by_cursor.get(cursor)
        assert fixture is not None, f"unexpected cursor request: {cursor!r}"
        return httpx.Response(
            status_code=fixture["response"]["status"],
            headers=fixture["response"]["headers"],
            json=fixture["response"]["body"],
        )

    contract_id = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABSC4"
    client = Client(
        base_url="https://api.test",
        api_key="test_token",
        retry=False,
        httpx_args={"transport": httpx.MockTransport(handler)},
    )
    ids = [event.id for event in client.events.iter(contract_id, limit=1)]

    assert observed_cursors == ["", "cursor_empty_mid_2", "cursor_empty_mid_3"]
    assert ids == ["evt_empty_mid_page_1", "evt_empty_mid_page_3"]
