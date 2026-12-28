from helpers import code_of

from zitadel_auth.port.port import ZitadelMemoryCache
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
