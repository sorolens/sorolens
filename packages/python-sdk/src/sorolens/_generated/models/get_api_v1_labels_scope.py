from enum import StrEnum


class GetApiV1LabelsScope(StrEnum):
    PUBLIC = "public"
    WORKSPACE = "workspace"

    def __str__(self) -> str:
        return str(self.value)
