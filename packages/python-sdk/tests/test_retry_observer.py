from __future__ import annotations

import httpx
import pytest

from sorolens.retry import RetryEvent, RetryPolicy, RetryTransport


def test_retry_observer_sync_429_then_success() -> None:
    calls = 0

    def handler(_request: httpx.Request) -> httpx.Response:
        nonlocal calls
        calls += 1
        if calls == 1:
            return httpx.Response(429, headers={"Retry-After": "0"})
        return httpx.Response(200, json={"ok": True})

    events: list[RetryEvent] = []
    transport = RetryTransport(
        httpx.MockTransport(handler),
        policy=RetryPolicy(max_retries=2, backoff_factor=0.0),
        sleep=lambda _d: None,
        on_retry=events.append,
    )
    with httpx.Client(transport=transport) as client:
        resp = client.get("https://example.test/ping")

    assert resp.status_code == 200
    assert len(events) == 1
    assert events[0] == RetryEvent(attempt=1, status_code=429, delay=0.0)


@pytest.mark.asyncio
async def test_retry_observer_async_429_then_success() -> None:
    calls = 0

    def handler(_request: httpx.Request) -> httpx.Response:
        nonlocal calls
        calls += 1
        if calls == 1:
            return httpx.Response(429, headers={"Retry-After": "0"})
        return httpx.Response(200, json={"ok": True})

    events: list[RetryEvent] = []
    transport = RetryTransport(
        httpx.MockTransport(handler),
        policy=RetryPolicy(max_retries=2, backoff_factor=0.0),
        on_retry=events.append,
    )
    async with httpx.AsyncClient(transport=transport) as client:
        resp = await client.get("https://example.test/ping")

    assert resp.status_code == 200
    assert len(events) == 1
    assert events[0] == RetryEvent(attempt=1, status_code=429, delay=0.0)


def test_retry_observer_permanent_failure_and_disabled_policy_emit_none() -> None:
    events: list[RetryEvent] = []
    perm_transport = RetryTransport(
        httpx.MockTransport(lambda _r: httpx.Response(404)),
        policy=RetryPolicy(max_retries=2, backoff_factor=0.0),
        sleep=lambda _d: None,
        on_retry=events.append,
    )
    with httpx.Client(transport=perm_transport) as client:
        resp = client.get("https://example.test/missing")
    assert resp.status_code == 404
    assert events == []

    disabled_transport = RetryTransport(
        httpx.MockTransport(lambda _r: httpx.Response(429)),
        policy=RetryPolicy(max_retries=0, backoff_factor=0.0),
        sleep=lambda _d: None,
        on_retry=events.append,
    )
    with httpx.Client(transport=disabled_transport) as client:
        resp = client.get("https://example.test/rate-limited")
    assert resp.status_code == 429
    assert events == []
