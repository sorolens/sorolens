from __future__ import annotations

from collections.abc import Mapping
from typing import Any, Self, TypeVar

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

from ..models.storage_diff_change_durability import StorageDiffChangeDurability
from ..types import UNSET, Unset

T = TypeVar("T", bound="StorageDiffChange")


@_attrs_define
class StorageDiffChange:
    """
    Attributes:
        key (str):
        key_xdr (str):
        durability (StorageDiffChangeDurability):
        old_value (str):
        new_value (str):
        old_live_until (int):
        new_live_until (int):
        old_value_decoded (Any | Unset): Decoded ScVal value at from.
        new_value_decoded (Any | Unset): Decoded ScVal value at to.
    """

    key: str
    key_xdr: str
    durability: StorageDiffChangeDurability
    old_value: str
    new_value: str
    old_live_until: int
    new_live_until: int
    old_value_decoded: Any | Unset = UNSET
    new_value_decoded: Any | Unset = UNSET
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)

    def to_dict(self) -> dict[str, Any]:
        key = self.key

        key_xdr = self.key_xdr

        durability = self.durability.value

        old_value = self.old_value

        new_value = self.new_value

        old_live_until = self.old_live_until

        new_live_until = self.new_live_until

        old_value_decoded = self.old_value_decoded

        new_value_decoded = self.new_value_decoded

        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update(
            {
                "key": key,
                "key_xdr": key_xdr,
                "durability": durability,
                "old_value": old_value,
                "new_value": new_value,
                "old_live_until": old_live_until,
                "new_live_until": new_live_until,
            }
        )
        if old_value_decoded is not UNSET:
            field_dict["old_value_decoded"] = old_value_decoded
        if new_value_decoded is not UNSET:
            field_dict["new_value_decoded"] = new_value_decoded

        return field_dict

    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        d = dict(src_dict)
        key = d.pop("key")

        key_xdr = d.pop("key_xdr")

        durability = StorageDiffChangeDurability(d.pop("durability"))

        old_value = d.pop("old_value")

        new_value = d.pop("new_value")

        old_live_until = d.pop("old_live_until")

        new_live_until = d.pop("new_live_until")

        old_value_decoded = d.pop("old_value_decoded", UNSET)

        new_value_decoded = d.pop("new_value_decoded", UNSET)

        storage_diff_change = cls(
            key=key,
            key_xdr=key_xdr,
            durability=durability,
            old_value=old_value,
            new_value=new_value,
            old_live_until=old_live_until,
            new_live_until=new_live_until,
            old_value_decoded=old_value_decoded,
            new_value_decoded=new_value_decoded,
        )

        storage_diff_change.additional_properties = d
        return storage_diff_change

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
