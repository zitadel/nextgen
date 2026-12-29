import json
import re
import threading
from collections.abc import Callable
from dataclasses import replace

import pytest
from helpers import answer, code_of, world

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelRefreshToken, ZitadelSecret
from zitadel_auth.dialect.dialect import ZitadelV4Dialect, ZitadelV5Dialect
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.port import ZitadelMemoryCache
from zitadel_auth.port.transport import Headers, Response
from zitadel_auth.proof.dpop import ZitadelDPoPSender
from zitadel_auth.testkit.fakes import TEST_SECRET, fake_user
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer, fake_signer
from zitadel_auth.token.token import ZitadelResourceTokenError, ZitadelServiceTokenSource

_RESOURCES_DATA = {
    "audience": [
        {
            "accepted": True,
            "aud": ["287456"],
            "dialect": "v4",
            "name": "v4 with a project",
            "project": "287456",
            "resource": "https://payroll.example.com",
        },
        {
            "accepted": False,
            "aud": ["https://payroll.example.com"],
            "dialect": "v4",
            "name": "v4 with a project, only the resource",
            "project": "287456",
            "resource": "https://payroll.example.com",
        },
        {
            "accepted": True,
            "aud": ["https://payroll.example.com"],
            "dialect": "v4",
            "name": "v4 without a project",
            "resource": "https://payroll.example.com",
        },
        {
            "accepted": False,
            "aud": ["287456"],
            "dialect": "v4",
            "name": "v4 without a project, another audience",
            "resource": "https://payroll.example.com",
        },
        {
            "accepted": False,
            "aud": ["287456"],
            "dialect": "v5",
            "name": "v5 ignores the project",
            "project": "287456",
            "resource": "https://payroll.example.com",
        },
        {
            "accepted": False,
            "aud": ["https://payroll.example.com/"],
            "dialect": "v5",
            "name": "a slash is another address",
            "resource": "https://payroll.example.com",
        },
    ],
    "payloads": [
        {
            "json": {
                "id": "s1",
                "user_id": "ada",
                "tokens": {
                    "access_token": "access-1",
                    "expires_at": 1700003600,
                    "refresh_token": "refresh-1",
                },
                "resources": {
                    "https://api.example.com": {
                        "access_token": "access-2",
                        "expires_at": 1700003600,
                    },
                    "https://calendar.example.com": {},
                    "https://payroll.example.com": {"project": "287456"},
                },
                "created_at": 1700000000,
                "last_used": 1700000000,
            },
            "name": "session",
            "now": 1700000000,
            "purpose": "session",
            "sealed": "AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ",
        },
        {
            "json": [
                {
                    "state": "state-1",
                    "nonce": "nonce-1",
                    "verifier": "verifier-1",
                    "return_to": "/home",
                    "created_at": 1700000000,
                    "resources": ["https://calendar.example.com", "https://payroll.example.com"],
                    "projects": {"https://payroll.example.com": "287456"},
                }
            ],
            "name": "login attempts",
            "now": 1700000000,
            "purpose": "attempt",
            "sealed": "AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o",
        },
    ],
    "secret": "0123456789abcdef0123456789abcdef",
}

_CASES = _RESOURCES_DATA["audience"]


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


def test_ServiceTokensOfTwoIssuersStayApart() -> None:
    first = ZitadelFakeIssuer()
    other = ZitadelFakeIssuer("https://other.example.com", clock=first.clock)
    first.answers["/token"] = lambda: answer(
        {"access_token": "at-first", "token_type": "Bearer", "expires_in": 300}
    )
    other.answers["/token"] = lambda: answer(
        {"access_token": "at-other", "token_type": "Bearer", "expires_in": 300}
    )
    cache = ZitadelMemoryCache(clock=first.clock)
    secret = ZitadelSecret("c")
    auth = ZitadelAuth(
        first.config(client_secret=secret),
        ZitadelAuthOptions(transport=first, clock=first.clock, cache=cache),
    )
    other_auth = ZitadelAuth(
        other.config(client_secret=secret),
        ZitadelAuthOptions(transport=other, clock=first.clock, cache=cache),
    )
    assert auth.tokens.service().token().reveal() == "at-first"
    assert other_auth.tokens.service().token().reveal() == "at-other"
    assert len(_token_calls(other)) == 1


