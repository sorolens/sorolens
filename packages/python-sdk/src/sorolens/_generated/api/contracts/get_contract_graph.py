from http import HTTPStatus
from typing import Any
from urllib.parse import quote

import httpx

from ... import errors
from ...client import AuthenticatedClient, Client
from ...models.contract_graph import ContractGraph
from ...models.error import Error
from ...models.get_contract_graph_direction import GetContractGraphDirection
from ...types import UNSET, Response, Unset


def _get_kwargs(
    id: str,
    *,
    direction: GetContractGraphDirection | Unset = GetContractGraphDirection.BOTH,
) -> dict[str, Any]:

    params: dict[str, Any] = {}

    json_direction: str | Unset = UNSET
    if not isinstance(direction, Unset):
        json_direction = direction.value

    params["direction"] = json_direction

    params = {k: v for k, v in params.items() if v is not UNSET and v is not None}

    _kwargs: dict[str, Any] = {
        "method": "get",
        "url": "/api/v1/contracts/{id}/graph".format(
            id=quote(str(id), safe=""),
        ),
        "params": params,
    }

    return _kwargs


def _parse_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> ContractGraph | Error | None:
    if response.status_code == 200:
        response_200 = ContractGraph.from_dict(response.json())

        return response_200

    if response.status_code == 400:
        response_400 = Error.from_dict(response.json())

        return response_400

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
) -> Response[ContractGraph | Error]:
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
    direction: GetContractGraphDirection | Unset = GetContractGraphDirection.BOTH,
) -> Response[ContractGraph | Error]:
    """Get the contract's cross-contract call graph

     Nodes and edges derived from the contract's most recent invocations (up to 1000).

    Args:
        id (str):
        direction (GetContractGraphDirection | Unset):  Default: GetContractGraphDirection.BOTH.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[ContractGraph | Error]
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
    direction: GetContractGraphDirection | Unset = GetContractGraphDirection.BOTH,
) -> ContractGraph | Error | None:
    """Get the contract's cross-contract call graph

     Nodes and edges derived from the contract's most recent invocations (up to 1000).

    Args:
        id (str):
        direction (GetContractGraphDirection | Unset):  Default: GetContractGraphDirection.BOTH.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        ContractGraph | Error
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
    direction: GetContractGraphDirection | Unset = GetContractGraphDirection.BOTH,
) -> Response[ContractGraph | Error]:
    """Get the contract's cross-contract call graph

     Nodes and edges derived from the contract's most recent invocations (up to 1000).

    Args:
        id (str):
        direction (GetContractGraphDirection | Unset):  Default: GetContractGraphDirection.BOTH.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[ContractGraph | Error]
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
    direction: GetContractGraphDirection | Unset = GetContractGraphDirection.BOTH,
) -> ContractGraph | Error | None:
    """Get the contract's cross-contract call graph

     Nodes and edges derived from the contract's most recent invocations (up to 1000).

    Args:
        id (str):
        direction (GetContractGraphDirection | Unset):  Default: GetContractGraphDirection.BOTH.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        ContractGraph | Error
    """

    return (
        await asyncio_detailed(
            id=id,
            client=client,
            direction=direction,
        )
    ).parsed
