import datetime
from http import HTTPStatus
from typing import Any
from urllib.parse import quote

import httpx

from ... import errors
from ...client import AuthenticatedClient, Client
from ...models.error import Error
from ...models.health_score import HealthScore
from ...types import UNSET, Response, Unset


def _get_kwargs(
    id: str,
    *,
    history_limit: int | Unset = UNSET,
    history_since: datetime.datetime | Unset = UNSET,
) -> dict[str, Any]:

    params: dict[str, Any] = {}

    params["history_limit"] = history_limit

    json_history_since: str | Unset = UNSET
    if not isinstance(history_since, Unset):
        json_history_since = history_since.isoformat()
    params["history_since"] = json_history_since

    params = {k: v for k, v in params.items() if v is not UNSET and v is not None}

    _kwargs: dict[str, Any] = {
        "method": "get",
        "url": "/api/v1/contracts/{id}/health-score".format(
            id=quote(str(id), safe=""),
        ),
        "params": params,
    }

    return _kwargs


def _parse_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Error | HealthScore | None:
    if response.status_code == 200:
        response_200 = HealthScore.from_dict(response.json())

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


def _build_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Response[Error | HealthScore]:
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
    history_limit: int | Unset = UNSET,
    history_since: datetime.datetime | Unset = UNSET,
) -> Response[Error | HealthScore]:
    """Get a contract's composite 0-100 health score

    Args:
        id (str):
        history_limit (int | Unset):
        history_since (datetime.datetime | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | HealthScore]
    """

    kwargs = _get_kwargs(
        id=id,
        history_limit=history_limit,
        history_since=history_since,
    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)


def sync(
    id: str,
    *,
    client: AuthenticatedClient,
    history_limit: int | Unset = UNSET,
    history_since: datetime.datetime | Unset = UNSET,
) -> Error | HealthScore | None:
    """Get a contract's composite 0-100 health score

    Args:
        id (str):
        history_limit (int | Unset):
        history_since (datetime.datetime | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | HealthScore
    """

    return sync_detailed(
        id=id,
        client=client,
        history_limit=history_limit,
        history_since=history_since,
    ).parsed


async def asyncio_detailed(
    id: str,
    *,
    client: AuthenticatedClient,
    history_limit: int | Unset = UNSET,
    history_since: datetime.datetime | Unset = UNSET,
) -> Response[Error | HealthScore]:
    """Get a contract's composite 0-100 health score

    Args:
        id (str):
        history_limit (int | Unset):
        history_since (datetime.datetime | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | HealthScore]
    """

    kwargs = _get_kwargs(
        id=id,
        history_limit=history_limit,
        history_since=history_since,
    )

    response = await client.get_async_httpx_client().request(**kwargs)

    return _build_response(client=client, response=response)


async def asyncio(
    id: str,
    *,
    client: AuthenticatedClient,
    history_limit: int | Unset = UNSET,
    history_since: datetime.datetime | Unset = UNSET,
) -> Error | HealthScore | None:
    """Get a contract's composite 0-100 health score

    Args:
        id (str):
        history_limit (int | Unset):
        history_since (datetime.datetime | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | HealthScore
    """

    return (
        await asyncio_detailed(
            id=id,
            client=client,
            history_limit=history_limit,
            history_since=history_since,
        )
    ).parsed
