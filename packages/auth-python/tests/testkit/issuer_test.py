import json
from urllib.parse import parse_qs, urlencode, urlsplit

import pytest

from zitadel_auth.jose.jose import ZitadelJwt
from zitadel_auth.port.transport import Headers, Request
from zitadel_auth.testkit.fakes import ZitadelFakeUser, ZitadelScriptedTransport
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer


def _claims(issuer: ZitadelFakeIssuer, token: str, typ: str = "at+jwt") -> dict:
    return ZitadelJwt(clock=issuer.clock).verify(token, lambda kid: [issuer.public_key()])


def test_SignsTokensThatItsOwnKeysVerify() -> None:
    issuer = ZitadelFakeIssuer()
    assert _claims(issuer, issuer.token())["iss"] == issuer.issuer
    assert issuer(Request(f"{issuer.issuer}/nothing")).status == 404


def test_SignsUserServiceAndLogoutTokens() -> None:
    issuer = ZitadelFakeIssuer()
    issuer.log_in(ZitadelFakeUser("ada"))
    for token, claim, want in (
        (issuer.token(), "sub", "ada"),
        (issuer.service_token("job", "https://api.example.com"), "sub", "job"),
        (issuer.logout_token("ada", "sid"), "sid", "sid"),
    ):
        claims = _claims(issuer, token)
        assert claims[claim] == want and claims["iss"] == issuer.issuer


def test_BuildsALogoutTokenForAUserThatLoggedIn() -> None:
    issuer = ZitadelFakeIssuer()
    issuer.log_in(ZitadelFakeUser("grace").with_mfa())
    assert issuer.claims["sub"] == "grace" and issuer.claims["amr"] == ["mfa"]
    assert _claims(issuer, issuer.logout_token("grace"))["sub"] == "grace"


def test_RecordsRevokedTokens() -> None:
    issuer = ZitadelFakeIssuer()
    issuer(
        Request(
            f"{issuer.issuer}/revoke",
            "POST",
            Headers({"content-type": "application/x-www-form-urlencoded"}),
            b"token=one",
        )
    )
    assert issuer.revoked == ["one"]


def test_DoesNotAcceptATokenThatItDidNotSign() -> None:
    issuer = ZitadelFakeIssuer()
    answer = issuer(
        Request(
            f"{issuer.issuer}/introspect",
            "POST",
            Headers({"content-type": "application/x-www-form-urlencoded"}),
            b"token=nonsense",
        )
    )
    assert json.loads(answer.body) == {"active": False}


def test_GivesAServiceTokenForTheClientCredentialsGrant() -> None:
    issuer = ZitadelFakeIssuer()
    body = urlencode({"grant_type": "client_credentials", "resource": "https://api.example.com"})
    answer = issuer(
        Request(
            f"{issuer.issuer}/token",
            "POST",
            Headers({"content-type": "application/x-www-form-urlencoded"}),
            body.encode(),
        )
    )
    assert json.loads(answer.body)["expires_in"] == 300


def test_SendsABrowserBackWithACode() -> None:
    issuer = ZitadelFakeIssuer()
    address = f"{issuer.issuer}/authorize?" + urlencode(
        {"redirect_uri": "https://app.example.com/cb", "state": "s"}
    )
    answer = issuer(Request(address))
    back = parse_qs(urlsplit(answer.headers.get("location") or "").query)
    assert back["state"] == ["s"] and back["code"][0]


def test_AnswersThroughABrokenTransport() -> None:
    issuer = ZitadelFakeIssuer()
    transport = ZitadelScriptedTransport(issuer)
    transport.fail_next(1)
    url = f"{issuer.issuer}/.well-known/openid-configuration"
    with pytest.raises(OSError):
        transport(Request(url), 1)
    assert transport(Request(url), 1).status == 200


@pytest.mark.parametrize(
    ("redirect", "status"),
    [
        ("https://app.example.com/auth/callback", 302),
        ("http://localhost:3000/cb", 302),
        ("http://evil.example.com/", 400),
        ("//evil.example.com", 400),
        ("javascript:alert(1)", 400),
        ("https://a@app.example.com/", 400),
        ("https://app.example.com/#x", 400),
        ("/relative", 400),
    ],
)
def test_AnswersWith(redirect: str, status: int) -> None:
    issuer = ZitadelFakeIssuer()
    query = urlencode({"client_id": issuer.client_id, "redirect_uri": redirect})
    assert issuer(Request(f"{issuer.issuer}/authorize?{query}")).status == status


def test_TheClockMovesForward() -> None:
    issuer = ZitadelFakeIssuer()
    before = issuer.clock.now()
    issuer.clock.advance(3600)
    assert issuer.clock.now() - before == 3600
