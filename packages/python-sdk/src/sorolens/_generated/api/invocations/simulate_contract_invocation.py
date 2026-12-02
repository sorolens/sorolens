from http import HTTPStatus
from typing import Any
from urllib.parse import quote

import httpx

from ... import errors
from ...client import AuthenticatedClient, Client
from ...models.error import Error
from ...models.invocation_simulation import InvocationSimulation
from ...models.role_error import RoleError
from ...models.simulate_contract_invocation_body import SimulateContractInvocationBody
from ...types import Response


def _get_kwargs(
    id: str,
    *,
    body: SimulateContractInvocationBody,
) -> dict[str, Any]:
    headers: dict[str, Any] = {}

    _kwargs: dict[str, Any] = {
        "method": "post",
        "url": "/api/v1/contracts/{id}/invocations/simulate".format(
            id=quote(str(id), safe=""),
        ),
    }

    _kwargs["json"] = body.to_dict()

    headers["Content-Type"] = "application/json"

    _kwargs["headers"] = headers
    return _kwargs


def _parse_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Error | InvocationSimulation | RoleError | None:
    if response.status_code == 200:
        response_200 = InvocationSimulation.from_dict(response.json())

        return response_200

    if response.status_code == 401:
        response_401 = Error.from_dict(response.json())

        return response_401

    if response.status_code == 403:
        response_403 = RoleError.from_dict(response.json())

        return response_403

    if response.status_code == 404:
        response_404 = Error.from_dict(response.json())

        return response_404

    if response.status_code == 415:
        response_415 = Error.from_dict(response.json())

        return response_415

    if response.status_code == 422:
        response_422 = Error.from_dict(response.json())

        return response_422

    if response.status_code == 429:
        response_429 = Error.from_dict(response.json())

        return response_429

    if response.status_code == 500:
        response_500 = Error.from_dict(response.json())

        return response_500

    if response.status_code == 503:
        response_503 = Error.from_dict(response.json())

        return response_503

    if client.raise_on_unexpected_status:
        raise errors.UnexpectedStatus(response.status_code, response.content)
    else:
        return None


def _build_response(
    *, client: AuthenticatedClient | Client, response: httpx.Response
) -> Response[Error | InvocationSimulation | RoleError]:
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
    body: SimulateContractInvocationBody,
) -> Response[Error | InvocationSimulation | RoleError]:
    """Dry-run an invocation against indexed state

     Simulates an invocation of the contract using the storage Sorolens has
    indexed, without touching the network (issue #782). The response is
    always labelled `simulation: true` and is deterministic for the same
    contract state and request.

    ### Limitations
    - **State freshness**: storage is seeded from the latest indexed
      entries (or the snapshot at `ledger`) and can lag the network while
      the indexer catches up.
    - **Unsupported host functions**: cross-contract calls and host
      functions outside the standard Soroban SDK are not executed.
    - **Archived entries**: archived or deleted entries are reported in
      `archived_entries` and fail the simulation until restored.
    - **Resource usage** is an estimate derived from the indexed footprint
      and the request size, not a metered execution.
    - **Bounds**: execution is capped at 5 seconds, the request body at
      64 KiB and 64 arguments, and the CPU and memory budgets at the server
      maximums (lower them with `max_cpu_instructions` and
      `max_memory_bytes`). An exceeded budget returns `result.status:
      failed`. The endpoint requires authentication and is rate limited.

    Args:
        id (str):
        body (SimulateContractInvocationBody):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | InvocationSimulation | RoleError]
    """

    kwargs = _get_kwargs(
        id=id,
        body=body,
    )

    response = client.get_httpx_client().request(
        **kwargs,
    )

    return _build_response(client=client, response=response)


