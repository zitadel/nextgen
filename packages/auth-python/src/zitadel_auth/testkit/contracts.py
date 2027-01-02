"""A contract case: a name and a check that raises when it fails."""

from __future__ import annotations

import time
import uuid
from collections.abc import Callable, Mapping, Sequence
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass, replace
from functools import partial
from typing import Any, Protocol

from zitadel_auth.authorize.authorize import (
    ZitadelAuthorizeAnswer,
    ZitadelAuthorizeRequest,
    ZitadelAuthorizeStep,
)
from zitadel_auth.credential.credential import ZitadelCredential, ZitadelTokenRequest
from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.dialect.dialect import (
    ZitadelDialect,
    ZitadelExpectation,
    ZitadelTokenVerifier,
)
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.grant.grant import ZitadelGrant
from zitadel_auth.guard.guard import ZitadelGuard, ZitadelProceed
from zitadel_auth.jose.jose import (
    STANDARD_ALGORITHMS,
    ZitadelAlgorithm,
    ZitadelDecrypter,
    ZitadelPublicKey,
    ZitadelSigner,
)
from zitadel_auth.login.login import ZitadelLoginHook
from zitadel_auth.logout.logout import ZitadelLogoutReceiver
from zitadel_auth.permission.permission import ZitadelDecider, ZitadelQuestion
from zitadel_auth.port.port import ZitadelCache, ZitadelClock, ZitadelLocker, ZitadelQuota
from zitadel_auth.port.transport import Headers, Request
from zitadel_auth.proof.signature import ZitadelProofChecker, ZitadelProofSender
from zitadel_auth.session.session import ZitadelUserSession, ZitadelUserSessionSource
from zitadel_auth.session.sources import (
    ZitadelSessionIndex,
    ZitadelUserSessionRecord,
    ZitadelUserSessionStore,
)
from zitadel_auth.testkit.fakes import fake_user
from zitadel_auth.token.token import ZitadelTokenSource


@dataclass(frozen=True)
class ZitadelContractCase:
    name: str
    run: Callable[[], None]


def expect_equal(actual: object, expected: object, what: str) -> None:
    if actual != expected:
        raise AssertionError(f"{what}: expected {expected}, got {actual}")


def _check(passed: bool, what: str) -> None:
    if not passed:
        raise AssertionError(what)


def _refused(work: Callable[[], object]) -> str | None:
    """None when it passes, the code when it refuses, and "" for another error."""
    try:
        work()
        return None
    except ZitadelAuthError as error:
        return str(error.code)
    except Exception:
        return ""


def _unique(name: str) -> str:
    return f"contract:{uuid.uuid4()}:{name}"


def _one(name: str, run: Callable[[], None]) -> list[ZitadelContractCase]:
    return [ZitadelContractCase(name, run)]


def cache_contract(create: Callable[[], ZitadelCache]) -> list[ZitadelContractCase]:
    def missing() -> None:
        _check(create().get(_unique("missing")) is None, "a missing key")

    def expires() -> None:
        cache, key = create(), _unique("value")
        cache.put(key, "v", 1)
        _check(cache.get(key) == "v", "the value is lost")
        time.sleep(1.1)
        _check(cache.get(key) is None, "the value does not expire")

    def one_add() -> None:
        cache, key = create(), _unique("add")
        with ThreadPoolExecutor(32) as pool:
            added = list(pool.map(lambda _: cache.add_if_absent(key, 60), range(1000)))
        _check(added.count(True) == 1, "not exactly one add won")

    def limit_of_parallel_adds() -> None:
        cache, quota = create(), ZitadelQuota(_unique("owner"), 10)
        with ThreadPoolExecutor(32) as pool:
            outcomes = list(
                pool.map(lambda _: cache.add_within_limit(_unique("key"), 60, quota), range(100))
            )
        _check(outcomes.count("added") == 10, "not exactly the limit")
        _check(outcomes.count("over_limit") == 90, "not over the limit")

    def present_at_limit() -> None:
        cache, key = create(), _unique("key")
        quota = ZitadelQuota(_unique("owner"), 1)
        _check(cache.add_within_limit(key, 60, quota) == "added", "not added")
        _check(cache.add_within_limit(key, 60, quota) == "present", "a repeat is not found")
        _check(
            cache.add_within_limit(_unique("key"), 60, quota) == "over_limit",
            "the limit does not hold",
        )
        _check(cache.add_within_limit(key, 60, quota) == "present", "a used key was removed")
        other = ZitadelQuota(_unique("owner"), 1)
        _check(
            cache.add_within_limit(_unique("key"), 60, other) == "added",
            "another owner is refused",
        )

    def expired_key() -> None:
        cache, quota = create(), ZitadelQuota(_unique("owner"), 1)
        cache.add_within_limit(_unique("key"), 1, quota)
        time.sleep(1.1)
        _check(cache.add_within_limit(_unique("key"), 1, quota) == "added", "no room")

    return [
        ZitadelContractCase("does not find a missing key", missing),
        ZitadelContractCase("gives a value until it expires", expires),
        ZitadelContractCase("lets one of 1,000 parallel adds win", one_add),
        ZitadelContractCase(
            "adds exactly the limit of 100 parallel keys of one owner", limit_of_parallel_adds
        ),
        ZitadelContractCase(
            "finds a present key at the limit and keeps other owners free", present_at_limit
        ),
        ZitadelContractCase("does not count an expired key", expired_key),
    ]


