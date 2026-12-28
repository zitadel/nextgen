import json

import pytest
import vectors

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.dialect.dialect import ZitadelExpectation, ZitadelV4Dialect
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.jose.keyset import ZitadelKeySet
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.port import create_services
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.resource.verifier import ZitadelLocalVerifier, ZitadelRemoteVerifier
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_FILE = vectors.load("jwt")


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_JWTVectors(case: dict) -> None:
    def transport(request: Request, timeout: float) -> Response:
        return vectors.json_response(_FILE["jwks"])

    clock = vectors.Clock(_FILE["now"])
    keys = ZitadelKeySet(
        f"{_FILE['issuer']}/keys", create_services(clock=clock, transport=transport)
    )
    verifier = ZitadelLocalVerifier(keys=lambda: keys, dialect=ZitadelV4Dialect(), clock=clock)
    want = ZitadelExpectation(_FILE["issuer"], (_FILE["audience"],))
    try:
        verifier.verify(ZitadelAccessToken(case["token"]), want)
        error = None
    except ZitadelAuthError as refused:
        error = str(refused.code)
    assert error == case["error"]


def test_IntrospectionRefusesInactive() -> None:
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    token = ZitadelAccessToken("unknown")
    remote = ZitadelRemoteVerifier(auth.token_client)
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        remote.verify(token, ZitadelExpectation("i", ()))
    with pytest.raises(ZitadelAuthError, match="token_invalid"):
        auth.resource("https://api.example.com").verify(token)


@pytest.mark.parametrize(
    ("changes", "ok"),
    [
        ({}, True),
        ({"exp": None}, False),
        ({"iss": None}, False),
        ({"nbf": 3600}, False),
        ({"exp": "never"}, False),
        ({"token_type": "refresh_token"}, False),
    ],
)
def test_IntrospectionNeedsExpiryIssuerAndStart(changes: dict, ok: bool) -> None:
    api = "https://api.example.com"
    issuer = ZitadelFakeIssuer()
    now = issuer.clock.now()
    claims = {
        "active": True,
        "iss": issuer.issuer,
        "aud": api,
        "sub": "u",
        "auth_time": now,
        "exp": now + 3600,
    }
    for name, value in changes.items():
        claims[name] = now + value if name == "nbf" else value
    claims = {k: v for k, v in claims.items() if v is not None}
    issuer.answers["/introspect"] = lambda: Response(200, Headers(), json.dumps(claims).encode())
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    protected = auth.resource(api)
    token = ZitadelAccessToken("opaque")
    if ok:
        protected.verify(token)
    else:
        with pytest.raises(ZitadelAuthError):
            protected.verify(token)
