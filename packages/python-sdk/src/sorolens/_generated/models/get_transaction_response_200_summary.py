from __future__ import annotations

from collections.abc import Mapping
from typing import Any, TypeVar, BinaryIO, TextIO, TYPE_CHECKING, Generator

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

from ..types import UNSET, Unset







T = TypeVar("T", bound="GetTransactionResponse200Summary")



@_attrs_define
class GetTransactionResponse200Summary:
    """ Present only with `summary=true`.

        Attributes:
            event_count (int):
            invocation_count (int): 1 when the transaction's invocation is indexed, else 0.
            call_count (int): Cross-contract call edges, the same as `trace.edge_count`.
     """

    event_count: int
    invocation_count: int
    call_count: int
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)





    def to_dict(self) -> dict[str, Any]:
        event_count = self.event_count

        invocation_count = self.invocation_count

        call_count = self.call_count


        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update({
            "event_count": event_count,
            "invocation_count": invocation_count,
            "call_count": call_count,
        })

        return field_dict



    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        d = dict(src_dict)
        event_count = d.pop("event_count")

        invocation_count = d.pop("invocation_count")

        call_count = d.pop("call_count")

        get_transaction_response_200_summary = cls(
            event_count=event_count,
            invocation_count=invocation_count,
            call_count=call_count,
        )


        get_transaction_response_200_summary.additional_properties = d
        return get_transaction_response_200_summary

    @property
    def additional_keys(self) -> list[str]:
        return list(self.additional_properties.keys())

    def __getitem__(self, key: str) -> Any:
        return self.additional_properties[key]

    def __setitem__(self, key: str, value: Any) -> None:
        self.additional_properties[key] = value

    def __delitem__(self, key: str) -> None:
        del self.additional_properties[key]

    def __contains__(self, key: str) -> bool:
        return key in self.additional_properties
