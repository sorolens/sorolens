"""Structured field details on ValidationError (#1062).

Run with: ``python -m pytest tests/test_validation_details.py``
"""

from __future__ import annotations

import dataclasses
import json

import httpx
import pytest

from conftest import load, make_async_client, make_sync_client
from sorolens import ValidationDetail, exceptions

DETAILED = json.dumps(load("error_validation_details.json")).encode()
EXPECTED = (
    ValidationDetail(field="limit", message="must be between 1 and 200", code="out_of_range"),
    ValidationDetail(field="cursor", message="is not a valid cursor"),
    ValidationDetail(field="network", message="must be one of mainnet, testnet", code="enum"),
)


def raised(content: bytes, parsed: object = None) -> exceptions.ValidationError:
    with pytest.raises(exceptions.ValidationError) as exc_info:
        exceptions.raise_for_response(422, parsed, content)
    return exc_info.value


def test_field_details_keep_response_order():
    error = raised(DETAILED)
    assert error.details == EXPECTED
    assert [detail.field for detail in error.details] == ["limit", "cursor", "network"]


def test_details_are_read_only():
    error = raised(DETAILED)
    assert isinstance(error.details, tuple)
    with pytest.raises(AttributeError):
        error.details = ()  # type: ignore[misc]
    with pytest.raises(dataclasses.FrozenInstanceError):
        error.details[0].field = "other"  # type: ignore[misc]


@pytest.mark.parametrize(
    "content",
    [
        b"",
        b"upstream proxy said no",
        b"\xff\xfe not utf-8",
        b"null",
        b"[1, 2]",
        b'{"error": "invalid month"}',
        b'{"error": {"code": "INVALID_INPUT", "message": "invalid month"}}',
        b'{"error": {"code": "INVALID_INPUT", "message": "bad", "details": "limit"}}',
        b'{"error": {"code": "INVALID_INPUT", "message": "bad", "details": null}}',
    ],
    ids=[
        "absent",
        "plain-text",
        "undecodable",
        "json-null",
        "json-list",
        "legacy-string-error",
        "no-details",
        "details-not-a-list",
        "details-null",
    ],
)
def test_unstructured_bodies_give_empty_details(content):
    error = raised(content)
    assert error.details == ()
    assert error.status_code == 422


def test_malformed_entries_are_skipped_in_order():
    body = {
        "error": {
            "code": "INVALID_INPUT",
            "message": "bad",
            "details": [
                {"field": "from", "message": "must be RFC 3339"},
                "limit",
                {"field": 3, "message": "not a string field"},
                {"field": "to"},
                {"field": "to", "message": "must be after from", "code": 7},
            ],
        }
    }
    error = raised(json.dumps(body).encode())
    assert error.details == (
        ValidationDetail(field="from", message="must be RFC 3339"),
        ValidationDetail(field="to", message="must be after from"),
    )


def test_constructed_directly_without_details():
    error = exceptions.ValidationError("bad input", status_code=422)
    assert error.details == ()
    assert error.message == "bad input"


def details_handler(request: httpx.Request) -> httpx.Response:
    return httpx.Response(422, json=load("error_validation_details.json"))


def test_sync_client_exposes_details():
    with make_sync_client(httpx.MockTransport(details_handler)) as client:
        with pytest.raises(exceptions.ValidationError) as exc_info:
            client.contracts.list(limit=0)
    assert exc_info.value.details == EXPECTED
    assert str(exc_info.value) == "invalid query parameters"


async def test_async_client_exposes_details():
    async with make_async_client(httpx.MockTransport(details_handler)) as client:
        with pytest.raises(exceptions.ValidationError) as exc_info:
            await client.contracts.list(limit=0)
    assert exc_info.value.details == EXPECTED
