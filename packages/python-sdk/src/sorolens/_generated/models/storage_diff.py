from __future__ import annotations

from collections.abc import Mapping
from typing import TYPE_CHECKING, Any, Self, TypeVar

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

if TYPE_CHECKING:
    from ..models.storage_diff_change import StorageDiffChange
    from ..models.storage_diff_entry import StorageDiffEntry


T = TypeVar("T", bound="StorageDiff")


@_attrs_define
class StorageDiff:
    """
    Attributes:
        contract_id (str):
        from_ledger (int):
        to_ledger (int):
        truncated (bool): True when the diff was cut at 5000 rows.
        created (list[StorageDiffEntry]):
        changed (list[StorageDiffChange]):
        removed (list[StorageDiffEntry]):
        expired (list[StorageDiffEntry]):
    """

    contract_id: str
    from_ledger: int
    to_ledger: int
    truncated: bool
    created: list[StorageDiffEntry]
    changed: list[StorageDiffChange]
    removed: list[StorageDiffEntry]
    expired: list[StorageDiffEntry]
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)

    def to_dict(self) -> dict[str, Any]:
        contract_id = self.contract_id

        from_ledger = self.from_ledger

        to_ledger = self.to_ledger

        truncated = self.truncated

        created = []
        for created_item_data in self.created:
            created_item = created_item_data.to_dict()
            created.append(created_item)

        changed = []
        for changed_item_data in self.changed:
            changed_item = changed_item_data.to_dict()
            changed.append(changed_item)

        removed = []
        for removed_item_data in self.removed:
            removed_item = removed_item_data.to_dict()
            removed.append(removed_item)

        expired = []
        for expired_item_data in self.expired:
            expired_item = expired_item_data.to_dict()
            expired.append(expired_item)

        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update(
            {
                "contract_id": contract_id,
                "from_ledger": from_ledger,
                "to_ledger": to_ledger,
                "truncated": truncated,
                "created": created,
                "changed": changed,
                "removed": removed,
                "expired": expired,
            }
        )

        return field_dict

    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        from ..models.storage_diff_change import StorageDiffChange
        from ..models.storage_diff_entry import StorageDiffEntry

        d = dict(src_dict)
        contract_id = d.pop("contract_id")

        from_ledger = d.pop("from_ledger")

        to_ledger = d.pop("to_ledger")

        truncated = d.pop("truncated")

        created = []
        _created = d.pop("created")
        for created_item_data in _created:
            created_item = StorageDiffEntry.from_dict(created_item_data)

            created.append(created_item)

        changed = []
        _changed = d.pop("changed")
        for changed_item_data in _changed:
            changed_item = StorageDiffChange.from_dict(changed_item_data)

            changed.append(changed_item)

        removed = []
        _removed = d.pop("removed")
        for removed_item_data in _removed:
            removed_item = StorageDiffEntry.from_dict(removed_item_data)

            removed.append(removed_item)

        expired = []
        _expired = d.pop("expired")
        for expired_item_data in _expired:
            expired_item = StorageDiffEntry.from_dict(expired_item_data)

            expired.append(expired_item)

        storage_diff = cls(
            contract_id=contract_id,
            from_ledger=from_ledger,
            to_ledger=to_ledger,
            truncated=truncated,
            created=created,
            changed=changed,
            removed=removed,
            expired=expired,
        )

        storage_diff.additional_properties = d
        return storage_diff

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
