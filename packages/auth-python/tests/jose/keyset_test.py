import json
import threading
import time
from concurrent.futures import ThreadPoolExecutor
from typing import Any

import pytest
from helpers import answer, code_of, world

from zitadel_auth.jose.jose import ZitadelJwt, ZitadelPublicKey
from zitadel_auth.jose.keyset import ZitadelKeySet
from zitadel_auth.port.port import create_services
from zitadel_auth.port.transport import Request, Response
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


def _settle(keys: ZitadelKeySet) -> None:
    pending = keys._pending
    if pending is not None:
        pending.wait(5)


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


def test_KeySetStartsFromTheSharedCacheWithoutARequest() -> None:
    first, _, (clock, services) = _setup([_jwks("a")])
    first.keys("a")
    second, calls, _ = _setup([_jwks("a")], services.cache)
    assert [k.key_id for k in second.keys("a")] == ["a"] and calls == []


def test_KeySetLoad() -> None:
    entries = [1, {"kty": "oct"}, {**fake_signer("e").public_key().jwk, "use": "enc"}]
    good = {**fake_signer("g").public_key().jwk, "kid": "g"}
    keys, _, _ = _setup([answer({"keys": [*entries, good]})])
    found = keys.keys()
    assert [(k.key_id, k.algorithm) for k in found] == [("g", "ES256")]


def test_KeySetUnavailable() -> None:
    for reply in (Response(500), answer({"no": 1}), Response(200, body=b"x")):
        keys, _, _ = _setup([reply])
        assert code_of(keys.keys) == "server_unavailable"
    keys, calls, (clock, _) = _setup([_jwks("a"), Response(500)])
    keys.keys()
    clock.advance(601)
    assert keys.keys("a")
    _settle(keys)
    assert len(calls) == 2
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


def _unusable() -> list[dict[str, Any]]:
    jwk = fake_signer("e").public_key().jwk
    encryption = {"keys": [{**jwk, "use": "enc"}, {"kty": "new"}]}
    return [{"keys": []}, {}, encryption, {"keys": [{**jwk, "key_ops": ["sign"]}]}]


def test_KeySetLoad_skips_a_key_whose_key_ops_lacks_verify() -> None:
    jwk = fake_signer("e").public_key().jwk
    plain = {k: v for k, v in jwk.items() if k != "key_ops"}
    entries = [
        {**plain, "kid": "no", "key_ops": ["sign"]},
        {**plain, "kid": "yes", "key_ops": ["verify"]},
        {**plain, "kid": "plain"},
    ]
    keys, _, _ = _setup([answer({"keys": entries})])
    found = keys.keys()
    assert [k.key_id for k in found] == ["yes", "plain"]


def test_KeySetUnavailable_keeps_the_keys_for_an_answer_without_a_usable_key() -> None:
    for body in _unusable():
        keys, calls, (clock, services) = _setup([_jwks("a"), answer(body)])
        keys.keys("a")
        stored = services.cache.get(f"zitadel:keys:{_URL}")
        clock.advance(31)
        assert code_of(lambda: keys.keys("b")) == "server_unavailable"
        assert code_of(lambda: keys.keys("b")) == "server_unavailable"
        assert [k.key_id for k in keys.keys("a")] == ["a"]
        assert services.cache.get(f"zitadel:keys:{_URL}") == stored
        assert len(calls) == 2


def test_KeySetUnavailable_fails_the_first_load_without_a_usable_key() -> None:
    for body in _unusable():
        keys, _, (_, services) = _setup([answer(body)])
        assert code_of(keys.keys) == "server_unavailable"
        assert services.cache.get(f"zitadel:keys:{_URL}") is None


def test_KeySetLoad_reads_the_server_when_the_cache_holds_no_usable_key() -> None:
    for body in _unusable():
        keys, calls, (_, services) = _setup([_jwks("a")])
        services.cache.put(f"zitadel:keys:{_URL}", json.dumps(body), 60)
        found = keys.keys()
        assert [k.key_id for k in found] == ["a"]
        assert len(calls) == 1


def test_FixedKeySet() -> None:
    _, auth = world(signing_keys=[fake_signer("fixed").public_key()])
    assert [k.key_id for k in auth._keys().keys("fixed")] == ["fixed"]


