import json
from dataclasses import replace

import pytest
import vectors
from helpers import answer, code_of, world

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelRefreshToken, ZitadelSecret
from zitadel_auth.dialect.dialect import ZitadelV4Dialect, ZitadelV5Dialect
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.web import Headers, Response
from zitadel_auth.proof.dpop import ZitadelDPoPSender
from zitadel_auth.testkit.fakes import fake_user
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer, fake_signer
from zitadel_auth.token.token import ZitadelResourceTokenError, ZitadelServiceTokenSource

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


def _session(auth, issuer, **fields):  # type: ignore[no-untyped-def]
    base = fake_user(issuer.clock)
    tokens = replace(base.tokens, refresh_token=ZitadelRefreshToken("r"))
    return base.replace(tokens=tokens, **fields)


def _token_calls(issuer):  # type: ignore[no-untyped-def]
    return [r for r in issuer.requests if r.url.endswith("/token")]


def test_ServiceTokensAreCachedUntilTheyExpire() -> None:
    issuer, auth = world({"client_secret": ZitadelSecret("c")})
    source = auth.tokens.service(scopes=[ZitadelScope("a")])
    source.token()
    source.token()
    assert len(_token_calls(issuer)) == 1
    issuer.clock.advance(271)
    source.token()
    assert len(_token_calls(issuer)) == 2


def test_BoundTokensAreNotSharedBetweenKeys() -> None:
    issuer, auth = world()
    issuer.answers["/token"] = lambda: answer(
        {"access_token": "t", "token_type": "Bearer", "expires_in": 300}
    )
    services, client = auth.services, auth.token_client
    sealer = ZitadelSealer([ZitadelSecret("s" * 32)])
    for key in (fake_signer("1"), fake_signer("2")):
        ZitadelServiceTokenSource(
            client=client, services=services, sealer=sealer, proof=ZitadelDPoPSender(key)
        ).token()
    assert len(_token_calls(issuer)) == 2


def test_AssertionAndRevoke() -> None:
    issuer, auth = world()
    auth.tokens.assertion("machine", fake_signer()).token()
    assert _token_calls(issuer)[0].body["grant_type"][0].endswith("jwt-bearer")
    auth.tokens.revoke(ZitadelRefreshToken("r"))
    assert issuer.revoked == ["r"]
    with pytest.raises(ZitadelAuthError):
        auth.tokens.assertion("", fake_signer())


def test_AccessTokenForAnotherAPI() -> None:
    issuer, auth = world(dialect=ZitadelV5Dialect())
    api = "https://api.example"
    session = _session(auth, issuer, requested_resources={api: None})
    after = auth.tokens.access_token_for(session, api)
    assert after.access_token_for(api).reveal() != "fake-access-token"
    assert after.access_token().reveal() == "fake-access-token"
    assert auth.tokens.access_token_for(after, api) is after


def test_AccessTokenForRefusesAResourceThatTheLoginDidNotAskFor() -> None:
    issuer, auth = world()
    session = _session(auth, issuer)
    assert code_of(lambda: auth.tokens.access_token_for(session, "https://x")) == "config_invalid"


def test_AccessTokenForChecksTheAudienceOfANewToken() -> None:
    issuer, auth = world(dialect=ZitadelV5Dialect())
    issuer.answers["/token"] = lambda: answer(
        {"access_token": issuer.token({"aud": ["other"]}), "token_type": "Bearer"}
    )
    session = _session(auth, issuer, requested_resources={"https://a": None})
    with pytest.raises(ZitadelResourceTokenError):
        auth.tokens.access_token_for(session, "https://a")


def test_AResourceWithoutAGrantOnNextgenNeedsALogin() -> None:
    issuer, auth = world(dialect=ZitadelV5Dialect())
    issuer.answers["/token"] = lambda: answer({"error": "invalid_target"}, 400)
    session = _session(auth, issuer, requested_resources={"https://a": None})
    assert code_of(lambda: auth.tokens.access_token_for(session, "https://a")) == "login_required"


def test_OnlyZitadelV4NamesTheProjectAndReplacesTheAccessToken() -> None:
    for dialect, project_wins in ((ZitadelV4Dialect(), True), (ZitadelV5Dialect(), False)):
        issuer, auth = world(dialect=dialect)
        access = issuer.token({"aud": ["287"]})
        issuer.answers["/token"] = lambda access=access: answer(
            {"access_token": access, "token_type": "Bearer"}
        )
        session = _session(auth, issuer, requested_resources={"https://a": "287"})
        if project_wins:
            after = auth.tokens.access_token_for(session, "https://a")
            assert after.tokens.access_token.reveal() == access
        else:
            with pytest.raises(ZitadelResourceTokenError):
                auth.tokens.access_token_for(session, "https://a")
