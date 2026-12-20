from http import HTTPStatus
from typing import Any
from urllib.parse import quote
from uuid import UUID

import httpx

from ... import errors
from ...client import AuthenticatedClient, Client
from ...models.error import Error
from ...models.get_group_format import GetGroupFormat
from ...models.group_detail import GroupDetail
from ...types import UNSET, Response, Unset


def _get_kwargs(
    id: UUID,
    *,
    format_: GetGroupFormat | Unset = GetGroupFormat.JSON,
    x_user_id: str,
) -> dict[str, Any]:
    headers: dict[str, Any] = {}
    headers["X-User-ID"] = x_user_id

    params: dict[str, Any] = {}

    json_format_: str | Unset = UNSET
    if not isinstance(format_, Unset):
        json_format_ = format_.value

    params["format"] = json_format_

    params = {k: v for k, v in params.items() if v is not UNSET and v is not None}

    _kwargs: dict[str, Any] = {
        "method": "get",
        "url": "/api/v1/groups/{id}".format(
            id=quote(str(id), safe=""),
        ),
        "params": params,
    }

    _kwargs["headers"] = headers
    return _kwargs


def _parse_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Error | GroupDetail | None:
    if response.status_code == 200:
        response_200 = GroupDetail.from_dict(response.json())

        return response_200

    if response.status_code == 401:
        response_401 = Error.from_dict(response.json())

        return response_401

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
) -> Response[Error | GroupDetail]:
    return Response(
        status_code=HTTPStatus(response.status_code),
        content=response.content,
        headers=response.headers,
        parsed=_parse_response(client=client, response=response),
    )


def sync_detailed(
    id: UUID,
    *,
    client: AuthenticatedClient,
    format_: GetGroupFormat | Unset = GetGroupFormat.JSON,
    x_user_id: str,
) -> Response[Error | GroupDetail]:
    """Get a group with its member contracts

     Returns the group and its member contracts. Pass `format=csv` or
    `Accept: text/csv` to download the same membership as CSV, with one
    row per member contract and a stable header.

    Args:
        id (UUID):
        format_ (GetGroupFormat | Unset):  Default: GetGroupFormat.JSON.
        x_user_id (str):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | GroupDetail]
    """

    kwargs = _get_kwargs(
        id=id,
        format_=format_,
        x_user_id=x_user_id,
    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)


def sync(
    id: UUID,
    *,
    client: AuthenticatedClient,
    format_: GetGroupFormat | Unset = GetGroupFormat.JSON,
    x_user_id: str,
) -> Error | GroupDetail | None:
    """Get a group with its member contracts

     Returns the group and its member contracts. Pass `format=csv` or
    `Accept: text/csv` to download the same membership as CSV, with one
    row per member contract and a stable header.

    Args:
        id (UUID):
        format_ (GetGroupFormat | Unset):  Default: GetGroupFormat.JSON.
        x_user_id (str):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | GroupDetail
    """

    return sync_detailed(
        id=id,
        client=client,
        format_=format_,
        x_user_id=x_user_id,
    ).parsed


async def asyncio_detailed(
    id: UUID,
    *,
    client: AuthenticatedClient,
    format_: GetGroupFormat | Unset = GetGroupFormat.JSON,
    x_user_id: str,
) -> Response[Error | GroupDetail]:
    """Get a group with its member contracts

     Returns the group and its member contracts. Pass `format=csv` or
    `Accept: text/csv` to download the same membership as CSV, with one
    row per member contract and a stable header.

    Args:
        id (UUID):
        format_ (GetGroupFormat | Unset):  Default: GetGroupFormat.JSON.
        x_user_id (str):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | GroupDetail]
    """

    kwargs = _get_kwargs(
        id=id,
        format_=format_,
        x_user_id=x_user_id,
    )

    response = await client.get_async_httpx_client().request(**kwargs)

    return _build_response(client=client, response=response)


async def asyncio(
    id: UUID,
    *,
    client: AuthenticatedClient,
    format_: GetGroupFormat | Unset = GetGroupFormat.JSON,
    x_user_id: str,
) -> Error | GroupDetail | None:
    """Get a group with its member contracts

     Returns the group and its member contracts. Pass `format=csv` or
    `Accept: text/csv` to download the same membership as CSV, with one
    row per member contract and a stable header.

    Args:
        id (UUID):
        format_ (GetGroupFormat | Unset):  Default: GetGroupFormat.JSON.
        x_user_id (str):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | GroupDetail
    """

    return (
        await asyncio_detailed(
            id=id,
            client=client,
            format_=format_,
            x_user_id=x_user_id,
        )
    ).parsed
