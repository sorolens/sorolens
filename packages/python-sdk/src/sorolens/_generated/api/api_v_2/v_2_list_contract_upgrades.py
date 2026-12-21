from http import HTTPStatus
from typing import Any
from urllib.parse import quote

import httpx

from ... import errors
from ...client import AuthenticatedClient, Client
from ...models.error import Error
from ...models.v2_upgrade_list import V2UpgradeList
from ...types import UNSET, Response, Unset


def _get_kwargs(
    id: str,
    *,
    limit: int | Unset = UNSET,
    wasm_hash: str | Unset = UNSET,
) -> dict[str, Any]:

    params: dict[str, Any] = {}

    params["limit"] = limit

    params["wasm_hash"] = wasm_hash

    params = {k: v for k, v in params.items() if v is not UNSET and v is not None}

    _kwargs: dict[str, Any] = {
        "method": "get",
        "url": "/api/v2/contracts/{id}/upgrades".format(
            id=quote(str(id), safe=""),
        ),
        "params": params,
    }

    return _kwargs


def _parse_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Error | V2UpgradeList | None:
    if response.status_code == 200:
        response_200 = V2UpgradeList.from_dict(response.json())

        return response_200

    if response.status_code == 404:
        response_404 = Error.from_dict(response.json())

        return response_404

    if response.status_code == 422:
        response_422 = Error.from_dict(response.json())

        return response_422

    if response.status_code == 429:
        response_429 = Error.from_dict(response.json())

        return response_429

    if response.status_code == 500:
        response_500 = Error.from_dict(response.json())

        return response_500

    if client.raise_on_unexpected_status:
        raise errors.UnexpectedStatus(response.status_code, response.content)
    else:
        return None


def _build_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Response[Error | V2UpgradeList]:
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
    limit: int | Unset = UNSET,
    wasm_hash: str | Unset = UNSET,
) -> Response[Error | V2UpgradeList]:
    """Wasm-hash upgrade history

    Args:
        id (str):
        limit (int | Unset):
        wasm_hash (str | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | V2UpgradeList]
    """

    kwargs = _get_kwargs(
        id=id,
        limit=limit,
        wasm_hash=wasm_hash,
    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)


def sync(
    id: str,
    *,
    client: AuthenticatedClient,
    limit: int | Unset = UNSET,
    wasm_hash: str | Unset = UNSET,
) -> Error | V2UpgradeList | None:
    """Wasm-hash upgrade history

    Args:
        id (str):
        limit (int | Unset):
        wasm_hash (str | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | V2UpgradeList
    """

    return sync_detailed(
        id=id,
        client=client,
        limit=limit,
        wasm_hash=wasm_hash,
    ).parsed


async def asyncio_detailed(
    id: str,
    *,
    client: AuthenticatedClient,
    limit: int | Unset = UNSET,
    wasm_hash: str | Unset = UNSET,
) -> Response[Error | V2UpgradeList]:
    """Wasm-hash upgrade history

    Args:
        id (str):
        limit (int | Unset):
        wasm_hash (str | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | V2UpgradeList]
    """

    kwargs = _get_kwargs(
        id=id,
        limit=limit,
        wasm_hash=wasm_hash,
    )

    response = await client.get_async_httpx_client().request(**kwargs)

    return _build_response(client=client, response=response)


async def asyncio(
    id: str,
    *,
    client: AuthenticatedClient,
    limit: int | Unset = UNSET,
    wasm_hash: str | Unset = UNSET,
) -> Error | V2UpgradeList | None:
    """Wasm-hash upgrade history

    Args:
        id (str):
        limit (int | Unset):
        wasm_hash (str | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | V2UpgradeList
    """

    return (
        await asyncio_detailed(
            id=id,
            client=client,
            limit=limit,
            wasm_hash=wasm_hash,
        )
    ).parsed
