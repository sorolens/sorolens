"""Auto-pagination over contract storage entries in sync and async modes (issue #1049)."""

from __future__ import annotations

import httpx
import pytest

from conftest import BASE_URL, CONTRACT_ID
from sorolens import AsyncClient, Client, PaginationError, SorolensError

TWO_PAGE_STORAGE_FIXTURE: list[dict[str, object]] = [
    {
        "storage": [
            {
                "contract_id": CONTRACT_ID,
                "network": "testnet",
                "key_xdr": "key-0-0",
                "value_xdr": "val-0-0",
                "durability": "persistent",
                "live_until_ledger": 150_000,
                "last_modified_ledger": 120_001,
                "status": "live",
                "last_seen_at": "2026-12-01T00:00:00Z",
            },
            {
                "contract_id": CONTRACT_ID,
                "network": "testnet",
                "key_xdr": "key-0-1",
                "value_xdr": "val-0-1",
                "durability": "persistent",
                "live_until_ledger": 150_100,
                "last_modified_ledger": 120_002,
                "status": "live",
                "last_seen_at": "2026-12-01T00:01:00Z",
            },
        ],
        "next_cursor": "cursor-page-2",
    },
    {
        "storage": [
            {
                "contract_id": CONTRACT_ID,
                "network": "testnet",
                "key_xdr": "key-1-0",
                "value_xdr": "val-1-0",
                "durability": "persistent",
                "live_until_ledger": 150_200,
                "last_modified_ledger": 120_003,
                "status": "live",
                "last_seen_at": "2026-12-01T00:02:00Z",
            },
            {
                "contract_id": CONTRACT_ID,
                "network": "testnet",
                "key_xdr": "key-1-1",
                "value_xdr": "val-1-1",
                "durability": "persistent",
                "live_until_ledger": 150_300,
                "last_modified_ledger": 120_004,
                "status": "live",
                "last_seen_at": "2026-12-01T00:03:00Z",
            },
        ],
        "next_cursor": "",
    },
]

EXPECTED_KEYS = ["key-0-0", "key-0-1", "key-1-0", "key-1-1"]


class StoragePagedApi:
    """Deterministic two-page storage API served via ``httpx.MockTransport``."""

    def __init__(
        self,
        *,
        repeat_cursor: bool = False,
        fail_on_second_page: bool = False,
    ) -> None:
        self.repeat_cursor = repeat_cursor
        self.fail_on_second_page = fail_on_second_page
        self.requests: list[httpx.Request] = []

    def __call__(self, request: httpx.Request) -> httpx.Response:
        assert request.method == "GET"
        assert request.url.path == f"/api/v1/contracts/{CONTRACT_ID}/storage"
        self.requests.append(request)

        cursor = request.url.params.get("cursor")
        if cursor is None:
            return httpx.Response(200, json=TWO_PAGE_STORAGE_FIXTURE[0])

        assert cursor == "cursor-page-2"
        if self.fail_on_second_page:
            return httpx.Response(
                500, json={"error": {"code": "INTERNAL", "message": "storage page failed"}}
            )

        page_two = dict(TWO_PAGE_STORAGE_FIXTURE[1])
        if self.repeat_cursor:
            page_two["next_cursor"] = "cursor-page-2"
        return httpx.Response(200, json=page_two)

    def cursors(self) -> list[str | None]:
        return [request.url.params.get("cursor") for request in self.requests]


def make_sync(api: StoragePagedApi) -> Client:
    return Client(
        base_url=BASE_URL, retry=False, httpx_args={"transport": httpx.MockTransport(api)}
    )


def make_async(api: StoragePagedApi) -> AsyncClient:
    return AsyncClient(
        base_url=BASE_URL, retry=False, httpx_args={"transport": httpx.MockTransport(api)}
    )


