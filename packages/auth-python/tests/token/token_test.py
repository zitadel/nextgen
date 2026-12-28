import json

import pytest
import vectors

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.credential.token import ZitadelRefreshToken
from zitadel_auth.dialect.dialect import ZitadelV4Dialect, ZitadelV5Dialect
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.web import Headers, Response
from zitadel_auth.testkit.fakes import fake_user
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer
from zitadel_auth.token.token import ZitadelResourceTokenError

_CASES = vectors.load("resources")["audience"]


@pytest.mark.parametrize("case", _CASES, ids=lambda c: c["name"])
def test_ResourceVectorAudiences(case: dict) -> None:
    issuer = ZitadelFakeIssuer()
    v4 = case["dialect"] == "v4"
    auth = ZitadelAuth(
        issuer.config(),
        ZitadelAuthOptions(
            transport=issuer,
            clock=issuer.clock,
            dialect=ZitadelV4Dialect() if v4 else ZitadelV5Dialect(),
        ),
    )
    access = issuer.token({"aud": case["aud"]})
    answer = {
        "access_token": access,
        "token_type": "Bearer",
        "refresh_token": "rotated",
        "expires_in": 60,
    }
    issuer.answers["/token"] = lambda: Response(200, Headers(), json.dumps(answer).encode())
    resource = case["resource"]
    base = fake_user(issuer.clock)
    session = base.replace(
        tokens=type(base.tokens)(
            access_token=base.tokens.access_token,
            expires_at=base.tokens.expires_at,
            refresh_token=ZitadelRefreshToken("old"),
        ),
        requested_resources={resource: case.get("project")},
    )
    try:
        after = auth.tokens.access_token_for(session, resource)
        accepted = True
    except ZitadelResourceTokenError as error:
        after, accepted = error.session, False
    assert accepted == case["accepted"]
    assert (resource in after.resource_tokens) == case["accepted"]
    assert after.tokens.refresh_token is not None
    assert after.tokens.refresh_token.reveal() == "rotated"
    expected = access if v4 else "fake-access-token"
    assert after.access_token().reveal() == expected
