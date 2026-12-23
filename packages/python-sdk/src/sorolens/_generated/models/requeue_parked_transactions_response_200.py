from __future__ import annotations

from collections.abc import Mapping
from typing import Any, Self, TypeVar

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

from ..types import UNSET, Unset

T = TypeVar("T", bound="RequeueParkedTransactionsResponse200")


@_attrs_define
class RequeueParkedTransactionsResponse200:
    """
    Attributes:
        requeued (int): Rows newly flagged for retry.
        parked (int): Rows currently parked (flagged or not).
        network (str | Unset):
    """

    requeued: int
    parked: int
    network: str | Unset = UNSET
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)

    def to_dict(self) -> dict[str, Any]:
        requeued = self.requeued

        parked = self.parked

        network = self.network

        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update(
            {
                "requeued": requeued,
                "parked": parked,
            }
        )
        if network is not UNSET:
            field_dict["network"] = network

        return field_dict

    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        d = dict(src_dict)
        requeued = d.pop("requeued")

        parked = d.pop("parked")

        network = d.pop("network", UNSET)

        requeue_parked_transactions_response_200 = cls(
            requeued=requeued,
            parked=parked,
            network=network,
        )

        requeue_parked_transactions_response_200.additional_properties = d
        return requeue_parked_transactions_response_200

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