async def test_two_page_fixture_yields_identical_keys_and_preserves_filters_in_both_clients():
    filters = {
        "durability": "persistent",
        "network": "testnet",
        "status": "live",
        "limit": 2,
    }

    sync_api = StoragePagedApi()
    with make_sync(sync_api) as client:
        sync_keys = [entry.key_xdr for entry in client.storage.iter(CONTRACT_ID, **filters)]

    async_api = StoragePagedApi()
    async with make_async(async_api) as client:
        async_keys = [entry.key_xdr async for entry in client.storage.iter(CONTRACT_ID, **filters)]

    assert sync_keys == EXPECTED_KEYS
    assert async_keys == sync_keys

    for api in (sync_api, async_api):
        assert api.cursors() == [None, "cursor-page-2"]
        for request in api.requests:
            assert request.url.params.get("durability") == "persistent"
            assert request.url.params.get("network") == "testnet"
            assert request.url.params.get("status") == "live"
            assert request.url.params.get("limit") == "2"


def test_sync_storage_iter_early_exit_avoids_fetching_second_page():
    api = StoragePagedApi()
    with make_sync(api) as client:
        iterator = client.storage.iter(CONTRACT_ID, limit=2)
        assert api.requests == []
        assert next(iterator).key_xdr == "key-0-0"
        assert next(iterator).key_xdr == "key-0-1"
        assert len(api.requests) == 1
        iterator.close()
    assert api.cursors() == [None]


async def test_async_storage_iter_early_exit_avoids_fetching_second_page():
    api = StoragePagedApi()
    async with make_async(api) as client:
        iterator = client.storage.iter(CONTRACT_ID, limit=2)
        assert api.requests == []
        assert (await anext(iterator)).key_xdr == "key-0-0"
        assert (await anext(iterator)).key_xdr == "key-0-1"
        assert len(api.requests) == 1
        await iterator.aclose()
    assert api.cursors() == [None]


def test_sync_storage_iter_repeated_cursor_raises_pagination_error():
    api = StoragePagedApi(repeat_cursor=True)
    received: list[str] = []
    with make_sync(api) as client:
        with pytest.raises(PaginationError):
            for entry in client.storage.iter(CONTRACT_ID):
                received.append(entry.key_xdr)
    assert received == EXPECTED_KEYS
    assert api.cursors() == [None, "cursor-page-2"]


async def test_async_storage_iter_repeated_cursor_raises_pagination_error():
    api = StoragePagedApi(repeat_cursor=True)
    received: list[str] = []
    async with make_async(api) as client:
        with pytest.raises(PaginationError):
            async for entry in client.storage.iter(CONTRACT_ID):
                received.append(entry.key_xdr)
    assert received == EXPECTED_KEYS
    assert api.cursors() == [None, "cursor-page-2"]


async def test_storage_iter_clamps_and_validates_limit_in_both_clients():
    sync_api = StoragePagedApi()
    with make_sync(sync_api) as client:
        list(client.storage.iter(CONTRACT_ID, limit=10_000))
        with pytest.raises(ValueError):
            next(client.storage.iter(CONTRACT_ID, limit=0))
    assert [req.url.params.get("limit") for req in sync_api.requests] == ["200", "200"]

    async_api = StoragePagedApi()
    async with make_async(async_api) as client:
        _ = [entry async for entry in client.storage.iter(CONTRACT_ID, limit=10_000)]
        with pytest.raises(ValueError):
            await anext(client.storage.iter(CONTRACT_ID, limit=0))
    assert [req.url.params.get("limit") for req in async_api.requests] == ["200", "200"]


async def test_storage_iter_propagates_mid_stream_error_after_yielding_first_page():
    sync_api = StoragePagedApi(fail_on_second_page=True)
    sync_keys: list[str] = []
    with make_sync(sync_api) as client:
        with pytest.raises(SorolensError):
            for entry in client.storage.iter(CONTRACT_ID):
                sync_keys.append(entry.key_xdr)
    assert sync_keys == EXPECTED_KEYS[:2]
    assert sync_api.cursors() == [None, "cursor-page-2"]

    async_api = StoragePagedApi(fail_on_second_page=True)
    async_keys: list[str] = []
    async with make_async(async_api) as client:
        with pytest.raises(SorolensError):
            async for entry in client.storage.iter(CONTRACT_ID):
                async_keys.append(entry.key_xdr)
    assert async_keys == EXPECTED_KEYS[:2]
    assert async_api.cursors() == [None, "cursor-page-2"]
