from __future__ import annotations

from collections.abc import Mapping
from typing import Any, TypeVar, BinaryIO, TextIO, TYPE_CHECKING, Generator

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

from ..types import UNSET, Unset

from ..models.batch_contracts_result_action import BatchContractsResultAction
from ..types import UNSET, Unset
from typing import cast






T = TypeVar("T", bound="BatchContractsResult")



@_attrs_define
class BatchContractsResult:
    """ 
        Attributes:
            action (BatchContractsResultAction):
            requested (int): Number of distinct contract IDs in the request.
            affected (int): Number of contracts actually changed (unknown IDs are ignored). Always zero in preview mode.
            preview (bool | Unset): Present and true for a preview response.
            eligible_ids (list[str] | Unset): Existing contract IDs eligible for the action, present in preview mode.
                Preserves first occurrence order.
            skipped_ids (list[str] | Unset): Unknown contract IDs skipped by the action, present in preview mode. Preserves
                first occurrence order.
     """

    action: BatchContractsResultAction
    requested: int
    affected: int
    preview: bool | Unset = UNSET
    eligible_ids: list[str] | Unset = UNSET
    skipped_ids: list[str] | Unset = UNSET
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)





    def to_dict(self) -> dict[str, Any]:
        action = self.action.value

        requested = self.requested

        affected = self.affected

        preview = self.preview

        eligible_ids: list[str] | Unset = UNSET
        if not isinstance(self.eligible_ids, Unset):
            eligible_ids = self.eligible_ids



        skipped_ids: list[str] | Unset = UNSET
        if not isinstance(self.skipped_ids, Unset):
            skipped_ids = self.skipped_ids




        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update({
            "action": action,
            "requested": requested,
            "affected": affected,
        })
        if preview is not UNSET:
            field_dict["preview"] = preview
        if eligible_ids is not UNSET:
            field_dict["eligible_ids"] = eligible_ids
        if skipped_ids is not UNSET:
            field_dict["skipped_ids"] = skipped_ids

        return field_dict



    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        d = dict(src_dict)
        action = BatchContractsResultAction(d.pop("action"))




        requested = d.pop("requested")

        affected = d.pop("affected")

        preview = d.pop("preview", UNSET)

        eligible_ids = cast(list[str], d.pop("eligible_ids", UNSET))


        skipped_ids = cast(list[str], d.pop("skipped_ids", UNSET))


        batch_contracts_result = cls(
            action=action,
            requested=requested,
            affected=affected,
            preview=preview,
            eligible_ids=eligible_ids,
            skipped_ids=skipped_ids,
        )


        batch_contracts_result.additional_properties = d
        return batch_contracts_result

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
