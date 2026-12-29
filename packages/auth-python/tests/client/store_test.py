import pytest

from zitadel_auth.client.store import ZitadelMemoryTokenStore
from zitadel_auth.client.testkit import token_store_contract


@pytest.mark.parametrize(
    "case", token_store_contract(ZitadelMemoryTokenStore), ids=lambda c: c.name
)
def test_MemoryTokenStore(case) -> None:
    case.run()


def _filled() -> ZitadelMemoryTokenStore:
    store = ZitadelMemoryTokenStore()
    store._put_owned("bob", "other", "1", 60)
    for index in range(100):
        store._put_owned("ada", f"k{index}", "1", 60)
    return store


def test_MemoryTokenStore_drops_the_oldest_record_of_a_user_at_its_limit() -> None:
    store = _filled()
    store._put_owned("ada", "k100", "1", 60)
    assert store.get("k0") is None
    assert store.get("k1") == "1"
    assert store.get("other") == "1"


def test_MemoryTokenStore_drops_nothing_when_a_record_is_written_again() -> None:
    store = _filled()
    store._put_owned("ada", "k99", "2", 60)
    assert store.get("k0") == "1"


def test_MemoryTokenStore_frees_the_place_of_a_taken_record() -> None:
    store = _filled()
    store.take("k50")
    store._put_owned("ada", "k100", "1", 60)
    assert store.get("k0") == "1"


def test_MemoryTokenStore_drops_the_oldest_record_at_the_total_limit() -> None:
    store = ZitadelMemoryTokenStore()
    for index in range(100_001):
        store.put(f"k{index}", "1", 60)
    assert store.get("k0") is None
    assert store.get("k1") == "1"
