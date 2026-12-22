from __future__ import annotations

from collections.abc import Mapping
from typing import Any, Self, TypeVar

from attrs import define as _attrs_define
from attrs import field as _attrs_field
from typing_extensions import Self

T = TypeVar("T", bound="PercentileValues")


@_attrs_define
class PercentileValues:
    """
    Attributes:
        p50 (float):
        p95 (float):
        p99 (float):
        sample_count (int): Number of invocations in the window with a value for this metric, which the percentiles were
            computed from. 0 when there were none, in which case every percentile is 0 as well. Example: 3.
    """

    p50: float
    p95: float
    p99: float
    sample_count: int
    additional_properties: dict[str, Any] = _attrs_field(init=False, factory=dict)

    def to_dict(self) -> dict[str, Any]:
        p50 = self.p50

        p95 = self.p95

        p99 = self.p99

        sample_count = self.sample_count

        field_dict: dict[str, Any] = {}
        field_dict.update(self.additional_properties)
        field_dict.update(
            {
                "p50": p50,
                "p95": p95,
                "p99": p99,
                "sample_count": sample_count,
            }
        )

        return field_dict

    @classmethod
    def from_dict(cls, src_dict: Mapping[str, Any]) -> Self:
        d = dict(src_dict)
        p50 = d.pop("p50")

        p95 = d.pop("p95")

        p99 = d.pop("p99")

        sample_count = d.pop("sample_count")

        percentile_values = cls(
            p50=p50,
            p95=p95,
            p99=p99,
            sample_count=sample_count,
        )

        percentile_values.additional_properties = d
        return percentile_values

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
