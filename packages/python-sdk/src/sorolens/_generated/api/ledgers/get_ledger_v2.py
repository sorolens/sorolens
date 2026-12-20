from http import HTTPStatus
from typing import Any, cast
from urllib.parse import quote

import httpx

from ...client import AuthenticatedClient, Client
from ...types import Response, UNSET
from ... import errors

from ...models.error import Error
from ...models.get_ledger_v2_network import GetLedgerV2Network
from ...models.get_ledger_v2_response_200 import GetLedgerV2Response200
from ...types import UNSET, Unset
from typing import cast



def _get_kwargs(
    sequence: int,
    *,
    network: GetLedgerV2Network | Unset = UNSET,

) -> dict[str, Any]:
    

    

    params: dict[str, Any] = {}

    json_network: str | Unset = UNSET
    if not isinstance(network, Unset):
        json_network = network.value

    params["network"] = json_network


    params = {k: v for k, v in params.items() if v is not UNSET and v is not None}


    _kwargs: dict[str, Any] = {
        "method": "get",
        "url": "/api/v2/ledgers/{sequence}".format(sequence=quote(str(sequence), safe=""),),
        "params": params,
    }


    return _kwargs



def _parse_response(*, client: AuthenticatedClient | Client, response: httpx.Response) -> Error | GetLedgerV2Response200 | None:
    if response.status_code == 200:
        response_200 = GetLedgerV2Response200.from_dict(response.json())



        return response_200

    if response.status_code == 400:
        response_400 = Error.from_dict(response.json())



        return response_400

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


def _build_response(*, client: AuthenticatedClient | Client, response: httpx.Response) -> Response[Error | GetLedgerV2Response200]:
    return Response(
        status_code=HTTPStatus(response.status_code),
        content=response.content,
        headers=response.headers,
        parsed=_parse_response(client=client, response=response),
    )


def sync_detailed(
    sequence: int,
    *,
    client: AuthenticatedClient,
    network: GetLedgerV2Network | Unset = UNSET,

) -> Response[Error | GetLedgerV2Response200]:
    """ Get ledger summary (v2)

     v2 passthrough — identical shape to v1.

    Args:
        sequence (int):
        network (GetLedgerV2Network | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | GetLedgerV2Response200]
     """


    kwargs = _get_kwargs(
        sequence=sequence,
network=network,

    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)

def sync(
    sequence: int,
    *,
    client: AuthenticatedClient,
    network: GetLedgerV2Network | Unset = UNSET,

) -> Error | GetLedgerV2Response200 | None:
    """ Get ledger summary (v2)

     v2 passthrough — identical shape to v1.

    Args:
        sequence (int):
        network (GetLedgerV2Network | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | GetLedgerV2Response200
     """


    return sync_detailed(
        sequence=sequence,
client=client,
network=network,

    ).parsed

async def asyncio_detailed(
    sequence: int,
    *,
    client: AuthenticatedClient,
    network: GetLedgerV2Network | Unset = UNSET,

) -> Response[Error | GetLedgerV2Response200]:
    """ Get ledger summary (v2)

     v2 passthrough — identical shape to v1.

    Args:
        sequence (int):
        network (GetLedgerV2Network | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | GetLedgerV2Response200]
     """


    kwargs = _get_kwargs(
        sequence=sequence,
network=network,

    )

    response = await client.get_async_httpx_client().request(
        **kwargs
    )

    return _build_response(client=client, response=response)

async def asyncio(
    sequence: int,
    *,
    client: AuthenticatedClient,
    network: GetLedgerV2Network | Unset = UNSET,

) -> Error | GetLedgerV2Response200 | None:
    """ Get ledger summary (v2)

     v2 passthrough — identical shape to v1.

    Args:
        sequence (int):
        network (GetLedgerV2Network | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | GetLedgerV2Response200
     """


    return (await asyncio_detailed(
        sequence=sequence,
client=client,
network=network,

    )).parsed
