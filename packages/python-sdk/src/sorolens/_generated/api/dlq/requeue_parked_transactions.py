from http import HTTPStatus
from typing import Any

import httpx

from ... import errors
from ...client import AuthenticatedClient, Client
from ...models.error import Error
from ...models.requeue_parked_transactions_response_200 import (
    RequeueParkedTransactionsResponse200,
)
from ...models.role_error import RoleError
from ...types import UNSET, Response, Unset


def _get_kwargs(
    *,
    network: str | Unset = UNSET,
) -> dict[str, Any]:

    params: dict[str, Any] = {}

    params["network"] = network

    params = {k: v for k, v in params.items() if v is not UNSET and v is not None}

    _kwargs: dict[str, Any] = {
        "method": "post",
        "url": "/api/v1/indexer/parked/requeue",
        "params": params,
    }

    return _kwargs


def _parse_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Error | RequeueParkedTransactionsResponse200 | RoleError | None:
    if response.status_code == 200:
        response_200 = RequeueParkedTransactionsResponse200.from_dict(response.json())

        return response_200

    if response.status_code == 401:
        response_401 = Error.from_dict(response.json())

        return response_401

    if response.status_code == 403:
        response_403 = RoleError.from_dict(response.json())

        return response_403

    if response.status_code == 500:
        response_500 = Error.from_dict(response.json())

        return response_500

    if client.raise_on_unexpected_status:
        raise errors.UnexpectedStatus(response.status_code, response.content)
    else:
        return None


def _build_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Response[Error | RequeueParkedTransactionsResponse200 | RoleError]:
    return Response(
        status_code=HTTPStatus(response.status_code),
        content=response.content,
        headers=response.headers,
        parsed=_parse_response(client=client, response=response),
    )


def sync_detailed(
    *,
    client: AuthenticatedClient,
    network: str | Unset = UNSET,
) -> Response[Error | RequeueParkedTransactionsResponse200 | RoleError]:
    """Requeue parked indexer transactions

     Transactions whose `getTransaction` call kept failing are parked by the
    indexer instead of being dropped (issue #780). This flags them for a
    retry on the indexer's next pass; a transaction that is fetched is
    stored as an invocation and removed from the parked table, one that
    fails again stays parked. The parked count is also exported as the
    indexer metric `sorolens_indexer_parked_transactions_total`.

    Args:
        network (str | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | RequeueParkedTransactionsResponse200 | RoleError]
    """

    kwargs = _get_kwargs(
        network=network,
    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)


def sync(
    *,
    client: AuthenticatedClient,
    network: str | Unset = UNSET,
) -> Error | RequeueParkedTransactionsResponse200 | RoleError | None:
    """Requeue parked indexer transactions

     Transactions whose `getTransaction` call kept failing are parked by the
    indexer instead of being dropped (issue #780). This flags them for a
    retry on the indexer's next pass; a transaction that is fetched is
    stored as an invocation and removed from the parked table, one that
    fails again stays parked. The parked count is also exported as the
    indexer metric `sorolens_indexer_parked_transactions_total`.

    Args:
        network (str | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | RequeueParkedTransactionsResponse200 | RoleError
    """

    return sync_detailed(
        client=client,
        network=network,
    ).parsed


async def asyncio_detailed(
    *,
    client: AuthenticatedClient,
    network: str | Unset = UNSET,
) -> Response[Error | RequeueParkedTransactionsResponse200 | RoleError]:
    """Requeue parked indexer transactions

     Transactions whose `getTransaction` call kept failing are parked by the
    indexer instead of being dropped (issue #780). This flags them for a
    retry on the indexer's next pass; a transaction that is fetched is
    stored as an invocation and removed from the parked table, one that
    fails again stays parked. The parked count is also exported as the
    indexer metric `sorolens_indexer_parked_transactions_total`.

    Args:
        network (str | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | RequeueParkedTransactionsResponse200 | RoleError]
    """

    kwargs = _get_kwargs(
        network=network,
    )

    response = await client.get_async_httpx_client().request(**kwargs)

    return _build_response(client=client, response=response)


async def asyncio(
    *,
    client: AuthenticatedClient,
    network: str | Unset = UNSET,
) -> Error | RequeueParkedTransactionsResponse200 | RoleError | None:
    """Requeue parked indexer transactions

     Transactions whose `getTransaction` call kept failing are parked by the
    indexer instead of being dropped (issue #780). This flags them for a
    retry on the indexer's next pass; a transaction that is fetched is
    stored as an invocation and removed from the parked table, one that
    fails again stays parked. The parked count is also exported as the
    indexer metric `sorolens_indexer_parked_transactions_total`.

    Args:
        network (str | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | RequeueParkedTransactionsResponse200 | RoleError
    """

    return (
        await asyncio_detailed(
            client=client,
            network=network,
        )
    ).parsed
