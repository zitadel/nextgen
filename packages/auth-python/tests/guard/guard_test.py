from __future__ import annotations

from typing import Any

import pytest
from helpers import bearer, get
from vectors import load

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.authorize.authorize import ZitadelAssurance
from zitadel_auth.dialect.dialect import ZitadelExpectation, ZitadelV4Dialect
from zitadel_auth.failure.failure import ZitadelAuthError, ZitadelProblem
from zitadel_auth.guard.guard import (
    ZitadelProceed,
    ZitadelRefuse,
    bearer_token,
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
from zitadel_auth.permission.permission import ZitadelPermissions
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.resource.resource import ZitadelProtectedResource
from zitadel_auth.testkit.fakes import ZitadelFakeUser, ZitadelFixedClock


class _Fixed:
    def __init__(self, result: Any) -> None:
        self._result = result

    def decide(self, request: Request, context: Any = None) -> Any:
        return self._result


def _serve(guard: Any, request: Request) -> Response:
    return wrap(guard, lambda r, c: Response(299))(request)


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


def test_Results() -> None:
    cases: list[tuple[Any, int]] = [
        (ZitadelProceed(kind="nothing"), 500),
        (ZitadelProceed(), 299),
        (refuse(403, "permission_missing", headers=[("x-a", "b")]), 403),
        (refuse(200, "permission_missing"), 500),
        (
            ZitadelRefuse(409, "try_again", problem=ZitadelProblem(title="try_again", status=409)),
            409,
        ),
    ]
    for result, status in cases:
        assert _serve(_Fixed(result), get("/")).status == status
    for case in load("errors")["codes"]:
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


def test_BearerToken() -> None:
    def read(value: str) -> Any:
        return bearer_token(
            Request("https://a.example.com/", "GET", Headers({"authorization": value}))
        )

    token = read("bearer abc")
    assert token is not None and token.reveal() == "abc"
    for header in ("Bearer ", "Bearer a b", "Bearer a,b"):
        with pytest.raises(ZitadelAuthError):
            read(header)
    assert read("Basic abc") is None


def test_RejectConfiguration() -> None:
    for options in (
        {"callers": ("service",)},
        {"callers": ()},
        {"expectation": ZitadelExpectation("", ())},
    ):
        with pytest.raises(ZitadelAuthError, match="config_invalid"):
            ZitadelRejectGuard(_parts(), **options)  # type: ignore[arg-type]
    guard = ZitadelRejectGuard(_parts())
    response = _serve(guard, get("/"))
    assert response.status == 401
    assert (response.headers.get("www-authenticate") or "").startswith("Bearer")


def test_ARefusalHasNoBodyWithoutProblemDetails() -> None:
    response = refuse(403, "permission_missing").to_response()
    assert response.status == 403 and response.body == b""


def test_ABearerTokenIsNotADPoPToken() -> None:
    request = Request("https://a.example.com/", "GET", Headers({"authorization": "DPoP at"}))
    assert bearer_token(request) is None


def test_AResultThatPassesCanAddHeaders() -> None:
    guard = _Fixed(ZitadelProceed(headers=Headers({"dpop-nonce": "n"})))
    response = _serve(guard, get("/"))
    assert response.status == 299 and response.headers.get("dpop-nonce") == "n"
    # A cookie that the handler wrote wins by its name.
    written = Response(200, Headers({"set-cookie": "s=; Max-Age=0"}))
    merged = with_session_cookies(written, ["s=renewed", "other=1"])
    assert merged.headers.get_all("set-cookie") == ["s=; Max-Age=0", "other=1"]


@pytest.mark.parametrize(
    ("host", "secure"),
    [
        ("app.example.com", True),
        ("localhost.evil.example", True),
        ("10.0.0.2:8080", True),
        ("localhost:3000", False),
        ("127.0.0.1", False),
        ("[::1]:8080", False),
        ("app.localhost", False),
    ],
)
def test_CookiesAreSecureExceptOnTheOwnMachine(host: str, secure: bool) -> None:
    given = ["a=1"]
    found = secured(Request(f"http://{host}/"), given)
    assert found == ["a=1; Secure" if secure else "a=1"] and given == ["a=1"]
