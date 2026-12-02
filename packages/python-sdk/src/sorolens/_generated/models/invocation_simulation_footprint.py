from __future__ import annotations

from collections.abc import Mapping
from typing import TYPE_CHECKING, Any, Self, TypeVar

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

if TYPE_CHECKING:
    from ..models.simulation_footprint_entry import SimulationFootprintEntry


T = TypeVar("T", bound="InvocationSimulationFootprint")


@_attrs_define
class InvocationSimulationFootprint:
    """
    Attributes:
        read_only (list[SimulationFootprintEntry]):
        read_write (list[SimulationFootprintEntry]):
    """

    read_only: list[SimulationFootprintEntry]
    read_write: list[SimulationFootprintEntry]
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)

    def to_dict(self) -> dict[str, Any]:
        read_only = []
        for read_only_item_data in self.read_only:
            read_only_item = read_only_item_data.to_dict()
            read_only.append(read_only_item)

        read_write = []
        for read_write_item_data in self.read_write:
            read_write_item = read_write_item_data.to_dict()
            read_write.append(read_write_item)

        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update(
            {
                "read_only": read_only,
                "read_write": read_write,
            }
        )

        return field_dict

    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        from ..models.simulation_footprint_entry import (
            SimulationFootprintEntry,
        )

        d = dict(src_dict)
        read_only = []
        _read_only = d.pop("read_only")
        for read_only_item_data in _read_only:
            read_only_item = SimulationFootprintEntry.from_dict(read_only_item_data)

            read_only.append(read_only_item)

        read_write = []
        _read_write = d.pop("read_write")
        for read_write_item_data in _read_write:
            read_write_item = SimulationFootprintEntry.from_dict(read_write_item_data)

            read_write.append(read_write_item)

        invocation_simulation_footprint = cls(
            read_only=read_only,
            read_write=read_write,
        )

        invocation_simulation_footprint.additional_properties = d
        return invocation_simulation_footprint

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
