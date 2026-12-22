from enum import StrEnum


class GetContractGraphDirection(StrEnum):
    BOTH = "both"
    INCOMING = "incoming"
    OUTGOING = "outgoing"

    def __str__(self) -> str:
        return str(self.value)
