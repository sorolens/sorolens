from http import HTTPStatus
from typing import Any
from urllib.parse import quote

import httpx

from ... import errors
from ...client import AuthenticatedClient, Client
from ...models.contract_spec import ContractSpec
from ...models.error import Error
from ...types import UNSET, Response, Unset


def _get_kwargs(
    id: str,
    *,
    metadata: bool | Unset = False,
) -> dict[str, Any]:

    params: dict[str, Any] = {}

    params["metadata"] = metadata

    params = {k: v for k, v in params.items() if v is not UNSET and v is not None}

    _kwargs: dict[str, Any] = {
        "method": "get",
        "url": "/api/v1/contracts/{id}/spec".format(
            id=quote(str(id), safe=""),
        ),
        "params": params,
    }

    return _kwargs


def _parse_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> ContractSpec | Error | None:
    if response.status_code == 200:
        response_200 = ContractSpec.from_dict(response.json())

        return response_200

    if response.status_code == 404:
        response_404 = Error.from_dict(response.json())

        return response_404

    if response.status_code == 500:
        response_500 = Error.from_dict(response.json())

        return response_500

    if client.raise_on_unexpected_status:
        raise errors.UnexpectedStatus(response.status_code, response.content)
    else:
        return None


def _build_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Response[ContractSpec | Error]:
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
    metadata: bool | Unset = False,
) -> Response[ContractSpec | Error]:
    """Get a contract's parsed SEP-48 interface spec

     The interface spec extracted from the contract's `contractspecv0` Wasm custom section: every
    callable function with its argument and return type tree. Returns 404 both for an untracked contract
    and for a tracked contract whose spec has not been parsed yet. With `metadata=true` the response
    carries `contract_id`, `wasm_hash` and `parsed_at` only, and omits `spec`.

    Args:
        id (str):
        metadata (bool | Unset):  Default: False.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[ContractSpec | Error]
    """

    kwargs = _get_kwargs(
        id=id,
        metadata=metadata,
    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)


def sync(
    id: str,
    *,
    client: AuthenticatedClient,
    metadata: bool | Unset = False,
) -> ContractSpec | Error | None:
    """Get a contract's parsed SEP-48 interface spec

     The interface spec extracted from the contract's `contractspecv0` Wasm custom section: every
    callable function with its argument and return type tree. Returns 404 both for an untracked contract
    and for a tracked contract whose spec has not been parsed yet. With `metadata=true` the response
    carries `contract_id`, `wasm_hash` and `parsed_at` only, and omits `spec`.

    Args:
        id (str):
        metadata (bool | Unset):  Default: False.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        ContractSpec | Error
    """

    return sync_detailed(
        id=id,
        client=client,
        metadata=metadata,
    ).parsed


async def asyncio_detailed(
    id: str,
    *,
    client: AuthenticatedClient,
    metadata: bool | Unset = False,
) -> Response[ContractSpec | Error]:
    """Get a contract's parsed SEP-48 interface spec

     The interface spec extracted from the contract's `contractspecv0` Wasm custom section: every
    callable function with its argument and return type tree. Returns 404 both for an untracked contract
    and for a tracked contract whose spec has not been parsed yet. With `metadata=true` the response
    carries `contract_id`, `wasm_hash` and `parsed_at` only, and omits `spec`.

    Args:
        id (str):
        metadata (bool | Unset):  Default: False.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[ContractSpec | Error]
    """

    kwargs = _get_kwargs(
        id=id,
        metadata=metadata,
    )

    response = await client.get_async_httpx_client().request(**kwargs)

    return _build_response(client=client, response=response)


async def asyncio(
    id: str,
    *,
    client: AuthenticatedClient,
    metadata: bool | Unset = False,
) -> ContractSpec | Error | None:
    """Get a contract's parsed SEP-48 interface spec

     The interface spec extracted from the contract's `contractspecv0` Wasm custom section: every
    callable function with its argument and return type tree. Returns 404 both for an untracked contract
    and for a tracked contract whose spec has not been parsed yet. With `metadata=true` the response
    carries `contract_id`, `wasm_hash` and `parsed_at` only, and omits `spec`.

    Args:
        id (str):
        metadata (bool | Unset):  Default: False.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        ContractSpec | Error
    """

    return (
        await asyncio_detailed(
            id=id,
            client=client,
            metadata=metadata,
        )
    ).parsed
