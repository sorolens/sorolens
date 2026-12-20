from __future__ import annotations

from collections.abc import Mapping
from typing import Any, TypeVar, BinaryIO, TextIO, TYPE_CHECKING, Generator

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

from ..types import UNSET, Unset

from ..models.integration_id import IntegrationId
from typing import cast






T = TypeVar("T", bound="Integration")



@_attrs_define
class Integration:
    """ A notification integration surfaced on the web Integrations page (issue

        Attributes:
            id (IntegrationId):
            name (str):
            description (str):
            install_url (str):
            setup_steps (list[str]):
            configured (bool): Whether this deployment has the environment variables needed to deliver through the
                integration.
     """

    id: IntegrationId
    name: str
    description: str
    install_url: str
    setup_steps: list[str]
    configured: bool
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)





    def to_dict(self) -> dict[str, Any]:
        id = self.id.value

        name = self.name

        description = self.description

        install_url = self.install_url

        setup_steps = self.setup_steps



        configured = self.configured


        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update({
            "id": id,
            "name": name,
            "description": description,
            "install_url": install_url,
            "setup_steps": setup_steps,
            "configured": configured,
        })

        return field_dict



    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        d = dict(src_dict)
        id = IntegrationId(d.pop("id"))




        name = d.pop("name")

        description = d.pop("description")

        install_url = d.pop("install_url")

        setup_steps = cast(list[str], d.pop("setup_steps"))


        configured = d.pop("configured")

        integration = cls(
            id=id,
            name=name,
            description=description,
            install_url=install_url,
            setup_steps=setup_steps,
            configured=configured,
        )


        integration.additional_properties = d
        return integration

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
