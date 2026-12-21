from http import HTTPStatus
from typing import Any
from urllib.parse import quote

import httpx

from ... import errors
from ...client import AuthenticatedClient, Client
from ...models.error import Error
from ...models.list_webhook_deliveries_response_200 import (
    ListWebhookDeliveriesResponse200,
)
from ...models.list_webhook_deliveries_status_class import (
    ListWebhookDeliveriesStatusClass,
)
from ...models.role_error import RoleError
from ...types import UNSET, Response, Unset


def _get_kwargs(
    id: str,
    *,
    cursor: str | Unset = UNSET,
    limit: int | Unset = 50,
    status_class: ListWebhookDeliveriesStatusClass | Unset = UNSET,
) -> dict[str, Any]:

    params: dict[str, Any] = {}

    params["cursor"] = cursor

    params["limit"] = limit

    json_status_class: str | Unset = UNSET
    if not isinstance(status_class, Unset):
        json_status_class = status_class.value

    params["status_class"] = json_status_class

    params = {k: v for k, v in params.items() if v is not UNSET and v is not None}

    _kwargs: dict[str, Any] = {
        "method": "get",
        "url": "/api/v1/watchdog/subscriptions/{id}/deliveries".format(
            id=quote(str(id), safe=""),
        ),
        "params": params,
    }

    return _kwargs


def _parse_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Error | ListWebhookDeliveriesResponse200 | RoleError | None:
    if response.status_code == 200:
        response_200 = ListWebhookDeliveriesResponse200.from_dict(response.json())

        return response_200

    if response.status_code == 401:
        response_401 = Error.from_dict(response.json())

        return response_401

    if response.status_code == 403:
        response_403 = RoleError.from_dict(response.json())

        return response_403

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
) -> Response[Error | ListWebhookDeliveriesResponse200 | RoleError]:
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
    cursor: str | Unset = UNSET,
    limit: int | Unset = 50,
    status_class: ListWebhookDeliveriesStatusClass | Unset = UNSET,
) -> Response[Error | ListWebhookDeliveriesResponse200 | RoleError]:
    """List webhook deliveries for a subscription

     Returns webhook delivery attempts for the subscription, newest first,
    cursor-paginated. The signed payload is omitted; use
    GET .../deliveries/{deliveryID} for the full record (issue #828).

    Args:
        id (str):
        cursor (str | Unset):
        limit (int | Unset):  Default: 50.
        status_class (ListWebhookDeliveriesStatusClass | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | ListWebhookDeliveriesResponse200 | RoleError]
    """

    kwargs = _get_kwargs(
        id=id,
        cursor=cursor,
        limit=limit,
        status_class=status_class,
    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)


def sync(
    id: str,
    *,
    client: AuthenticatedClient,
    cursor: str | Unset = UNSET,
    limit: int | Unset = 50,
    status_class: ListWebhookDeliveriesStatusClass | Unset = UNSET,
) -> Error | ListWebhookDeliveriesResponse200 | RoleError | None:
    """List webhook deliveries for a subscription

     Returns webhook delivery attempts for the subscription, newest first,
    cursor-paginated. The signed payload is omitted; use
    GET .../deliveries/{deliveryID} for the full record (issue #828).

    Args:
        id (str):
        cursor (str | Unset):
        limit (int | Unset):  Default: 50.
        status_class (ListWebhookDeliveriesStatusClass | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | ListWebhookDeliveriesResponse200 | RoleError
    """

    return sync_detailed(
        id=id,
        client=client,
        cursor=cursor,
        limit=limit,
        status_class=status_class,
    ).parsed


async def asyncio_detailed(
    id: str,
    *,
    client: AuthenticatedClient,
    cursor: str | Unset = UNSET,
    limit: int | Unset = 50,
    status_class: ListWebhookDeliveriesStatusClass | Unset = UNSET,
) -> Response[Error | ListWebhookDeliveriesResponse200 | RoleError]:
    """List webhook deliveries for a subscription

     Returns webhook delivery attempts for the subscription, newest first,
    cursor-paginated. The signed payload is omitted; use
    GET .../deliveries/{deliveryID} for the full record (issue #828).

    Args:
        id (str):
        cursor (str | Unset):
        limit (int | Unset):  Default: 50.
        status_class (ListWebhookDeliveriesStatusClass | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | ListWebhookDeliveriesResponse200 | RoleError]
    """

    kwargs = _get_kwargs(
        id=id,
        cursor=cursor,
        limit=limit,
        status_class=status_class,
    )

    response = await client.get_async_httpx_client().request(**kwargs)

    return _build_response(client=client, response=response)


async def asyncio(
    id: str,
    *,
    client: AuthenticatedClient,
    cursor: str | Unset = UNSET,
    limit: int | Unset = 50,
    status_class: ListWebhookDeliveriesStatusClass | Unset = UNSET,
) -> Error | ListWebhookDeliveriesResponse200 | RoleError | None:
    """List webhook deliveries for a subscription

     Returns webhook delivery attempts for the subscription, newest first,
    cursor-paginated. The signed payload is omitted; use
    GET .../deliveries/{deliveryID} for the full record (issue #828).

    Args:
        id (str):
        cursor (str | Unset):
        limit (int | Unset):  Default: 50.
        status_class (ListWebhookDeliveriesStatusClass | Unset):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | ListWebhookDeliveriesResponse200 | RoleError
    """

    return (
        await asyncio_detailed(
            id=id,
            client=client,
            cursor=cursor,
            limit=limit,
            status_class=status_class,
        )
    ).parsed
