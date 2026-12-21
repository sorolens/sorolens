from http import HTTPStatus
from typing import Any
from urllib.parse import quote

import httpx

from ... import errors
from ...client import AuthenticatedClient, Client
from ...models.error import Error
from ...models.v2_contract_graph_direction import V2ContractGraphDirection
from ...models.v2_contract_graph_response_200 import V2ContractGraphResponse200
from ...types import UNSET, Response, Unset


def _get_kwargs(
    id: str,
    *,
    direction: V2ContractGraphDirection | Unset = V2ContractGraphDirection.BOTH,
) -> dict[str, Any]:

    params: dict[str, Any] = {}

    json_direction: str | Unset = UNSET
    if not isinstance(direction, Unset):
        json_direction = direction.value

    params["direction"] = json_direction

    params = {k: v for k, v in params.items() if v is not UNSET and v is not None}

    _kwargs: dict[str, Any] = {
        "method": "get",
        "url": "/api/v2/contracts/{id}/graph".format(
            id=quote(str(id), safe=""),
        ),
        "params": params,
    }

    return _kwargs


def _parse_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Error | V2ContractGraphResponse200 | None:
    if response.status_code == 200:
        response_200 = V2ContractGraphResponse200.from_dict(response.json())

        return response_200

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
) -> Response[Error | V2ContractGraphResponse200]:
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
    direction: V2ContractGraphDirection | Unset = V2ContractGraphDirection.BOTH,
) -> Response[Error | V2ContractGraphResponse200]:
    """Contract dependency graph (v1 shape)

    Args:
        id (str):
        direction (V2ContractGraphDirection | Unset):  Default: V2ContractGraphDirection.BOTH.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | V2ContractGraphResponse200]
    """

    kwargs = _get_kwargs(
        id=id,
        direction=direction,
    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)


def sync(
    id: str,
    *,
    client: AuthenticatedClient,
    direction: V2ContractGraphDirection | Unset = V2ContractGraphDirection.BOTH,
) -> Error | V2ContractGraphResponse200 | None:
    """Contract dependency graph (v1 shape)

    Args:
        id (str):
        direction (V2ContractGraphDirection | Unset):  Default: V2ContractGraphDirection.BOTH.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | V2ContractGraphResponse200
    """

    return sync_detailed(
        id=id,
        client=client,
        direction=direction,
    ).parsed


async def asyncio_detailed(
    id: str,
    *,
    client: AuthenticatedClient,
    direction: V2ContractGraphDirection | Unset = V2ContractGraphDirection.BOTH,
) -> Response[Error | V2ContractGraphResponse200]:
    """Contract dependency graph (v1 shape)

    Args:
        id (str):
        direction (V2ContractGraphDirection | Unset):  Default: V2ContractGraphDirection.BOTH.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | V2ContractGraphResponse200]
    """

    kwargs = _get_kwargs(
        id=id,
        direction=direction,
    )

    response = await client.get_async_httpx_client().request(**kwargs)

    return _build_response(client=client, response=response)


async def asyncio(
    id: str,
    *,
    client: AuthenticatedClient,
    direction: V2ContractGraphDirection | Unset = V2ContractGraphDirection.BOTH,
) -> Error | V2ContractGraphResponse200 | None:
    """Contract dependency graph (v1 shape)

    Args:
        id (str):
        direction (V2ContractGraphDirection | Unset):  Default: V2ContractGraphDirection.BOTH.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | V2ContractGraphResponse200
    """

    return (
        await asyncio_detailed(
            id=id,
            client=client,
            direction=direction,
        )
    ).parsed
