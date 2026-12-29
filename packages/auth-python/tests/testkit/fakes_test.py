import pytest

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.dialect.dialect import ZitadelV4Dialect
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.jose.jose import ZitadelJwt
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.transport import Request, Response
from zitadel_auth.testkit.fakes import (
    ZitadelFakeUser,
    ZitadelFixedClock,
    ZitadelFixedRandom,
    ZitadelScriptedTransport,
    fake_user,
)
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer, fake_opaque_token


def _session(user: ZitadelFakeUser, method: str = "GET", path: str = "/"):
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    request = user.request(method, path, issuer.clock)
    return auth, auth.sessions.open(request).session, request


def test_MovesTheClock() -> None:
    clock = ZitadelFixedClock(0)
    clock.advance(5)
    assert clock.now() == 5


def test_BreaksTheNextCallsAndRepeatsKnownBytes() -> None:
    transport = ZitadelScriptedTransport(lambda request, timeout: Response(200))
    transport.fail_next(1)
    with pytest.raises(OSError, match="scripted"):
        transport(Request("https://id.example.com/"), 1)
    assert transport(Request("https://id.example.com/"), 1).status == 200
    assert ZitadelFixedRandom(bytes([1, 2]))(3) == bytes([1, 2, 1])


def test_PutsTheUserInItsRequest() -> None:
    _, session, _ = _session(ZitadelFakeUser("ada").in_team("acme").with_mfa())
    assert session is not None
    assert (session.user_id, session.team) == ("ada", "acme")
    assert ZitadelV4Dialect().principal(session.claims, None).amr == ("mfa",)


def test_MakesAUserAndAnOpaqueToken() -> None:
    assert fake_user().tokens.access_token.reveal() == "fake-access-token"
    assert not ZitadelJwt.looks_like(fake_opaque_token().reveal())


def test_GivesAFakeUserASessionAndAToken() -> None:
    ada = ZitadelFakeUser("ada").with_role(ZitadelRole("admin")).with_scope(ZitadelScope("s"))
    _, session, _ = _session(ada.in_team("t"))
    assert session is not None and session.user_id == "ada"
    issuer = ZitadelFakeIssuer()
    token = issuer.token({**ada.as_service().claims(), "aud": ["a"]})
    claims = ZitadelJwt(clock=issuer.clock).verify(token, lambda kid: [issuer.public_key()])
    assert claims["sub"] == "ada" and claims["client_id"] == "ada"
    assert claims["aud"] == ["a"] and claims["scope"] == "s"


def test_GivesTheRequestOfAUser() -> None:
    _, session, request = _session(ZitadelFakeUser("ada").with_mfa(), path="/x")
    assert request.path == "/x" and session is not None and session.user_id == "ada"
    assert "mfa" in session.claims["amr"]


def test_MovesOnlyOnAdvance() -> None:
    clock = ZitadelFixedClock(10)
    first = clock.now()
    clock.advance(60)
    assert (first, clock.now()) == (10, 70)


def test_RepeatsTheBytes() -> None:
    assert ZitadelFixedRandom(b"ab")(5) == b"ababa"


def test_FailsAsAsked() -> None:
    transport = ZitadelScriptedTransport(lambda request, timeout: Response(200))
    transport.fail_next(1)
    with pytest.raises(OSError):
        transport(Request("https://id.example.com/"), 1)
    assert transport(Request("https://id.example.com/"), 1).status == 200
    assert len(transport.calls) == 2


def test_AServiceIsAPrincipalWithoutASession() -> None:
    robot = ZitadelFakeUser("robot").as_service().with_role("admin").with_scope("orders:read")
    claims = robot.claims()
    assert claims["client_id"] == "robot" and "sid" not in claims
    assert claims["scope"] == "orders:read"
    auth, _, request = _session(robot)
    principal = ZitadelV4Dialect().principal(claims, None)
    assert principal.kind == "service" and str(principal.id) == "robot"
    assert principal.has_scope(ZitadelScope("orders:read")) and principal.holds(
        ZitadelRole("admin"), "team-1"
    )
