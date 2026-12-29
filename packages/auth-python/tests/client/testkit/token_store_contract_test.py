import pytest

from zitadel_auth.client.store import ZitadelMemoryTokenStore
from zitadel_auth.client.testkit import token_store_contract


@pytest.mark.parametrize(
    "case", token_store_contract(ZitadelMemoryTokenStore), ids=lambda c: c.name
)
def test_MemoryTokenStore(case) -> None:
    case.run()


class _GivesTwice:
    """A store whose take gives the value every time, which the contract must refuse."""

    def __init__(self) -> None:
        self._store = ZitadelMemoryTokenStore()

    def get(self, key: str) -> str | None:
        return self._store.get(key)

    def put(self, key: str, value: str, life: float) -> None:
        self._store.put(key, value, life)

    def take(self, key: str) -> str | None:
        return self._store.get(key)


def test_FindsAStoreThatGivesAValueTwice() -> None:
    takes_once = token_store_contract(_GivesTwice)[1]
    with pytest.raises(AssertionError, match="successful takes"):
        takes_once.run()
