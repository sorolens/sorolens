from __future__ import annotations

from collections.abc import Mapping
from typing import TYPE_CHECKING, Any, Self, TypeVar

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

from ..types import UNSET, Unset

if TYPE_CHECKING:
    from ..models.simulate_contract_invocation_body_args_item import (
        SimulateContractInvocationBodyArgsItem,
    )


T = TypeVar("T", bound="SimulateContractInvocationBody")


@_attrs_define
class SimulateContractInvocationBody:
    """
    Attributes:
        function (str): Name of the contract function to invoke.
        args (list[SimulateContractInvocationBodyArgsItem] | Unset): Function arguments as ScVal JSON objects.
        ledger (int | Unset): Seed storage from the snapshot at this ledger instead of the latest indexed state.
        max_cpu_instructions (int | Unset): Lower CPU instruction budget for this simulation.
        max_memory_bytes (int | Unset): Lower memory budget for this simulation.
    """

    function: str
    args: list[SimulateContractInvocationBodyArgsItem] | Unset = UNSET
    ledger: int | Unset = UNSET
    max_cpu_instructions: int | Unset = UNSET
    max_memory_bytes: int | Unset = UNSET
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)

    def to_dict(self) -> dict[str, Any]:
        function = self.function

        args: list[dict[str, Any]] | Unset = UNSET
        if not isinstance(self.args, Unset):
            args = []
            for args_item_data in self.args:
                args_item = args_item_data.to_dict()
                args.append(args_item)

        ledger = self.ledger

        max_cpu_instructions = self.max_cpu_instructions

        max_memory_bytes = self.max_memory_bytes

        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update(
            {
                "function": function,
            }
        )
        if args is not UNSET:
            field_dict["args"] = args
        if ledger is not UNSET:
            field_dict["ledger"] = ledger
        if max_cpu_instructions is not UNSET:
            field_dict["max_cpu_instructions"] = max_cpu_instructions
        if max_memory_bytes is not UNSET:
            field_dict["max_memory_bytes"] = max_memory_bytes

        return field_dict

    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        from ..models.simulate_contract_invocation_body_args_item import (
            SimulateContractInvocationBodyArgsItem,
        )

        d = dict(src_dict)
        function = d.pop("function")

        _args = d.pop("args", UNSET)
        args: list[SimulateContractInvocationBodyArgsItem] | Unset = UNSET
        if _args is not UNSET:
            args = []
            for args_item_data in _args:
                args_item = SimulateContractInvocationBodyArgsItem.from_dict(
                    args_item_data
                )

                args.append(args_item)

        ledger = d.pop("ledger", UNSET)

        max_cpu_instructions = d.pop("max_cpu_instructions", UNSET)

        max_memory_bytes = d.pop("max_memory_bytes", UNSET)

        simulate_contract_invocation_body = cls(
            function=function,
            args=args,
            ledger=ledger,
            max_cpu_instructions=max_cpu_instructions,
            max_memory_bytes=max_memory_bytes,
        )

        simulate_contract_invocation_body.additional_properties = d
        return simulate_contract_invocation_body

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
