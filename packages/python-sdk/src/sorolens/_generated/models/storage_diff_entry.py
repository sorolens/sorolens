from __future__ import annotations

from collections.abc import Mapping
from typing import Any, Self, TypeVar

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

from ..models.storage_diff_entry_durability import StorageDiffEntryDurability
from ..types import UNSET, Unset

T = TypeVar("T", bound="StorageDiffEntry")


@_attrs_define
class StorageDiffEntry:
    """
    Attributes:
        key (str): Decoded key, or the key XDR when it could not be decoded.
        key_xdr (str):
        durability (StorageDiffEntryDurability):
        value (str): Value XDR.
        live_until_ledger (int):
        value_decoded (Any | Unset): Decoded ScVal value.
    """

    key: str
    key_xdr: str
    durability: StorageDiffEntryDurability
    value: str
    live_until_ledger: int
    value_decoded: Any | Unset = UNSET
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)

    def to_dict(self) -> dict[str, Any]:
        key = self.key

        key_xdr = self.key_xdr

        durability = self.durability.value

        value = self.value

        live_until_ledger = self.live_until_ledger

        value_decoded = self.value_decoded

        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update(
            {
                "key": key,
                "key_xdr": key_xdr,
                "durability": durability,
                "value": value,
                "live_until_ledger": live_until_ledger,
            }
        )
        if value_decoded is not UNSET:
            field_dict["value_decoded"] = value_decoded

        return field_dict

    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        d = dict(src_dict)
        key = d.pop("key")

        key_xdr = d.pop("key_xdr")

        durability = StorageDiffEntryDurability(d.pop("durability"))

        value = d.pop("value")

        live_until_ledger = d.pop("live_until_ledger")

        value_decoded = d.pop("value_decoded", UNSET)

        storage_diff_entry = cls(
            key=key,
            key_xdr=key_xdr,
            durability=durability,
            value=value,
            live_until_ledger=live_until_ledger,
            value_decoded=value_decoded,
        )

        storage_diff_entry.additional_properties = d
        return storage_diff_entry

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
