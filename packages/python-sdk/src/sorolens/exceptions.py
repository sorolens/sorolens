"""Exception hierarchy raised by the Sorolens Python client."""

from __future__ import annotations

import json
from collections.abc import Iterable, Mapping
from dataclasses import dataclass
from typing import Any


class SorolensError(Exception):
    """Base class for every error raised by this SDK."""

    def __init__(self, message: str, *, status_code: int | None = None) -> None:
        super().__init__(message)
        self.message = message
        self.status_code = status_code


class PaginationError(SorolensError):
    """A paginated walk could not continue (for example, a cursor repeated)."""


class APIError(SorolensError):
    """The API answered with a non-success status code."""


class AuthenticationError(APIError):
    """401: the credential or identity is missing or invalid."""


class ForbiddenError(APIError):
    """403: the credential is valid but lacks the required scope or role."""


class NotFoundError(APIError):
    """404: the requested resource does not exist."""


@dataclass(frozen=True, slots=True)
class ValidationDetail:
    """One field-level problem reported with a 422 response.

    ``field`` names the rejected input (a query parameter or body field),
    ``message`` says what is wrong with it, and ``code`` is the server's
    machine-readable reason when it sends one.
    """

    field: str
    message: str
    code: str | None = None


class ValidationError(APIError):
    """422: the query or request body was rejected.

    :attr:`details` holds the field-level problems from the response body,
    in the order the server listed them, so a script can show them without
    parsing the exception message. It is empty when the body carried none.
    """

    def __init__(
        self,
        message: str,
        *,
        status_code: int | None = None,
        details: Iterable[ValidationDetail] = (),
    ) -> None:
        super().__init__(message, status_code=status_code)
        self._details: tuple[ValidationDetail, ...] = tuple(details)

    @property
    def details(self) -> tuple[ValidationDetail, ...]:
        """Field-level problems, in response order; ``()`` when there are none."""
        return self._details


class RateLimitError(APIError):
    """429: the per-IP rate limit was exceeded."""


_STATUS_TO_EXCEPTION: dict[int, type[APIError]] = {
    401: AuthenticationError,
    403: ForbiddenError,
    404: NotFoundError,
    422: ValidationError,
    429: RateLimitError,
}


def _error_message(payload: Any, status_code: int) -> str:
    """Best-effort extraction of a human readable message from an error body."""
    if payload is None:
        return f"HTTP {status_code}"
    error = getattr(payload, "error", payload)
    if isinstance(error, str):
        return error
    for attribute in ("message", "required", "role"):
        value = getattr(error, attribute, None)
        if isinstance(value, str) and value:
            return value
    return str(error)


def _json_body(content: bytes) -> Any:
    """Decode a JSON error body, or ``None`` when it is absent or not JSON."""
    if not content:
        return None
    try:
        return json.loads(content)
    except (ValueError, UnicodeDecodeError):
        return None


def _raw_details(payload: Any) -> Any:
    """Find the ``details`` list in ``{"error": {..., "details": ...}}``."""
    if not isinstance(payload, Mapping):
        return None
    error = payload.get("error")
    if isinstance(error, Mapping) and "details" in error:
        return error["details"]
    return payload.get("details")


def _detail(item: Any) -> ValidationDetail | None:
    if not isinstance(item, Mapping):
        return None
    field = item.get("field")
    message = item.get("message")
    if not isinstance(field, str) or not isinstance(message, str):
        return None
    code = item.get("code")
    return ValidationDetail(
        field=field, message=message, code=code if isinstance(code, str) else None
    )


def validation_details(content: bytes) -> tuple[ValidationDetail, ...]:
    """Field-level details from a 422 body, in order.

    Each entry of ``error.details`` that is an object with string ``field``
    and ``message`` keys becomes a :class:`ValidationDetail`; anything else
    is skipped. A plain-text, empty or otherwise unstructured body yields
    ``()`` rather than raising.
    """
    raw = _raw_details(_json_body(content))
    if not isinstance(raw, list):
        return ()
    return tuple(detail for detail in map(_detail, raw) if detail is not None)


def raise_for_response(status_code: int, parsed: Any, content: bytes = b"") -> None:
    """Raise the mapped :class:`APIError` subclass when ``status_code`` is an error."""
    if status_code < 400:
        return
    exception = _STATUS_TO_EXCEPTION.get(status_code, APIError)
    message = _error_message(parsed, status_code)
    if issubclass(exception, ValidationError):
        raise exception(message, status_code=status_code, details=validation_details(content))
    raise exception(message, status_code=status_code)