def locker_contract(create: Callable[[], ZitadelLocker]) -> list[ZitadelContractCase]:
    def alone() -> None:
        locker, key = create(), _unique("lock")
        counts = {"running": 0, "most": 0, "ran": 0}

        def job(_: int) -> None:
            with locker.lock(key, lease_seconds=60, wait_seconds=60):
                counts["running"] += 1
                counts["most"] = max(counts["most"], counts["running"])
                time.sleep(0)
                counts["ran"] += 1
                counts["running"] -= 1

        with ThreadPoolExecutor(16) as pool:
            list(pool.map(job, range(200)))
        _check(counts["most"] == 1, "two jobs ran at once")
        _check(counts["ran"] == 200, "a job did not run")

    def keeps_error() -> None:
        wanted = RuntimeError("job failed")
        found: BaseException | None = None
        try:
            with create().lock(_unique("lock"), lease_seconds=60, wait_seconds=60):
                raise wanted
        except RuntimeError as error:
            found = error
        _check(found is wanted, "the error of the job is lost")

    return [
        ZitadelContractCase("runs every job and never two at once", alone),
        ZitadelContractCase("keeps the error of the job", keeps_error),
    ]


def _verifies(
    algorithm: ZitadelAlgorithm, key: ZitadelPublicKey, data: bytes, signature: bytes
) -> None:
    _check(algorithm.name not in ("", "none"), "the name")
    _check(algorithm.verify(key, data, signature), "a valid signature is refused")
    changed = bytearray(signature)
    changed[len(changed) // 2] ^= 1
    _check(not algorithm.verify(key, data, bytes(changed)), "a changed signature passes")
    _check(not algorithm.verify(key, data + b"x", signature), "changed data passes")
    _check(not algorithm.verify(key, data, b""), "an empty signature passes")


def algorithm_contract(
    algorithm: ZitadelAlgorithm, key: ZitadelPublicKey, data: bytes, signature: bytes
) -> list[ZitadelContractCase]:
    return _one(
        "accepts only the signature of the data",
        lambda: _verifies(algorithm, key, data, signature),
    )


def signer_contract(create: Callable[[], ZitadelSigner]) -> list[ZitadelContractCase]:
    def run() -> None:
        signer = create()
        data = b"header.payload"
        signature = signer.sign(data)
        key = signer.public_key()
        found = next((a for a in STANDARD_ALGORITHMS if a.name == key.algorithm), None)
        if found is None:
            raise AssertionError(f"unknown algorithm {key.algorithm}")
        _verifies(found, key, data, signature)

    return _one("signs what its public key verifies", run)


def decrypter_contract(
    create: Callable[[], ZitadelDecrypter], jwe: str, plaintext: str
) -> list[ZitadelContractCase]:
    def run() -> None:
        decrypter = create()
        _check(decrypter.decrypt(jwe) == plaintext, "another text")
        at = jwe.rfind(".") + 3
        changed = f"{jwe[:at]}{'B' if jwe[at] == 'A' else 'A'}{jwe[at + 1 :]}"
        for bad in (changed, "a.b.c.d.e", ""):
            _check(
                _refused(partial(decrypter.decrypt, bad)) is not None,
                "a changed token opens",
            )

    return _one("opens its token and no changed one", run)


def credential_contract(
    create: Callable[[], ZitadelCredential],
) -> list[ZitadelContractCase]:
    def run() -> None:
        credential = create()
        url = "https://id.example.com/oauth/v2/token"
        body = {"grant_type": "client_credentials"}
        headers: dict[str, str] = {}
        for _ in range(2):
            out = credential.authenticate(ZitadelTokenRequest(url, headers, body))
            _check(out.url == url and "grant_type" in dict(out.pairs()), "the request is lost")
            _check(len(body) == 1 and not headers, "the input is changed")

    return _one("adds its proof and never changes its input", run)


def proof_sender_contract(
    create: Callable[[], ZitadelProofSender],
) -> list[ZitadelContractCase]:
    def run() -> None:
        url = "https://api.example.com/orders?page=1"
        request = Request(url, "POST", Headers(), b'{"a":1}')
        before = list(request.headers)
        out = create().prove(request, ZitadelAccessToken("access"), "nonce")
        _check(out.method == "POST" and out.url == url, "the request is changed")
        _check(list(out.headers) != before, "no proof is added")
        _check(out.body == b'{"a":1}', "the body is lost")

    return _one("adds a proof and keeps the request", run)


def proof_checker_contract(
    create: Callable[[], ZitadelProofChecker],
    claims: Mapping[str, Any],
    proven: Callable[[], Request],
) -> list[ZitadelContractCase]:
    def run() -> None:
        checker = create()
        checker.check(proven(), claims)
        first = proven()
        changed = Request(first.url, "DELETE", first.headers, first.body)
        for request in (changed, Request("https://api.example.com/")):
            code = _refused(partial(checker.check, request, claims))
            _check(bool(code), "a request passes or fails without a code")

    return _one("accepts only a valid proof", run)


def authorize_step_contract(
    create: Callable[[], ZitadelAuthorizeStep],
) -> list[ZitadelContractCase]:
    def run() -> None:
        step = create()
        out = step.prepare(ZitadelAuthorizeRequest(params=(("client_id", "app"),)))
        _check(("client_id", "app") in out.params, "a parameter is lost")
        step.accept(
            ZitadelAuthorizeAnswer(
                params={"code": ["c"], "state": [out.state or ""]},
                state=out.state or "",
                nonce=out.nonce or "",
                verifier=out.verifier or "",
                issuer="https://id.example.com",
            )
        )

    return _one("accepts its own answer and keeps parameters", run)


def grant_contract(create: Callable[[], ZitadelGrant]) -> list[ZitadelContractCase]:
    def run() -> None:
        grant = create()
        for _ in range(2):
            params = dict(grant.parameters())
            _check(bool(params.get("grant_type")), "no grant_type")
            for name in ("client_id", "client_secret", "client_assertion"):
                _check(name not in params, f"the credential adds {name}, and the grant does not")

    return _one("names its grant type and no client", run)


def token_source_contract(
    create: Callable[[], ZitadelTokenSource],
) -> list[ZitadelContractCase]:
    def run() -> None:
        source = create()
        for _ in range(2):
            _check(source.token().reveal() != "", "no token")

    return _one("gives a token each time", run)


def login_hook_contract(create: Callable[[], ZitadelLoginHook]) -> list[ZitadelContractCase]:
    def run() -> None:
        hook = create()
        session = fake_user()
        out: list[ZitadelUserSession] = []
        code = _refused(lambda: out.append(hook.after_login(session)))
        if code is None:
            _check(out[0].user_id == session.user_id and out[0].id == session.id, "another session")
        else:
            _check(code != "", "a refusal has a code, such as login_refused")

    return _one("keeps the user or refuses with a code", run)


def _with_cookies(cookies: Sequence[str]) -> Request:
    pairs = [c.split(";")[0] for c in cookies]
    header = "; ".join(p for p in pairs if not p.endswith("="))
    return Request("https://app.example.com/", headers=Headers({"cookie": header}))


def session_source_contract(
    create: Callable[[], ZitadelUserSessionSource],
) -> list[ZitadelContractCase]:
    def run() -> None:
        source = create()
        _check(source.load(_with_cookies([])) is None, "a session without a cookie")
        user = fake_user()
        cookies = source.save(user)
        _check(len(cookies) > 0, "no cookie")
        for cookie in cookies:
            lower = f"{cookie.lower()};"
            _check("; httponly" in lower and "; path=/;" in lower, "cookie attributes")
            _check("; domain=" not in lower, "a cookie for a domain")
        loaded = source.load(_with_cookies(cookies))
        if loaded is None or loaded.user_id != user.user_id:
            raise AssertionError("the session is not loaded")
        ended = source.end(loaded)
        _check(any("max-age=0" in c.lower() for c in ended), "the cookie is not cleared")

    return _one("saves, loads and ends a session", run)


def _record(id: str) -> ZitadelUserSessionRecord:
    return ZitadelUserSessionRecord(
        id=_unique(id),
        user_id=_unique("user"),
        server_session_id=_unique(f"sid-{id}"),
        data="sealed",
        expires_at=time.time() + 3600,
    )


def session_store_contract(
    create: Callable[[], ZitadelUserSessionStore],
) -> list[ZitadelContractCase]:
    def run() -> None:
        store = create()
        first = _record("one")
        _check(store.read(first.id) is None, "a record that was never created")
        _check(not store.update_if_present(first), "updated a missing record")
        store.create(first)
        found = store.read(first.id)
        _check(
            found is not None and found.user_id == first.user_id and found.data == "sealed",
            "the record is lost",
        )
        _check(store.update_if_present(replace(first, data="renewed")), "no update")
        again = store.read(first.id)
        _check(again is not None and again.data == "renewed", "the update is lost")
        store.delete(first.id)
        store.delete(first.id)
        _check(not store.update_if_present(first), "updated a deleted session")
        _check(store.read(first.id) is None, "the session is back")

    return _one("never brings a deleted session back", run)


class ZitadelIndexedStore(ZitadelUserSessionStore, ZitadelSessionIndex, Protocol):
    pass


def session_index_contract(
    create: Callable[[], ZitadelIndexedStore],
) -> list[ZitadelContractCase]:
    def run() -> None:
        store = create()
        first = _record("one")
        second = replace(_record("two"), user_id=first.user_id)
        other = _record("other")
        records = (first, second, other)
        for each in records:
            store.create(each)

        def left() -> str:
            return "".join("0" if store.read(r.id) is None else "1" for r in records)

        store.delete_by_server_session(first.server_session_id or "")
        _check(left() == "011", "by server session")
        store.delete_by_user(first.user_id)
        _check(left() == "001", "by user")
        store.delete_by_user(_unique("nobody"))

    return _one("deletes by server session and by user", run)


def logout_receiver_contract(
    create: Callable[[], ZitadelLogoutReceiver],
) -> list[ZitadelContractCase]:
    def run() -> None:
        receiver = create()
        url = "https://app.example.com/auth/backchannel-logout"

        def form(body: str) -> Request:
            kind = Headers({"content-type": "application/x-www-form-urlencoded"})
            return Request(url, "POST", kind, body.encode())

        requests = (
            Request(url),
            form(""),
            form("logout_token=nonsense"),
            form("logout_token=eyJhbGciOiJub25lIn0.e30."),
        )
        for request in requests:
            _check(receiver.receive(request).status >= 400, "accepted")

    return _one("refuses what is not a logout message", run)


def token_verifier_contract(
    create: Callable[[], ZitadelTokenVerifier],
    valid: ZitadelAccessToken,
    want: ZitadelExpectation,
) -> list[ZitadelContractCase]:
    def run() -> None:
        verifier = create()
        _check(str(verifier.verify(valid, want).id) != "", "no principal")
        other = replace(want, audiences=("https://another.example.com",))
        _check(
            _refused(lambda: verifier.verify(valid, other)) is not None,
            "a token for another audience passes",
        )
        code = _refused(lambda: verifier.verify(ZitadelAccessToken("nonsense"), want))
        _check(bool(code), "nonsense passes or fails without a code")

    return _one("accepts a token for its audience only", run)


def decider_contract(
    create: Callable[[], ZitadelDecider], questions: Sequence[ZitadelQuestion]
) -> list[ZitadelContractCase]:
    def run() -> None:
        decider = create()
        _check(len(decider.decide([])) == 0, "an answer without a question")
        first = list(decider.decide(questions))
        _check(len(first) == len(questions), "not one answer for each question")
        _check(list(decider.decide(questions)) == first, "changes")

    return _one("answers each question the same way each time", run)


def guard_contract(create: Callable[[], ZitadelGuard]) -> list[ZitadelContractCase]:
    def run() -> None:
        guard = create()
        for method in ("GET", "POST"):
            result = guard.decide(Request("https://app.example.com/private", method))
            _check(not isinstance(result, ZitadelProceed), f"{method} passes without a caller")

    return _one("lets no request pass without a caller", run)


def dialect_contract(create: Callable[[], ZitadelDialect]) -> list[ZitadelContractCase]:
    def run() -> None:
        dialect = create()
        token = ZitadelAccessToken("t")
        _check(str(dialect.principal({"sub": "ada"}, token).id) == "ada", "another caller")
        _check(
            _refused(lambda: dialect.principal({}, token)) is not None,
            "claims without sub give a caller",
        )
        _check(all(str(s) != "" for s in dialect.scopes(None, None, [])), "an empty scope")

    return _one("reads the caller of the claims", run)


def clock_contract(create: Callable[[], ZitadelClock]) -> list[ZitadelContractCase]:
    def run() -> None:
        clock = create()
        first = clock.now()
        time.sleep(0.005)
        _check(clock.now() >= first, "the time goes back")

    return _one("never goes back", run)
