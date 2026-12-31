from __future__ import annotations

import logging
from typing import Any

import pytest
from helpers import bearer, get

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.authorize.authorize import ZitadelAssurance
from zitadel_auth.dialect.dialect import ZitadelExpectation, ZitadelV4Dialect
from zitadel_auth.failure.failure import ZitadelAuthError, ZitadelChallenge, ZitadelProblem
from zitadel_auth.guard.guard import (
    ZitadelProceed,
    ZitadelRefuse,
    allows,
    bearer_token,
    open_session,
    refusal,
    refuse,
    secured,
    with_session_cookies,
    wrap,
)
from zitadel_auth.guard.guards import (
    ZitadelAssuranceGuard,
    ZitadelGuardParts,
    ZitadelRejectGuard,
)
from zitadel_auth.identifier.identifier import ZitadelRole
from zitadel_auth.permission.permission import (
    ZitadelAnswer,
    ZitadelPermissions,
    ZitadelRoleDecider,
    ZitadelScopeDecider,
)
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.resource.resource import ZitadelProtectedResource
from zitadel_auth.session.session import ZitadelSessions, ZitadelUserSession
from zitadel_auth.testkit.fakes import ZitadelFakeUser, ZitadelFixedClock

_ERRORS_DATA = {
    "codes": [
        {
            "code": "assurance_required",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "The login is too weak or too old for the rule (RFC 9470). The rule needs "
            "mfa, an acr value, or a login that is newer than maxAgeSeconds. For mfa, "
            "the acr of the login must be one of mfaAcrValues, or the amr claim must "
            "contain mfa (RFC 8176)",
            "guard": {"status": 401, "challenge": "insufficient_user_authentication"},
        },
        {
            "code": "callback_invalid",
            "temporary": False,
            "httpStatus": 400,
            "meaning": "The login answer does not match a login attempt: unknown or used state, "
            "an attempt older than 10 minutes, or no code",
            "guard": {"status": 400},
        },
        {
            "code": "config_invalid",
            "temporary": False,
            "httpStatus": 500,
            "meaning": "A setting or a part is wrong or missing, or a question about an object "
            "has no decider. field names the value",
            "guard": {"status": 500},
        },
        {
            "code": "credential_failed",
            "temporary": True,
            "httpStatus": 503,
            "meaning": "A signer or a key service of the application failed, so the library "
            "cannot prove the identity of the application",
            "guard": {"status": 503, "retryAfterSeconds": 5},
        },
        {
            "code": "issuer_mismatch",
            "temporary": False,
            "httpStatus": 400,
            "meaning": "The metadata or the login answer names another issuer (RFC 9207)",
            "guard": {"status": 400},
        },
        {
            "code": "issuer_not_allowed",
            "temporary": False,
            "httpStatus": 500,
            "meaning": "An MCP server names a login server that the application does not accept",
            "guard": {"status": 500},
        },
        {
            "code": "login_refused",
            "temporary": False,
            "httpStatus": 403,
            "meaning": "ZITADEL refused the login, such as with access_denied or invalid_scope, "
            "or the login hook refused it",
            "guard": {"status": 403},
        },
        {
            "code": "login_required",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "There is no session, or it ended. loginUrl starts a new login",
            "guard": {"status": 401},
        },
        {
            "code": "permission_missing",
            "temporary": False,
            "httpStatus": 403,
            "meaning": "The caller lacks a scope, a role or a team, the caller is of the wrong "
            "kind, or the decider said no",
            "guard": {"status": 403, "challenge": "insufficient_scope"},
        },
        {
            "code": "proof_invalid",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "A DPoP proof or an HTTP signature does not match the token or the request",
            "guard": {"status": 401},
        },
        {
            "code": "proof_limit_reached",
            "temporary": True,
            "httpStatus": 429,
            "meaning": "One user and client hold too many unexpired proofs",
            "guard": {"status": 429, "retryAfterSeconds": 5},
        },
        {
            "code": "proof_repeated",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "A proof or a message was already used",
            "guard": {"status": 401},
        },
        {
            "code": "renewal_refused",
            "temporary": False,
            "httpStatus": 500,
            "meaning": "ZITADEL refused the renewal of a session. ZITADEL v4 sends "
            "invalid_request for this, and the library treats it like invalid_grant",
            "guard": {"status": 500},
        },
        {
            "code": "server_refused",
            "temporary": False,
            "httpStatus": 502,
            "meaning": "The server refused a standard that the application uses, such as PAR or a "
            "client credential, or its metadata lacks a required address. The library "
            "never retries with less security",
            "guard": {"status": 502},
        },
        {
            "code": "server_unavailable",
            "temporary": True,
            "httpStatus": 503,
            "meaning": "The server did not answer in time, the network failed, or the server "
            "answered 429 or 5xx",
            "guard": {"status": 503, "retryAfterSeconds": 5},
        },
        {
            "code": "session_too_large",
            "temporary": False,
            "httpStatus": 500,
            "meaning": "The sealed session is larger than a browser accepts in a cookie. The "
            "application must keep the session in a store with ZitadelStoredSession",
            "guard": {"status": 500},
        },
        {
            "code": "store_unavailable",
            "temporary": True,
            "httpStatus": 503,
            "meaning": "The session store, the cache or the locker failed",
            "guard": {"status": 503, "retryAfterSeconds": 5},
        },
        {
            "code": "token_expired",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "The token is no longer valid in time, also after leeway",
            "guard": {"status": 401, "challenge": "invalid_token"},
        },
        {
            "code": "token_invalid",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "The signature, the issuer, the audience, the kind or the algorithm of the "
            "token is wrong, or the token cannot be opened",
            "guard": {"status": 401, "challenge": "invalid_token"},
        },
        {
            "code": "try_again",
            "temporary": True,
            "httpStatus": 503,
            "meaning": "Another worker renews the same session at this moment, or the rule of "
            "FR-028 applies after a refused renewal. The same request can work a "
            "moment later",
            "guard": {"status": 503, "retryAfterSeconds": 5},
        },
        {
            "code": "webhook_invalid",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "The signature or the time of a webhook from ZITADEL is wrong",
            "guard": {"status": 401},
        },
    ]
}