@pytest.mark.parametrize(("seconds", "reads"), [(599, 1), (601, 2)])
def test_KeySetCachesAndLimitsRequests_reads_known_keys_again(seconds: int, reads: int) -> None:
    keys, calls, (clock, _) = _setup([_jwks("a")])
    keys.keys("a")
    clock.advance(seconds)
    keys.keys("a")
    _settle(keys)
    assert len(calls) == reads


def test_KeySetCachesAndLimitsRequests_does_not_delay_a_known_key_for_a_refresh() -> None:
    release = threading.Event()
    calls: list[str] = []

    def transport(request: Request, timeout: float) -> Response:
        calls.append(request.url)
        if len(calls) > 1:
            release.wait(5)
        return _jwks("a")

    clock = ZitadelFixedClock()
    keys = ZitadelKeySet(_URL, create_services(transport=transport, clock=clock))
    keys.keys("a")
    clock.advance(601)
    with ThreadPoolExecutor(1) as pool:
        assert [k.key_id for k in pool.submit(keys.keys, "a").result(1)] == ["a"]
    release.set()
    _settle(keys)


def test_KeySetLoad_gives_server_unavailable_when_the_server_cannot_be_reached() -> None:
    def transport(request: Request, timeout: float) -> Response:
        raise OSError("down")

    keys = ZitadelKeySet(_URL, create_services(transport=transport))
    assert code_of(keys.keys) == "server_unavailable"


def test_KeySetUnavailable_keeps_the_other_keys_when_one_entry_is_null() -> None:
    good = {**fake_signer("g").public_key().jwk, "kid": "g"}
    keys, _, _ = _setup([answer({"keys": [None, good]})])
    assert len(keys.keys()) == 1


def test_KeySetUnavailable_asks_again_at_once_while_it_has_no_key() -> None:
    keys, _, _ = _setup([Response(500), _jwks("a")])
    assert code_of(keys.keys) == "server_unavailable"
    assert len(keys.keys()) == 1


def test_KeySetUnavailable_forgets_a_failed_fetch_after_a_load_from_the_cache() -> None:
    keys, _, (_, services) = _setup([Response(500)])
    assert code_of(keys.keys) == "server_unavailable"
    other, _, _ = _setup([_jwks("a")], services.cache)
    other.keys("a")
    assert keys.keys("a")
    assert keys._failed is None


def test_KeySetWaitingOnACachedLoad_reads_the_server_for_a_key_that_the_cache_lacks() -> None:
    first, _, (_, services) = _setup([_jwks("1")])
    first.keys("1")
    second, calls, _ = _setup([_jwks("1", "2")], services.cache)
    with ThreadPoolExecutor(2) as pool:
        known = pool.submit(second.keys, "1")
        found = pool.submit(second.keys, "2")
        assert known.result(5)
        assert [k.key_id for k in found.result(5)] == ["1", "2"]
    assert len(calls) == 1


def test_FixedKeySet_refuses_a_key_of_another_algorithm() -> None:
    signer = fake_signer("a")
    token = ZitadelJwt().sign({"exp": time.time() + 10}, signer)
    another = ZitadelPublicKey(signer.public_key().jwk, "RS256", "a")
    assert code_of(lambda: ZitadelJwt().verify(token, lambda kid: [another])) == "token_invalid"


def test_KeySetUnavailable_uses_keys_for_24_hours_after_their_fetch() -> None:
    keys, _, (clock, services) = _setup([_jwks("1"), Response(500)])
    keys.keys("1")
    clock.advance(82_800)
    second = ZitadelKeySet(_URL, services)
    assert second.keys("1")
    _settle(second)
    clock.advance(3599)
    assert keys.keys("1")
    _settle(keys)
    clock.advance(2)
    assert code_of(lambda: keys.keys("1")) == "server_unavailable"
    assert code_of(lambda: second.keys("1")) == "server_unavailable"


def test_KeySetLoad_with_a_failing_cache() -> None:
    class Down:
        def get(self, key: str) -> str | None:
            raise OSError("down")

        def put(self, key: str, value: str, life_seconds: float) -> None:
            raise OSError("down")

        def add_if_absent(self, key: str, life_seconds: float) -> bool:
            raise OSError("down")

    keys, calls, _ = _setup([_jwks("a")], cache=Down())
    assert keys.keys("a") and len(calls) == 1
