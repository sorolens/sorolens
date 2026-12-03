from http import HTTPStatus
from typing import Any
from urllib.parse import quote

import httpx

from ... import errors
from ...client import AuthenticatedClient, Client
from ...models.error import Error
from ...models.get_contract_storage_diff_durability import (
    GetContractStorageDiffDurability,
)
from ...models.scope_error import ScopeError
from ...models.storage_diff import StorageDiff
from ...types import UNSET, Response, Unset


def _get_kwargs(
    id: str,
    *,
    from_: int,
    to: int,
    prefix: str | Unset = UNSET,
    durability: GetContractStorageDiffDurability | Unset = UNSET,
) -> dict[str, Any]:

    params: dict[str, Any] = {}

    params["from"] = from_

    params["to"] = to

    params["prefix"] = prefix

    json_durability: str | Unset = UNSET
    if not isinstance(durability, Unset):
        json_durability = durability.value

    params["durability"] = json_durability

    params = {k: v for k, v in params.items() if v is not UNSET and v is not None}

    _kwargs: dict[str, Any] = {
        "method": "get",
        "url": "/api/v1/contracts/{id}/storage/diff".format(
            id=quote(str(id), safe=""),
        ),
        "params": params,
    }

    return _kwargs


def _parse_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Error | ScopeError | StorageDiff | None:
    if response.status_code == 200:
        response_200 = StorageDiff.from_dict(response.json())

        return response_200

    if response.status_code == 401:
        response_401 = Error.from_dict(response.json())

        return response_401

    if response.status_code == 403:
        response_403 = ScopeError.from_dict(response.json())

        return response_403

    if response.status_code == 404:
        response_404 = Error.from_dict(response.json())

        return response_404

    if response.status_code == 422:
        response_422 = Error.from_dict(response.json())

        return response_422

    if response.status_code == 500:
        response_500 = Error.from_dict(response.json())

        return response_500

    if client.raise_on_unexpected_status:
        raise errors.UnexpectedStatus(response.status_code, response.content)
    else:
        return None


def _build_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Response[Error | ScopeError | StorageDiff]:
    return Response(
        status_code=HTTPStatus(response.status_code),
        content=response.content,
        headers=response.headers,
        parsed=_parse_response(client=client, response=response),
    )


def sync_detailed(
    id: str,
    *,
    client: AuthenticatedClient,
    from_: int,
    to: int,
    prefix: str | Unset = UNSET,
    durability: GetContractStorageDiffDurability | Unset = UNSET,
) -> Response[Error | ScopeError | StorageDiff]:
    """Storage entry diff between two ledgers

     Compares the storage snapshot live at `from` with the one live at `to`
    (issue #783). Entries are grouped as created, changed (value or TTL),
    removed, or expired (TTL ran out inside the range). Diffs larger than
    5000 rows are cut and flagged with `truncated: true`.

    Args:
        id (str):
        from_ (int):
        to (int):
        prefix (str | Unset):
        durability (GetContractStorageDiffDurability | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | ScopeError | StorageDiff]
    """

    kwargs = _get_kwargs(
        id=id,
        from_=from_,
        to=to,
        prefix=prefix,
        durability=durability,
    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)


def sync(
    id: str,
    *,
    client: AuthenticatedClient,
    from_: int,
    to: int,
    prefix: str | Unset = UNSET,
    durability: GetContractStorageDiffDurability | Unset = UNSET,
) -> Error | ScopeError | StorageDiff | None:
    """Storage entry diff between two ledgers

     Compares the storage snapshot live at `from` with the one live at `to`
    (issue #783). Entries are grouped as created, changed (value or TTL),
    removed, or expired (TTL ran out inside the range). Diffs larger than
    5000 rows are cut and flagged with `truncated: true`.

    Args:
        id (str):
        from_ (int):
        to (int):
        prefix (str | Unset):
        durability (GetContractStorageDiffDurability | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | ScopeError | StorageDiff
    """

    return sync_detailed(
        id=id,
        client=client,
        from_=from_,
        to=to,
        prefix=prefix,
        durability=durability,
    ).parsed


async def asyncio_detailed(
    id: str,
    *,
    client: AuthenticatedClient,
    from_: int,
    to: int,
    prefix: str | Unset = UNSET,
    durability: GetContractStorageDiffDurability | Unset = UNSET,
) -> Response[Error | ScopeError | StorageDiff]:
    """Storage entry diff between two ledgers

     Compares the storage snapshot live at `from` with the one live at `to`
    (issue #783). Entries are grouped as created, changed (value or TTL),
    removed, or expired (TTL ran out inside the range). Diffs larger than
    5000 rows are cut and flagged with `truncated: true`.

    Args:
        id (str):
        from_ (int):
        to (int):
        prefix (str | Unset):
        durability (GetContractStorageDiffDurability | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | ScopeError | StorageDiff]
    """

    kwargs = _get_kwargs(
        id=id,
        from_=from_,
        to=to,
        prefix=prefix,
        durability=durability,
    )

    response = await client.get_async_httpx_client().request(**kwargs)

    return _build_response(client=client, response=response)


async def asyncio(
    id: str,
    *,
    client: AuthenticatedClient,
    from_: int,
    to: int,
    prefix: str | Unset = UNSET,
    durability: GetContractStorageDiffDurability | Unset = UNSET,
) -> Error | ScopeError | StorageDiff | None:
    """Storage entry diff between two ledgers

     Compares the storage snapshot live at `from` with the one live at `to`
    (issue #783). Entries are grouped as created, changed (value or TTL),
    removed, or expired (TTL ran out inside the range). Diffs larger than
    5000 rows are cut and flagged with `truncated: true`.

    Args:
        id (str):
        from_ (int):
        to (int):
        prefix (str | Unset):
        durability (GetContractStorageDiffDurability | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | ScopeError | StorageDiff
    """

    return (
        await asyncio_detailed(
            id=id,
            client=client,
            from_=from_,
            to=to,
            prefix=prefix,
            durability=durability,
        )
    ).parsed