class _Fixed:
    def __init__(self, result: Any) -> None:
        self._result = result

    def decide(self, request: Request, context: Any = None) -> Any:
        return self._result


def _serve(guard: Any, request: Request) -> Response:
    return wrap(guard, lambda r, c: Response(299))(request)


def test_WritesOneLineWithTheCodeAndNoToken(caplog: pytest.LogCaptureFixture) -> None:
    caplog.set_level(logging.INFO, logger="zitadel_auth")
    secret = "opaque-secret-value"
    request = Request(
        "https://app.example.com/api", "GET", Headers([("authorization", f"Bearer {secret}")])
    )
    response = _serve(_Fixed(refuse(401, "token_invalid")), request)
    lines = [r.getMessage() for r in caplog.records if r.name == "zitadel_auth"]
    assert response.status == 401
    assert lines == ["zitadel_auth: refused token_invalid (401)"]
    assert all(secret not in r.getMessage() for r in caplog.records)


class _Failing:
    """A session source and a token verifier that fail."""

    def __init__(self, error: ZitadelAuthError | None) -> None:
        self.error = error
        self.hosted = None

    def open(self, request: Request) -> Any:
        assert self.error
        raise self.error

    def verify(self, token: Any, expectation: Any) -> Any:
        if self.error:
            raise self.error
        return ZitadelV4Dialect().principal(ZitadelFakeUser("ada").claims())


def _parts(**given: Any) -> ZitadelGuardParts:
    auth = ZitadelAuth(_config())
    values: dict[str, Any] = {
        "dialect": auth.dialect,
        "verifier": _Failing(None),
        "permissions": ZitadelPermissions(),
        "clock": ZitadelFixedClock(),
    }
    return ZitadelGuardParts(**{**values, **given})


def _config() -> Any:
    from zitadel_auth.config.config import ZitadelAuthConfig

    return ZitadelAuthConfig(issuer="https://id.example.com", client_id="app")


