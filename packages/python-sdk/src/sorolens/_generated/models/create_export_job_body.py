from __future__ import annotations

from collections.abc import Mapping
from typing import Any, TypeVar, BinaryIO, TextIO, TYPE_CHECKING, Generator

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

from ..types import UNSET, Unset

from ..models.create_export_job_body_format import CreateExportJobBodyFormat
from ..models.create_export_job_body_type import CreateExportJobBodyType
from ..types import UNSET, Unset
from typing import cast

if TYPE_CHECKING:
  from ..models.create_export_job_body_filters import CreateExportJobBodyFilters





T = TypeVar("T", bound="CreateExportJobBody")



@_attrs_define
class CreateExportJobBody:
    """ 
        Attributes:
            type_ (CreateExportJobBodyType):
            format_ (CreateExportJobBodyFormat):
            filters (CreateExportJobBodyFilters | Unset):
     """

    type_: CreateExportJobBodyType
    format_: CreateExportJobBodyFormat
    filters: CreateExportJobBodyFilters | Unset = UNSET
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)





    def to_dict(self) -> dict[str, Any]:
        from ..models.create_export_job_body_filters import CreateExportJobBodyFilters # noqa: PLC0415
        type_ = self.type_.value

        format_ = self.format_.value

        filters: dict[str, Any] | Unset = UNSET
        if not isinstance(self.filters, Unset):
            filters = self.filters.to_dict()


        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update({
            "type": type_,
            "format": format_,
        })
        if filters is not UNSET:
            field_dict["filters"] = filters

        return field_dict



    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        from ..models.create_export_job_body_filters import CreateExportJobBodyFilters # noqa: PLC0415
        d = dict(src_dict)
        type_ = CreateExportJobBodyType(d.pop("type"))




        format_ = CreateExportJobBodyFormat(d.pop("format"))




        _filters = d.pop("filters", UNSET)
        filters: CreateExportJobBodyFilters | Unset
        if isinstance(_filters,  Unset):
            filters = UNSET
        else:
            filters = CreateExportJobBodyFilters.from_dict(_filters)




        create_export_job_body = cls(
            type_=type_,
            format_=format_,
            filters=filters,
        )


        create_export_job_body.additional_properties = d
        return create_export_job_body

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
