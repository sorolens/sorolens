from enum import StrEnum


class GetContractStorageDiffDurability(StrEnum):
    INSTANCE = "instance"
    PERSISTENT = "persistent"
    TEMPORARY = "temporary"

    def __str__(self) -> str:
        return str(self.value)
