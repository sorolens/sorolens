from __future__ import annotations

from collections.abc import Mapping
from typing import Any, TypeVar, BinaryIO, TextIO, TYPE_CHECKING, Generator

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

from ..types import UNSET, Unset

from typing import cast

if TYPE_CHECKING:
  from ..models.integration import Integration





T = TypeVar("T", bound="V2ListIntegrationsResponse200")



@_attrs_define
class V2ListIntegrationsResponse200:
    """ 
        Attributes:
            integrations (list[Integration]):
     """

    integrations: list[Integration]
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)





    def to_dict(self) -> dict[str, Any]:
        from ..models.integration import Integration # noqa: PLC0415
        integrations = []
        for integrations_item_data in self.integrations:
            integrations_item = integrations_item_data.to_dict()
            integrations.append(integrations_item)




        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update({
            "integrations": integrations,
        })

        return field_dict



    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        from ..models.integration import Integration # noqa: PLC0415
        d = dict(src_dict)
        integrations = []
        _integrations = d.pop("integrations")
        for integrations_item_data in (_integrations):
            integrations_item = Integration.from_dict(integrations_item_data)



            integrations.append(integrations_item)


        v2_list_integrations_response_200 = cls(
            integrations=integrations,
        )


        v2_list_integrations_response_200.additional_properties = d
        return v2_list_integrations_response_200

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