def sync(
    id: str,
    *,
    client: AuthenticatedClient,
    body: SimulateContractInvocationBody,
) -> Error | InvocationSimulation | RoleError | None:
    """Dry-run an invocation against indexed state

     Simulates an invocation of the contract using the storage Sorolens has
    indexed, without touching the network (issue #782). The response is
    always labelled `simulation: true` and is deterministic for the same
    contract state and request.

    ### Limitations
    - **State freshness**: storage is seeded from the latest indexed
      entries (or the snapshot at `ledger`) and can lag the network while
      the indexer catches up.
    - **Unsupported host functions**: cross-contract calls and host
      functions outside the standard Soroban SDK are not executed.
    - **Archived entries**: archived or deleted entries are reported in
      `archived_entries` and fail the simulation until restored.
    - **Resource usage** is an estimate derived from the indexed footprint
      and the request size, not a metered execution.
    - **Bounds**: execution is capped at 5 seconds, the request body at
      64 KiB and 64 arguments, and the CPU and memory budgets at the server
      maximums (lower them with `max_cpu_instructions` and
      `max_memory_bytes`). An exceeded budget returns `result.status:
      failed`. The endpoint requires authentication and is rate limited.

    Args:
        id (str):
        body (SimulateContractInvocationBody):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | InvocationSimulation | RoleError
    """

    return sync_detailed(
        id=id,
        client=client,
        body=body,
    ).parsed


async def asyncio_detailed(
    id: str,
    *,
    client: AuthenticatedClient,
    body: SimulateContractInvocationBody,
) -> Response[Error | InvocationSimulation | RoleError]:
    """Dry-run an invocation against indexed state

     Simulates an invocation of the contract using the storage Sorolens has
    indexed, without touching the network (issue #782). The response is
    always labelled `simulation: true` and is deterministic for the same
    contract state and request.

    ### Limitations
    - **State freshness**: storage is seeded from the latest indexed
      entries (or the snapshot at `ledger`) and can lag the network while
      the indexer catches up.
    - **Unsupported host functions**: cross-contract calls and host
      functions outside the standard Soroban SDK are not executed.
    - **Archived entries**: archived or deleted entries are reported in
      `archived_entries` and fail the simulation until restored.
    - **Resource usage** is an estimate derived from the indexed footprint
      and the request size, not a metered execution.
    - **Bounds**: execution is capped at 5 seconds, the request body at
      64 KiB and 64 arguments, and the CPU and memory budgets at the server
      maximums (lower them with `max_cpu_instructions` and
      `max_memory_bytes`). An exceeded budget returns `result.status:
      failed`. The endpoint requires authentication and is rate limited.

    Args:
        id (str):
        body (SimulateContractInvocationBody):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Response[Error | InvocationSimulation | RoleError]
    """

    kwargs = _get_kwargs(
        id=id,
        body=body,
    )

    response = await client.get_async_httpx_client().request(**kwargs)

    return _build_response(client=client, response=response)


async def asyncio(
    id: str,
    *,
    client: AuthenticatedClient,
    body: SimulateContractInvocationBody,
) -> Error | InvocationSimulation | RoleError | None:
    """Dry-run an invocation against indexed state

     Simulates an invocation of the contract using the storage Sorolens has
    indexed, without touching the network (issue #782). The response is
    always labelled `simulation: true` and is deterministic for the same
    contract state and request.

    ### Limitations
    - **State freshness**: storage is seeded from the latest indexed
      entries (or the snapshot at `ledger`) and can lag the network while
      the indexer catches up.
    - **Unsupported host functions**: cross-contract calls and host
      functions outside the standard Soroban SDK are not executed.
    - **Archived entries**: archived or deleted entries are reported in
      `archived_entries` and fail the simulation until restored.
    - **Resource usage** is an estimate derived from the indexed footprint
      and the request size, not a metered execution.
    - **Bounds**: execution is capped at 5 seconds, the request body at
      64 KiB and 64 arguments, and the CPU and memory budgets at the server
      maximums (lower them with `max_cpu_instructions` and
      `max_memory_bytes`). An exceeded budget returns `result.status:
      failed`. The endpoint requires authentication and is rate limited.

    Args:
        id (str):
        body (SimulateContractInvocationBody):

    Raises:
        errors.UnexpectedStatus: If the server returns an undocumented status code and Client.raise_on_unexpected_status is True.
        httpx.TimeoutException: If the request takes longer than Client.timeout.

    Returns:
        Error | InvocationSimulation | RoleError
    """

    return (
        await asyncio_detailed(
            id=id,
            client=client,
            body=body,
        )
    ).parsed