def test_AWaitingCallerTimesOutAndTheFetchGoesOn() -> None:
    issuer = ZitadelFakeIssuer()
    entered, release = threading.Event(), threading.Event()
    issued: list[str] = []

    def slow() -> Response:
        entered.set()
        release.wait(5)
        return answer({"access_token": "at", "token_type": "Bearer", "expires_in": 300})

    issuer.answers["/token"] = slow
    auth = ZitadelAuth(
        issuer.config(client_secret=ZitadelSecret("c")),
        ZitadelAuthOptions(transport=issuer, clock=issuer.clock, timeout=0.2),
    )
    source = auth.tokens.service()
    holder = threading.Thread(target=lambda: issued.append(source.token().reveal()))
    holder.start()
    assert entered.wait(5)
    assert code_of(source.token) == "try_again"
    release.set()
    holder.join(5)
    assert issued == ["at"]


def test_ATokenAfterConsentIsGivenOnRetry() -> None:
    issuer = ZitadelFakeIssuer()
    refused = {"error": "consent_required", "consent_url": "https://id.example.com/consent"}
    issuer.answers["/token"] = lambda: answer(refused, 403)
    auth = ZitadelAuth(
        issuer.config(client_secret=ZitadelSecret("c")),
        ZitadelAuthOptions(transport=issuer, clock=issuer.clock),
    )
    source = auth.tokens.service()
    assert code_of(source.token) == "server_refused"
    issuer.answers["/token"] = lambda: answer({"access_token": "at", "token_type": "Bearer"})
    assert source.token().reveal() == "at"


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


class _HookedCache(ZitadelMemoryCache):
    broken = False
    before_put: Callable[[str], None] | None = None

    def get(self, key: str) -> str | None:
        if self.broken and key.startswith("zitadel:token:"):
            raise OSError("down")
        return super().get(key)

    def put(self, key: str, value: str, life_seconds: float) -> None:
        if self.broken and key.startswith("zitadel:token:"):
            raise OSError("down")
        hook = self.before_put
        if hook is not None and key.startswith("zitadel:token:"):
            self.before_put = None
            hook(key)
        super().put(key, value, life_seconds)


def _hooked() -> tuple[ZitadelFakeIssuer, _HookedCache, Callable[[], ZitadelAuth]]:
    issuer = ZitadelFakeIssuer()
    names = (f"at-{number}" for number in range(1, 10))
    issuer.answers["/token"] = lambda: answer(
        {"access_token": next(names), "token_type": "Bearer", "expires_in": 3600}
    )
    cache = _HookedCache(clock=issuer.clock)

    def create() -> ZitadelAuth:
        options = ZitadelAuthOptions(transport=issuer, clock=issuer.clock, cache=cache)
        return ZitadelAuth(issuer.config(client_secret=ZitadelSecret("c")), options)

    return issuer, cache, create


def test_ARevokedTokenLeavesTheSourceAndTheCache() -> None:
    _, _, create = _hooked()
    auth = create()
    source = auth.tokens.service()
    first = source.token()
    auth.tokens.revoke(ZitadelAccessToken("other"))
    assert create().tokens.service().token().reveal() == "at-1"
    auth.tokens.revoke(first)
    assert create().tokens.service().token().reveal() == "at-2"
    assert source.token().reveal() != "at-1"


def test_ATokenIsRevokedAtTheServerThoughTheCacheFails() -> None:
    issuer, cache, create = _hooked()
    auth = create()
    first = auth.tokens.service().token()
    cache.broken = True
    auth.tokens.revoke(first)
    assert issuer.revoked == ["at-1"]


def test_ATokenRevokedWhileItIsCachedDoesNotStayThere() -> None:
    _, cache, create = _hooked()
    auth = create()
    stored: list[str] = []

    def hook(key: str) -> None:
        stored.append(key)
        auth.tokens.revoke(ZitadelAccessToken("at-1"))

    cache.before_put = hook
    auth.tokens.service().token()
    assert cache.get(stored[0]) == ""


def test_an_assertion_token_belongs_to_its_signer() -> None:
    issuer, auth = world()
    for signer in (fake_signer(), fake_signer()):
        auth.tokens.assertion("machine", signer).token()
    assert len(_token_calls(issuer)) == 2


def test_AResourceWithoutAGrantOnZitadelV4KeepsTheRefusal() -> None:
    issuer, auth = world()
    issuer.answers["/token"] = lambda: answer({"error": "invalid_target"}, 400)
    session = _session(auth, issuer, requested_resources={"https://a": None})
    assert code_of(lambda: auth.tokens.access_token_for(session, "https://a")) == "server_refused"


