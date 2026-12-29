from helpers import code_of

from zitadel_auth.port.port import ZitadelMemoryCache, ZitadelQuota
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.testkit.fakes import ZitadelFixedClock


def test_ReplayGuard() -> None:
    clock = ZitadelFixedClock()
    guard = ZitadelReplayGuard(ZitadelMemoryCache(clock=clock))
    assert guard.first("a", "v", 10) and not guard.first("a", "v", 10)
    assert guard.first("b", "v", 10)
    clock.advance(10)
    assert guard.first("a", "v", 10)

    class Down:
        def add_if_absent(self, key: str, life: float) -> bool:
            raise OSError("down")

    broken = ZitadelReplayGuard(Down())  # type: ignore[arg-type]
    assert code_of(lambda: broken.first("a", "v", 1)) == "store_unavailable"


def test_ReplayGuard_refuses_a_new_value_of_an_owner_at_the_limit() -> None:
    guard = ZitadelReplayGuard(ZitadelMemoryCache())
    quota = ZitadelQuota("alice", 1)
    assert guard.first("jti", "a", 60, quota)
    assert code_of(lambda: guard.first("jti", "b", 60, quota)) == "proof_limit_reached"
    assert not guard.first("jti", "a", 60, quota)


def test_ReplayGuard_fails_closed_on_an_answer_that_it_does_not_know() -> None:
    class Odd(ZitadelMemoryCache):
        def add_within_limit(self, key: str, life: float, quota: ZitadelQuota):  # type: ignore[no-untyped-def, override]
            return True

    guard = ZitadelReplayGuard(Odd())
    quota = ZitadelQuota("alice", 1)
    assert code_of(lambda: guard.first("jti", "a", 60, quota)) == "store_unavailable"


def test_ReplayGuard_fails_closed_when_the_cache_is_full() -> None:
    guard = ZitadelReplayGuard(ZitadelMemoryCache(max_entries=1))
    assert guard.first("jti", "a", 60)
    assert code_of(lambda: guard.first("jti", "b", 60)) == "store_unavailable"
