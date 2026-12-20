from http import HTTPStatus
from typing import Any, cast
from urllib.parse import quote

import httpx

from ...client import AuthenticatedClient, Client
from ...types import Response, UNSET
from ... import errors

from ...models.contract_note_list import ContractNoteList
from ...models.error import Error
from ...models.list_contract_notes_format import ListContractNotesFormat
from ...types import UNSET, Unset
from typing import cast



def _get_kwargs(
    id: str,
    *,
    format_: ListContractNotesFormat | Unset = ListContractNotesFormat.JSON,

) -> dict[str, Any]:
    

    

    params: dict[str, Any] = {}

    json_format_: str | Unset = UNSET
    if not isinstance(format_, Unset):
        json_format_ = format_.value

    params["format"] = json_format_


    params = {k: v for k, v in params.items() if v is not UNSET and v is not None}


    _kwargs: dict[str, Any] = {
        "method": "get",
        "url": "/api/v1/contracts/{id}/notes".format(id=quote(str(id), safe=""),),
        "params": params,
    }


    return _kwargs



def _parse_response(*, client: AuthenticatedClient | Client, response: httpx.Response) -> ContractNoteList | Error | None:
    if response.status_code == 200:
        response_200 = ContractNoteList.from_dict(response.json())



        return response_200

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


def _build_response(*, client: AuthenticatedClient | Client, response: httpx.Response) -> Response[ContractNoteList | Error]:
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
    format_: ListContractNotesFormat | Unset = ListContractNotesFormat.JSON,

) -> Response[ContractNoteList | Error]:
    """ List a contract's notes

     Returns a contract's markdown notes, newest first. Notes are open to
    read like the rest of the v0.1 surface; a contract with no notes gets
    an empty list rather than an error. Passing format=markdown (or
    accepting text/markdown) returns a plain Markdown export instead of
    JSON while keeping the same order and verbatim note bodies.

    Args:
        id (str):
        format_ (ListContractNotesFormat | Unset):  Default: ListContractNotesFormat.JSON.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[ContractNoteList | Error]
     """


    kwargs = _get_kwargs(
        id=id,
format_=format_,

    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)

def sync(
    id: str,
    *,
    client: AuthenticatedClient,
    format_: ListContractNotesFormat | Unset = ListContractNotesFormat.JSON,

) -> ContractNoteList | Error | None:
    """ List a contract's notes

     Returns a contract's markdown notes, newest first. Notes are open to
    read like the rest of the v0.1 surface; a contract with no notes gets
    an empty list rather than an error. Passing format=markdown (or
    accepting text/markdown) returns a plain Markdown export instead of
    JSON while keeping the same order and verbatim note bodies.

    Args:
        id (str):
        format_ (ListContractNotesFormat | Unset):  Default: ListContractNotesFormat.JSON.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        ContractNoteList | Error
     """


    return sync_detailed(
        id=id,
client=client,
format_=format_,

    ).parsed

async def asyncio_detailed(
    id: str,
    *,
    client: AuthenticatedClient,
    format_: ListContractNotesFormat | Unset = ListContractNotesFormat.JSON,

) -> Response[ContractNoteList | Error]:
    """ List a contract's notes

     Returns a contract's markdown notes, newest first. Notes are open to
    read like the rest of the v0.1 surface; a contract with no notes gets
    an empty list rather than an error. Passing format=markdown (or
    accepting text/markdown) returns a plain Markdown export instead of
    JSON while keeping the same order and verbatim note bodies.

    Args:
        id (str):
        format_ (ListContractNotesFormat | Unset):  Default: ListContractNotesFormat.JSON.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[ContractNoteList | Error]
     """


    kwargs = _get_kwargs(
        id=id,
format_=format_,

    )

    response = await client.get_async_httpx_client().request(
        **kwargs
    )

    return _build_response(client=client, response=response)

async def asyncio(
    id: str,
    *,
    client: AuthenticatedClient,
    format_: ListContractNotesFormat | Unset = ListContractNotesFormat.JSON,

) -> ContractNoteList | Error | None:
    """ List a contract's notes

     Returns a contract's markdown notes, newest first. Notes are open to
    read like the rest of the v0.1 surface; a contract with no notes gets
    an empty list rather than an error. Passing format=markdown (or
    accepting text/markdown) returns a plain Markdown export instead of
    JSON while keeping the same order and verbatim note bodies.

    Args:
        id (str):
        format_ (ListContractNotesFormat | Unset):  Default: ListContractNotesFormat.JSON.

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        ContractNoteList | Error
     """


    return (await asyncio_detailed(
        id=id,
client=client,
format_=format_,

    )).parsed
