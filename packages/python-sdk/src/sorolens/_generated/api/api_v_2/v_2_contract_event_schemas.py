from http import HTTPStatus
from typing import Any, cast
from urllib.parse import quote

import httpx

from ...client import AuthenticatedClient, Client
from ...types import Response, UNSET
from ... import errors

from ...models.contract_event_schemas_response import ContractEventSchemasResponse
from ...models.error import Error
from ...types import UNSET, Unset
from typing import cast



def _get_kwargs(
    id: str,
    *,
    topic: str | Unset = UNSET,

) -> dict[str, Any]:
    

    

    params: dict[str, Any] = {}

    params["topic"] = topic


    params = {k: v for k, v in params.items() if v is not UNSET and v is not None}


    _kwargs: dict[str, Any] = {
        "method": "get",
        "url": "/api/v2/contracts/{id}/event-schemas".format(id=quote(str(id), safe=""),),
        "params": params,
    }


    return _kwargs



def _parse_response(*, client: AuthenticatedClient | Client, response: httpx.Response) -> ContractEventSchemasResponse | Error | None:
    if response.status_code == 200:
        response_200 = ContractEventSchemasResponse.from_dict(response.json())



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


def _build_response(*, client: AuthenticatedClient | Client, response: httpx.Response) -> Response[ContractEventSchemasResponse | Error]:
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
    topic: str | Unset = UNSET,

) -> Response[ContractEventSchemasResponse | Error]:
    """ Inferred and declared event schemas for a contract (v2)

     Returns inferred event schemas observed from indexed events emitted by the contract, complemented by
    any declared SEP-48 interface specs. Pass `topic` to filter by an exact decoded topic name.

    Args:
        id (str):
        topic (str | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[ContractEventSchemasResponse | Error]
     """


    kwargs = _get_kwargs(
        id=id,
topic=topic,

    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)

def sync(
    id: str,
    *,
    client: AuthenticatedClient,
    topic: str | Unset = UNSET,

) -> ContractEventSchemasResponse | Error | None:
    """ Inferred and declared event schemas for a contract (v2)

     Returns inferred event schemas observed from indexed events emitted by the contract, complemented by
    any declared SEP-48 interface specs. Pass `topic` to filter by an exact decoded topic name.

    Args:
        id (str):
        topic (str | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        ContractEventSchemasResponse | Error
     """


    return sync_detailed(
        id=id,
client=client,
topic=topic,

    ).parsed

async def asyncio_detailed(
    id: str,
    *,
    client: AuthenticatedClient,
    topic: str | Unset = UNSET,

) -> Response[ContractEventSchemasResponse | Error]:
    """ Inferred and declared event schemas for a contract (v2)

     Returns inferred event schemas observed from indexed events emitted by the contract, complemented by
    any declared SEP-48 interface specs. Pass `topic` to filter by an exact decoded topic name.

    Args:
        id (str):
        topic (str | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[ContractEventSchemasResponse | Error]
     """


    kwargs = _get_kwargs(
        id=id,
topic=topic,

    )

    response = await client.get_async_httpx_client().request(
        **kwargs
    )

    return _build_response(client=client, response=response)

async def asyncio(
    id: str,
    *,
    client: AuthenticatedClient,
    topic: str | Unset = UNSET,

) -> ContractEventSchemasResponse | Error | None:
    """ Inferred and declared event schemas for a contract (v2)

     Returns inferred event schemas observed from indexed events emitted by the contract, complemented by
    any declared SEP-48 interface specs. Pass `topic` to filter by an exact decoded topic name.

    Args:
        id (str):
        topic (str | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        ContractEventSchemasResponse | Error
     """


    return (await asyncio_detailed(
        id=id,
client=client,
topic=topic,

    )).parsed