def test_AccessTokenForKeepsARefusalOfTheScope() -> None:
    issuer, auth = world(dialect=ZitadelV5Dialect())
    issuer.answers["/token"] = lambda: answer({"error": "invalid_scope"}, 400)
    session = _session(auth, issuer, requested_resources={"https://a": None})
    assert code_of(lambda: auth.tokens.access_token_for(session, "https://a")) == "server_refused"


def test_AccessTokenForNeedsARefreshToken() -> None:
    issuer, auth = world()
    session = fake_user(issuer.clock).replace(requested_resources={"https://a": None})
    assert code_of(lambda: auth.tokens.access_token_for(session, "https://a")) == "login_required"


def test_TheSessionGivesItsAccessToken() -> None:
    issuer, auth = world()
    assert auth.tokens.session(fake_user(issuer.clock)).token().reveal() == "fake-access-token"


@pytest.mark.parametrize("audience", ["999", "https://api.example"])
def test_AV4TokenIsRefusedWithoutTheProjectOrWithAnotherAudience(audience: str) -> None:
    issuer, auth = world()
    access = issuer.token({"aud": [audience]})
    issuer.answers["/token"] = lambda: answer(
        {"access_token": access, "token_type": "Bearer", "expires_in": 60}
    )
    session = _session(auth, issuer, requested_resources={"https://api.example": "287"})
    assert (
        code_of(lambda: auth.tokens.access_token_for(session, "https://api.example"))
        == "token_invalid"
    )


def test_AV5TokenWithTheResourceIsAcceptedEvenWithAProject() -> None:
    issuer, auth = world(dialect=ZitadelV5Dialect())
    api = "https://api.example"
    access = issuer.token({"aud": [api]})
    issuer.answers["/token"] = lambda: answer(
        {"access_token": access, "token_type": "Bearer", "expires_in": 60}
    )
    session = _session(auth, issuer, requested_resources={api: "287"})
    after = auth.tokens.access_token_for(session, api)
    assert after.access_token_for(api).reveal() == access
    assert after.access_token().reveal() == "fake-access-token"


def test_TheServiceSourceIsOneForEachSetOfScopes() -> None:
    _, auth = world()
    assert auth.tokens.service() is auth.tokens.service()


def test_TheServiceTokenIsStoredUnderTheSharedKeyAndForm() -> None:
    _, cache, create = _hooked()
    keys: list[str] = []
    cache.before_put = keys.append
    token = create().tokens.service().token()
    [key] = keys
    assert re.fullmatch(r"zitadel:token:[A-Za-z0-9_-]{43}", key)
    sealer = ZitadelSealer([ZitadelSecret(TEST_SECRET)])
    stored = json.loads(sealer.open("service-token", cache.get(key) or ""))
    assert stored["Token"] == token.reveal() and "Expires" in stored


def test_TheServiceTokenAsksForTheAudienceOfEachProject() -> None:
    issuer, auth = world()
    auth.tokens.service(projects=["287"]).token()
    assert "project:id:287:aud" in _token_calls(issuer)[0].body["scope"][0]


def test_BoundTokensAreCachedOnePerKey() -> None:
    issuer, auth = world()
    count = 0

    def next_answer() -> Response:
        nonlocal count
        count += 1
        token_type = "Bearer" if count == 1 else "DPoP"
        return answer({"access_token": f"at-{count}", "token_type": token_type, "expires_in": 3600})

    issuer.answers["/token"] = next_answer
    sealer = ZitadelSealer([ZitadelSecret("s" * 32)])

    def source(proof: ZitadelDPoPSender | None) -> ZitadelServiceTokenSource:
        return ZitadelServiceTokenSource(
            client=auth.token_client, services=auth.services, sealer=sealer, proof=proof
        )

    first, second = fake_signer("1"), fake_signer("2")
    got = [
        source(None).token().reveal(),
        source(ZitadelDPoPSender(first)).token().reveal(),
        source(ZitadelDPoPSender(second)).token().reveal(),
        source(ZitadelDPoPSender(first)).token().reveal(),
        source(None).token().reveal(),
    ]
    assert got == ["at-1", "at-2", "at-3", "at-2", "at-1"]
    assert len(_token_calls(issuer)) == 3
