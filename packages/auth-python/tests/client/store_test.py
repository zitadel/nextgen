import pytest

from zitadel_auth.client.store import ZitadelMemoryTokenStore
from zitadel_auth.client.testkit import token_store_contract
from zitadel_auth.testkit.fakes import ZitadelFixedClock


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


def test_GivesAValueOnceAndNotAfterItsLife() -> None:
    clock = ZitadelFixedClock()
    store = ZitadelMemoryTokenStore(clock=clock)
    store.put("a", "1", 10)
    assert store.take("a") == "1"
    assert store.take("a") is None
    store.put("b", "2", 10)
    clock.advance(10)
    assert store.get("b") is None


def test_DropsTheOldestRecordOfAUserAtTheLimitOfTheUser() -> None:
    store = _filled()
    store._put_owned("ada", "k100", "1", 60)
    assert store.get("k0") is None
    assert store.get("k1") == "1"
    assert store.get("other") == "1"


def test_DropsNothingWhenARecordIsWrittenAgain() -> None:
    store = _filled()
    store._put_owned("ada", "k99", "2", 60)
    assert store.get("k0") == "1"


def test_FreesThePlaceOfATakenRecord() -> None:
    store = _filled()
    store.take("k50")
    store._put_owned("ada", "k100", "1", 60)
    assert store.get("k0") == "1"


def test_DropsTheOldestRecordAtTheTotalLimit() -> None:
    store = ZitadelMemoryTokenStore()
    for index in range(100_001):
        store.put(f"k{index}", "1", 60)
    assert store.get("k0") is None
    assert store.get("k1") == "1"