@pytest.mark.parametrize(
    ("result", "status"),
    [
        pytest.param(ZitadelProceed(kind="nothing"), 500, id="without a kind"),
        pytest.param(ZitadelProceed(), 299, id="that proceeds"),
        pytest.param(
            refuse(403, "permission_missing", headers=[("x-a", "b")]), 403, id="that refuses"
        ),
        pytest.param(refuse(200, "permission_missing"), 500, id="that refuses with 200"),
        pytest.param(
            ZitadelRefuse(503, "try_again", problem=ZitadelProblem(title="try_again", status=503)),
            503,
            id="with problem details",
        ),
        pytest.param(
            ZitadelRefuse(409, "try_again", problem=ZitadelProblem(title="try_again", status=409)),
            409,
            id="with problem details at 409 (python only)",
        ),
    ],
)
def test_WritesAResult(result: Any, status: int) -> None:
    assert _serve(_Fixed(result), get("/")).status == status


def test_WritesTheStatusOfEachErrorCode() -> None:
    for case in _ERRORS_DATA["codes"]:
        _check_code(case["code"], case["guard"])


def _check_code(code: str, want: Any) -> None:
    response = _serve(_Fixed(refusal(ZitadelAuthError(code))), get("/"))
    retry = want.get("retryAfterSeconds")
    assert response.status == want["status"], code
    assert response.headers.get("retry-after") == (str(retry) if retry else None), code
    if not want.get("challenge"):
        return
    response = _serve(_challenging(code), bearer("at"))
    assert response.status == want["status"], code
    assert f'error="{want["challenge"]}"' in (response.headers.get("www-authenticate") or "")


def _challenging(code: str) -> Any:
    """A guard that refuses with this code and a challenge."""
    if code == "assurance_required":
        user = ZitadelV4Dialect().principal(ZitadelFakeUser("ada").claims())
        return ZitadelAssuranceGuard(
            _Fixed(ZitadelProceed(user)), _parts(), ZitadelAssurance(mfa=True)
        )
    error = None if code == "permission_missing" else ZitadelAuthError(code)
    return ZitadelProtectedResource(
        "https://api.example.com",
        issuer="https://id.example.com",
        verifier=_Failing(error),
        scopes=("orders",),
    ).guard()


def test_ReadsTheTokenOfALowerCaseScheme() -> None:
    request = Request("https://a.example.com/", "GET", Headers({"authorization": "bearer abc"}))
    token = bearer_token(request)
    assert token is not None and token.reveal() == "abc"


@pytest.mark.parametrize(
    "value",
    [
        pytest.param("Bearer", id='"Bearer"'),
        pytest.param("Bearer a b", id='"Bearer a b"'),
        pytest.param("Bearer a,b", id='"Bearer a,b"'),
        pytest.param("Bearer ", id='"Bearer " (python only)'),
    ],
)
def test_RefusesTheHeader(value: str) -> None:
    with pytest.raises(ZitadelAuthError):
        bearer_token(Request("https://a.example.com/", "GET", Headers({"authorization": value})))


def test_IgnoresAnotherScheme() -> None:
    request = Request("https://a.example.com/", "GET", Headers({"authorization": "Basic abc"}))
    assert bearer_token(request) is None


def test_RefusesATokenInTheQuery() -> None:
    request = Request(
        "https://a.example.com/?access_token=x", "GET", Headers({"authorization": "Bearer abc"})
    )
    with pytest.raises(ZitadelAuthError, match="token_invalid"):
        bearer_token(request)


def test_RefusesToBuildForServicesWithoutAnExpectation() -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelRejectGuard(_parts(), callers=("service",))


@pytest.mark.parametrize(
    "options",
    [
        pytest.param({"callers": ()}, id="without callers"),
        pytest.param(
            {"expectation": ZitadelExpectation("", ())},
            id="with an expectation without audiences",
        ),
    ],
)
def test_RefusesToBuild(options: dict) -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelRejectGuard(_parts(), **options)  # type: ignore[arg-type]


def test_ChallengesACallerWithoutAVerifier() -> None:
    response = _serve(ZitadelRejectGuard(_parts(verifier=None)), get("/"))
    assert response.status == 401
    assert (response.headers.get("www-authenticate") or "").startswith("Bearer")


def test_WritesAnEmpty403() -> None:
    response = refuse(403, "permission_missing").to_response()
    assert response.status == 403 and response.body == b""


def test_LeavesATokenOfTheDPoPSchemeAlone() -> None:
    request = Request("https://a.example.com/", "GET", Headers({"authorization": "DPoP at"}))
    assert bearer_token(request) is None


