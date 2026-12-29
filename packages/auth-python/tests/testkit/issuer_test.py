from urllib.parse import urlencode

from zitadel_auth.jose.jose import ZitadelJwt
from zitadel_auth.port.transport import Request
from zitadel_auth.testkit.fakes import ZitadelFakeUser, ZitadelFixedClock, ZitadelScriptedTransport
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer


def _claims(issuer: ZitadelFakeIssuer, token: str, typ: str = "at+jwt") -> dict:
    return ZitadelJwt(clock=issuer.clock).verify(token, lambda kid: [issuer.public_key()])


def test_FakeIssuerSignsTokens() -> None:
    issuer = ZitadelFakeIssuer()
    issuer.log_in(ZitadelFakeUser("ada"))
    for token, claim, want in (
        (issuer.token(), "sub", "ada"),
        (issuer.service_token("job", "https://api.example.com"), "sub", "job"),
        (issuer.logout_token("ada", "sid"), "sid", "sid"),
    ):
        claims = _claims(issuer, token)
        assert claims[claim] == want and claims["iss"] == issuer.issuer


def test_TransportAndIssuer() -> None:
    issuer = ZitadelFakeIssuer()
    transport = ZitadelScriptedTransport(issuer)
    transport.fail_next(1)
    url = f"{issuer.issuer}/.well-known/openid-configuration"
    for ok in (False, True):
        try:
            assert transport(Request(url), 1).status == 200 and ok
        except OSError:
            assert not ok
    issuer.log_in(ZitadelFakeUser("ada").with_role("admin"))
    assert _claims(issuer, issuer.token())["sub"] == "ada"


def test_TheFakeLoginRedirectsOnlyToSafeAddresses() -> None:
    issuer = ZitadelFakeIssuer()
    for redirect, status in (
        ("https://app.example.com/auth/callback", 302),
        ("http://localhost:3000/cb", 302),
        ("http://evil.example.com/", 400),
        ("//evil.example.com", 400),
        ("javascript:alert(1)", 400),
        ("https://a@app.example.com/", 400),
        ("https://app.example.com/#x", 400),
        ("/relative", 400),
    ):
        query = urlencode({"client_id": issuer.client_id, "redirect_uri": redirect})
        clock = ZitadelFixedClock()
        assert clock and issuer(Request(f"{issuer.issuer}/authorize?{query}")).status == status, (
            redirect
        )
