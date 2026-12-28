import threading
from concurrent.futures import ThreadPoolExecutor
from typing import Any

from helpers import answer, code_of, world

from zitadel_auth.jose.keyset import ZitadelKeySet
from zitadel_auth.port.port import create_services
from zitadel_auth.port.web import Request, Response
from zitadel_auth.testkit.fakes import ZitadelFixedClock
from zitadel_auth.testkit.issuer import fake_signer

_URL = "https://id.example.com/keys"


def _jwks(*ids: str) -> Response:
    keys = [{**fake_signer(i).public_key().jwk, "kid": i, "alg": "ES256"} for i in ids]
    return answer({"keys": keys})


def _setup(replies: list[Response], cache: Any = None) -> tuple[ZitadelKeySet, list, Any]:
    clock = ZitadelFixedClock()
    calls: list[str] = []

    def transport(request: Request, timeout: float) -> Response:
        calls.append(request.url)
        return replies[min(len(calls), len(replies)) - 1]

    services = create_services(transport=transport, clock=clock, cache=cache)
    return ZitadelKeySet(_URL, services), calls, (clock, services)


def test_KeySetCachesAndLimitsRequests() -> None:
    keys, calls, (clock, _) = _setup([_jwks("a")])
    assert keys.keys("a") and keys.keys("a") and len(calls) == 1
    keys.keys("missing")
    assert len(calls) == 1
    clock.advance(31)
    keys.keys("missing")
    assert len(calls) == 2


def test_KeySetFetchesARotatedKeyAfterTheSharedCache() -> None:
    first, _, (clock, services) = _setup([_jwks("a")])
    first.keys("a")
    second, calls, _ = _setup([_jwks("a", "b")], services.cache)
    assert [k.key_id for k in second.keys("b")] == ["a", "b"] and len(calls) == 1


def test_KeySetLoad() -> None:
    entries = [1, {"kty": "oct"}, {**fake_signer("e").public_key().jwk, "use": "enc"}]
    good = {**fake_signer("g").public_key().jwk, "kid": "g"}
    keys, _, _ = _setup([answer({"keys": [*entries, good]})])
    assert [(k.key_id, k.algorithm) for k in keys.keys()]  # noqa: SIM118 == [("g", "ES256")]


def test_KeySetUnavailable() -> None:
    for reply in (Response(500), answer({"no": 1}), Response(200, body=b"x")):
        keys, _, _ = _setup([reply])
        assert code_of(keys.keys) == "server_unavailable"
    keys, calls, (clock, _) = _setup([_jwks("a"), Response(500)])
    keys.keys()
    clock.advance(601)
    assert keys.keys("a") and len(calls) == 2
    clock.advance(31)
    assert code_of(lambda: keys.keys("b")) == "server_unavailable"
    _a_known_key_does_not_wait()


def _a_known_key_does_not_wait() -> None:
    entered, release = threading.Event(), threading.Event()
    calls: list[str] = []

    def transport(request: Request, timeout: float) -> Response:
        calls.append(request.url)
        if len(calls) > 1:
            entered.set()
            release.wait(5)
        return _jwks("a") if len(calls) == 1 else _jwks("a", "b")

    clock = ZitadelFixedClock()
    keys = ZitadelKeySet(_URL, create_services(transport=transport, clock=clock))
    keys.keys("a")
    clock.advance(31)
    with ThreadPoolExecutor(3) as pool:
        first = pool.submit(keys.keys, "b")
        assert entered.wait(5)
        second = pool.submit(keys.keys, "b")
        known = pool.submit(keys.keys, "a")
        assert [k.key_id for k in known.result(1)] == ["a"]
        assert not second.done()
        release.set()
        assert len(first.result(5)) == len(second.result(5)) == 2
    assert len(calls) == 2


def test_FixedKeySet() -> None:
    _, auth = world(signing_keys=[fake_signer("fixed").public_key()])
    assert [k.key_id for k in auth._keys().keys("fixed")] == ["fixed"]
