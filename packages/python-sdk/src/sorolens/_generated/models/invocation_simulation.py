from __future__ import annotations

from collections.abc import Mapping
from typing import TYPE_CHECKING, Any, Self, TypeVar, cast

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

from ..types import UNSET, Unset

if TYPE_CHECKING:
    from ..models.invocation_simulation_events_item import (
        InvocationSimulationEventsItem,
    )
    from ..models.invocation_simulation_footprint import InvocationSimulationFootprint
    from ..models.invocation_simulation_result import InvocationSimulationResult
    from ..models.simulation_footprint_entry import SimulationFootprintEntry


T = TypeVar("T", bound="InvocationSimulation")


@_attrs_define
class InvocationSimulation:
    """
    Attributes:
        simulation (bool): Always true; the response is never a network result.
        contract_id (str):
        function (str):
        result (InvocationSimulationResult): `status` is `success` or `failed`; a failed result carries `error`.
        resource_fee (str):  Example: 3750.
        cpu_instructions (int):
        memory_bytes (int):
        events (list[InvocationSimulationEventsItem]):
        footprint (InvocationSimulationFootprint):
        archived_entries (list[SimulationFootprintEntry]):
        limitations (list[str]):
        ledger (int | None | Unset):
    """

    simulation: bool
    contract_id: str
    function: str
    result: InvocationSimulationResult
    resource_fee: str
    cpu_instructions: int
    memory_bytes: int
    events: list[InvocationSimulationEventsItem]
    footprint: InvocationSimulationFootprint
    archived_entries: list[SimulationFootprintEntry]
    limitations: list[str]
    ledger: int | None | Unset = UNSET
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)

    def to_dict(self) -> dict[str, Any]:
        simulation = self.simulation

        contract_id = self.contract_id

        function = self.function

        result = self.result.to_dict()

        resource_fee = self.resource_fee

        cpu_instructions = self.cpu_instructions

        memory_bytes = self.memory_bytes

        events = []
        for events_item_data in self.events:
            events_item = events_item_data.to_dict()
            events.append(events_item)

        footprint = self.footprint.to_dict()

        archived_entries = []
        for archived_entries_item_data in self.archived_entries:
            archived_entries_item = archived_entries_item_data.to_dict()
            archived_entries.append(archived_entries_item)

        limitations = self.limitations

        ledger: int | None | Unset
        if isinstance(self.ledger, Unset):
            ledger = UNSET
        else:
            ledger = self.ledger

        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update(
            {
                "simulation": simulation,
                "contract_id": contract_id,
                "function": function,
                "result": result,
                "resource_fee": resource_fee,
                "cpu_instructions": cpu_instructions,
                "memory_bytes": memory_bytes,
                "events": events,
                "footprint": footprint,
                "archived_entries": archived_entries,
                "limitations": limitations,
            }
        )
        if ledger is not UNSET:
            field_dict["ledger"] = ledger

        return field_dict

    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        from ..models.invocation_simulation_events_item import (
            InvocationSimulationEventsItem,
        )
        from ..models.invocation_simulation_footprint import (
            InvocationSimulationFootprint,
        )
        from ..models.invocation_simulation_result import (
            InvocationSimulationResult,
        )
        from ..models.simulation_footprint_entry import (
            SimulationFootprintEntry,
        )

        d = dict(src_dict)
        simulation = d.pop("simulation")

        contract_id = d.pop("contract_id")

        function = d.pop("function")

        result = InvocationSimulationResult.from_dict(d.pop("result"))

        resource_fee = d.pop("resource_fee")

        cpu_instructions = d.pop("cpu_instructions")

        memory_bytes = d.pop("memory_bytes")

        events = []
        _events = d.pop("events")
        for events_item_data in _events:
            events_item = InvocationSimulationEventsItem.from_dict(events_item_data)

            events.append(events_item)

        footprint = InvocationSimulationFootprint.from_dict(d.pop("footprint"))

        archived_entries = []
        _archived_entries = d.pop("archived_entries")
        for archived_entries_item_data in _archived_entries:
            archived_entries_item = SimulationFootprintEntry.from_dict(
                archived_entries_item_data
            )

            archived_entries.append(archived_entries_item)

        limitations = cast(list[str], d.pop("limitations"))

        def _parse_ledger(data: object) -> int | None | Unset:
            if data is None:
                return data
            if isinstance(data, Unset):
                return data
            return cast(int | None | Unset, data)

        ledger = _parse_ledger(d.pop("ledger", UNSET))

        invocation_simulation = cls(
            simulation=simulation,
            contract_id=contract_id,
            function=function,
            result=result,
            resource_fee=resource_fee,
            cpu_instructions=cpu_instructions,
            memory_bytes=memory_bytes,
            events=events,
            footprint=footprint,
            archived_entries=archived_entries,
            limitations=limitations,
            ledger=ledger,
        )

        invocation_simulation.additional_properties = d
        return invocation_simulation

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