def test_AddsThemToTheAnswerOfTheHandler() -> None:
    guard = _Fixed(ZitadelProceed(headers=Headers({"dpop-nonce": "n"})))
    response = _serve(guard, get("/"))
    assert response.status == 299 and response.headers.get("dpop-nonce") == "n"


def test_LeavesOutASessionCookieThatTheHandlerWroteItself() -> None:
    written = Response(200, Headers({"set-cookie": "a=; Max-Age=0"}))
    merged = with_session_cookies(written, ["a=renewed; Path=/", "b=1; Path=/"])
    assert merged.headers.get_all("set-cookie") == ["a=; Max-Age=0", "b=1; Path=/"]


def test_WritesSeveralChallengesOfARefusal() -> None:
    challenges = [ZitadelChallenge(), ZitadelChallenge(scheme="DPoP")]
    refused = refuse(401, "login_required", challenge=challenges)
    assert refused.to_response().headers.get_all("www-authenticate") == ["Bearer", "DPoP"]


@pytest.mark.parametrize(
    ("host", "secure"),
    [
        pytest.param("app.example.com", True, id="app.example.com"),
        pytest.param("localhost.evil.example", True, id="localhost.evil.example"),
        pytest.param("10.0.0.2:8080", True, id="10.0.0.2:8080"),
        pytest.param("localhost:3000", False, id="localhost:3000"),
        pytest.param("127.0.0.1", False, id="127.0.0.1"),
        pytest.param("[::1]:8080", False, id="[::1]:8080"),
        pytest.param("app.localhost", False, id="app.localhost"),
    ],
)
def test_OnHost(host: str, secure: bool) -> None:
    given = ["a=1"]
    found = secured(Request(f"http://{host}/"), given)
    assert found == ["a=1; Secure" if secure else "a=1"] and given == ["a=1"]


def test_DoesNotAddTheAttributeTwice() -> None:
    cookie = "a=1; Path=/; secure"
    assert secured(Request("https://app.example.com/"), [cookie]) == [cookie]


class _CountingSource:
    def __init__(self) -> None:
        self.loads = 0

    def load(self, request: Request) -> None:
        self.loads += 1

    def save(self, session: ZitadelUserSession) -> list[str]:
        return []

    def end(self, session: ZitadelUserSession) -> list[str]:
        return []


def test_DoesNotGiveOneInstanceTheSessionThatAnotherOpened() -> None:
    sources = [_CountingSource(), _CountingSource()]
    first, second = (ZitadelSessions(source=source) for source in sources)
    request = Request("https://app.example.com/")
    for sessions in (first, second, first):
        open_session(sessions, request)
    assert [source.loads for source in sources] == [1, 1]


class _Decides:
    """A custom decider that answers roles with one outcome, or fails."""

    answers = ("role",)

    def __init__(self, outcome: bool | Exception) -> None:
        self.outcome = outcome

    def decide(self, questions: list[Any]) -> list[ZitadelAnswer]:
        if isinstance(self.outcome, Exception):
            raise self.outcome
        return [ZitadelAnswer(allowed=self.outcome is True) for _ in questions]


_ADA = ZitadelV4Dialect().principal(ZitadelFakeUser("ada").claims())
_ADMIN = [ZitadelRole("admin")]


def _permissions(outcome: bool | Exception) -> ZitadelPermissions:
    return ZitadelPermissions([_Decides(outcome), ZitadelRoleDecider(), ZitadelScopeDecider()])


def test_AllowsAHolderWhenTheDeciderAllows() -> None:
    assert allows(_permissions(True), _ADA, _ADMIN) is True


def test_AllowsNothingToAskWithoutAQuestion() -> None:
    assert allows(_permissions(False), _ADA, []) is True


def test_RefusesWhenTheDeciderRefuses() -> None:
    assert allows(_permissions(False), _ADA, _ADMIN) is False


def test_DeniesWhenTheDeciderFailsAndTheFailureIsNotTemporary() -> None:
    assert allows(_permissions(RuntimeError("boom")), _ADA, _ADMIN) is False


def test_ThrowsATemporaryFailureOfTheDeciderToBeAnsweredAsARefusal() -> None:
    with pytest.raises(ZitadelAuthError) as failure:
        allows(_permissions(ZitadelAuthError("server_unavailable")), _ADA, _ADMIN)
    assert failure.value.temporary is True
