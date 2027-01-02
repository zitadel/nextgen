from __future__ import annotations

import json
from typing import Any

import pytest
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import ec
from helpers import code_of

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.guard.guard import wrap
from zitadel_auth.guard.guards import ZitadelActorGuard, ZitadelAllGuards
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.jose.jose import ZitadelPemSigner
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.permission.permission import ZitadelAnswer, ZitadelPermissions
from zitadel_auth.port.port import ZitadelMemoryCache
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.proof.dpop import ZitadelDPoPChecker, ZitadelDPoPSender
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.proof.signature import ZitadelHttpSignatureChecker, ZitadelHttpSignatureSender
from zitadel_auth.testkit.fakes import ZitadelFakeUser
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_API = "https://orders.example.com"
_URL = f"{_API}/orders"


class _World:
    def __init__(self, decider: Any = None) -> None:
        self.issuer = ZitadelFakeIssuer()
        self.auth = ZitadelAuth(
            self.issuer.config(),
            ZitadelAuthOptions(transport=self.issuer, clock=self.issuer.clock, decider=decider),
        )

    def token(self, user: ZitadelFakeUser | None = None, **claims: Any) -> str:
        if user:
            self.issuer.log_in(user)
        return self.issuer.token({"aud": [_API], **claims})

    def call(self, header: list[str] | None = None, target: str = "/", **options: Any) -> Response:
        guard = self.auth.resource(_API, **options).guard()
        headers = Headers([("authorization", one) for one in header or ()])

        def page(request: Request, context: Any) -> Response:
            return Response(200, Headers(), context.principal.id.encode())

        return wrap(guard, page)(Request(f"{_API}{target}", "GET", headers))

    def checker(self, **options: Any) -> ZitadelDPoPChecker:
        replay = ZitadelReplayGuard(ZitadelMemoryCache(clock=self.issuer.clock))
        return ZitadelDPoPChecker(replay, clock=self.issuer.clock, **options)


def _pem() -> str:
    key = ec.generate_private_key(ec.SECP256R1())
    return key.private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        serialization.NoEncryption(),
    ).decode()


def _challenge(response: Response) -> str:
    return "\n".join(response.headers.get_all("www-authenticate"))


def test_Guard() -> None:
    world = _World()
    ada = ZitadelFakeUser(
        "ada",
        team="acme",
        roles=(ZitadelRole("reader"),),
        scopes=(ZitadelScope("orders:read"),),
    )
    good = f"Bearer {world.token(ada)}"
    other = f"Bearer {world.issuer.token({'aud': ['https://other']})}"
    service = f"Bearer {world.issuer.service_token('job', _API)}"
    needs: dict[str, Any] = {
        "roles": (ZitadelRole("reader"),),
        "scopes": (ZitadelScope("orders:read"),),
    }
    cases: list[tuple[str, list[str], str, dict[str, Any], int, str]] = [
        ("valid", [good], "/", {}, 200, ""),
        ("role and scope", [good], "/", needs, 200, ""),
        ("none", [], "/", {}, 401, "Bearer resource_metadata"),
        ("two headers", [good, good], "/", {}, 400, "invalid_request"),
        ("query", [good], "/?access_token=x", {}, 400, "invalid_request"),
        ("opaque", ["Bearer abc"], "/", {}, 401, "invalid_token"),
        ("other audience", [other], "/", {}, 401, "invalid_token"),
        (
            "scope",
            [good],
            "/",
            {"scopes": (ZitadelScope("orders:write"),)},
            403,
            "insufficient_scope",
        ),
        ("role", [good], "/", {"roles": (ZitadelRole("admin"),)}, 403, ""),
        ("service", [service], "/", {}, 403, ""),
        ("service allowed", [service], "/", {"callers": ("user", "service")}, 200, ""),
        ("problem", [], "/", {"problem_details": True}, 401, ""),
    ]
    for name, header, target, options, status, says in cases:
        response = world.call(header, target, **options)
        assert response.status == status, name
        assert says in _challenge(response), name
        if name == "problem":
            assert response.headers.get("content-type") == "application/problem+json"


def test_ExpiredAndBoundAndForgedTokens() -> None:
    world = _World()
    now = world.issuer.clock.now()

    def bearer(typ: str = "at+jwt", **claims: Any) -> str:
        base = {
            "aud": _API,
            "sub": "ada",
            "auth_time": now,
            "jti": "1",
            "exp": now + 60,
            "sid": None,
        }
        return f"Bearer {world.issuer.token({**base, **claims}, {'typ': typ})}"

    for name, header, status in (
        ("v4 type", bearer("JWT"), 200),
        ("id token", bearer("JWT", nonce="n"), 401),
        ("logout", bearer("logout+jwt"), 401),
        ("expired", bearer(exp=now - 120), 401),
        ("no expiry", bearer(exp=None), 401),
        ("bound", bearer(cnf={"jkt": "x"}), 401),
        ("other iss", bearer(iss="https://evil"), 401),
        ("none alg", "Bearer eyJhbGciOiJub25lIn0.eyJzdWIiOiJhZGEifQ.", 401),
        ("bad signer", bearer() + "A", 401),
    ):
        assert world.call([header]).status == status, name


def test_DocumentAndConfiguration() -> None:
    world = _World()
    protected = world.auth.resource(f"{_API}/v1", scopes=(ZitadelScope("orders:read"),))
    assert protected.document.url == f"{_API}/.well-known/oauth-protected-resource/v1"
    body = protected.document.to_response().body
    assert b'"authorization_servers"' in body and b"orders:read" in body
    for bad in ("http://orders.example.com", "nonsense", f"{_API}?a=1"):
        with pytest.raises(ZitadelAuthError, match="config_invalid"):
            world.auth.resource(bad)


class _IgnoresTheKey:
    binds_key = False

    def check(self, request: Request, claims: Any) -> Headers:
        return Headers()


def test_NeedsEveryCheckerThatBindsToAgree() -> None:
    world = _World()
    header = [f"Bearer {world.token(jti='1', cnf={'jkt': 'someoneElsesKey'})}"]
    assert world.call(header, proofs=(_IgnoresTheKey(),)).status == 401
    signer = ZitadelPemSigner(_pem(), algorithm="ES256", key_id="agent")
    signature = ZitadelHttpSignatureChecker([signer.public_key()], clock=world.issuer.clock)
    for both in ((_IgnoresTheKey(), signature), (signature, _IgnoresTheKey())):
        assert world.call(header, proofs=both).status == 401


def test_RefusesARoleOfACallerWithoutAnActiveTeam() -> None:
    world = _World()
    claims = ZitadelFakeUser("ada", roles=(ZitadelRole("admin"),)).claims()
    del claims["urn:zitadel:iam:user:resourceowner:id"]
    world.issuer.claims = claims
    header = [f"Bearer {world.token()}"]
    assert world.call(header, roles=(ZitadelRole("admin"),)).status == 403


def test_NeedsEveryRoleOfTheListInTheActiveTeam() -> None:
    world = _World()
    needs = (ZitadelRole("reader"), ZitadelRole("writer"))
    one = ZitadelFakeUser("ada", team="acme", roles=(ZitadelRole("reader"),))
    both = ZitadelFakeUser("bob", team="acme", roles=(ZitadelRole("reader"), ZitadelRole("writer")))
    assert world.call([f"Bearer {world.token(one)}"], roles=needs).status == 403
    assert world.call([f"Bearer {world.token(both)}"], roles=needs).status == 200


@pytest.mark.parametrize("header", [[], ["Bearer x.y.z"]])
def test_NamesTheScopesInThe401Of(header: list[str]) -> None:
    response = _World().call(header, scopes=(ZitadelScope("orders:read"),))
    assert response.status == 401 and 'scope="orders:read"' in _challenge(response)


def _bound(world: _World) -> tuple[ZitadelDPoPSender, str]:
    signer = ZitadelPemSigner(_pem(), algorithm="ES256")
    sender = ZitadelDPoPSender(signer, clock=world.issuer.clock)
    now = world.issuer.clock.now()
    cnf = {"jkt": str(sender.thumbprint())}
    return sender, world.token(jti="bound", exp=now + 3600, cnf=cnf)


def _proven(
    sender: ZitadelDPoPSender, scheme: str, token: str, signed_for: str, nonce: str | None = None
) -> Request:
    headers = Headers()
    if signed_for:
        out = sender.prove(Request(signed_for), ZitadelAccessToken(token), nonce)
        headers.set("dpop", out.headers["dpop"])
    if scheme:
        headers.set("authorization", f"{scheme} {token}")
    return Request(_URL, "GET", headers)


def _ok(request: Request, context: Any) -> Response:
    return Response(200)


def test_AnswersTheDPoPCases() -> None:
    world = _World()
    sender, bound = _bound(world)
    world.issuer.claims = ZitadelFakeUser("ada").claims()
    unbound = world.token()
    strict = (world.checker(),)
    mixed = (world.checker(allow_bearer=True),)
    # One proof passes the same guard twice in All.
    guard = world.auth.resource(_API, proofs=strict).guard()
    both = ZitadelAllGuards(guard, ZitadelActorGuard(guard))
    assert wrap(both, _ok)(_proven(sender, "DPoP", bound, _URL)).status == 200

    dpop_invalid = 'DPoP error="invalid_token"'
    bearer_invalid = 'Bearer error="invalid_token"'
    other = "https://evil.example.com/orders"
    none: tuple[Any, ...] = ()
    cases: list[tuple[str, str, str, str, tuple[Any, ...], int, tuple[str, ...]]] = [
        ("a proven token", "DPoP", bound, _URL, strict, 200, ()),
        ("another htu", "DPoP", bound, other, strict, 401, ('DPoP error="invalid_dpop_proof"',)),
        ("no proof", "DPoP", bound, "", strict, 401, ('DPoP error="invalid_dpop_proof"',)),
        (
            "no token",
            "",
            "",
            "",
            strict,
            401,
            ("DPoP resource_metadata=", 'algs="RS256 PS256 ES256 ES384 EdDSA"'),
        ),
        ("stolen as bearer", "Bearer", bound, "", strict, 401, (dpop_invalid,)),
        ("stolen, bearer allowed", "Bearer", bound, "", mixed, 401, (bearer_invalid,)),
        ("bound bearer with proof", "Bearer", bound, _URL, mixed, 401, (bearer_invalid,)),
        ("unbound", "Bearer", unbound, "", strict, 401, (dpop_invalid,)),
        ("unbound, bearer allowed", "Bearer", unbound, "", mixed, 200, ()),
        (
            "unbound as DPoP",
            "DPoP",
            unbound,
            _URL,
            mixed,
            401,
            (dpop_invalid, "Bearer resource_metadata"),
        ),
        (
            "no token, bearer allowed",
            "",
            "",
            "",
            mixed,
            401,
            ("Bearer resource_metadata", "DPoP resource_metadata"),
        ),
        ("no checker", "DPoP", bound, _URL, none, 401, (bearer_invalid,)),
        ("unbound DPoP, no checker", "DPoP", unbound, _URL, none, 401, (bearer_invalid,)),
    ]
    for name, scheme, token, signed_for, proofs, status, says in cases:
        guard = world.auth.resource(_API, proofs=proofs).guard()
        response = wrap(guard, _ok)(_proven(sender, scheme, token, signed_for))
        assert response.status == status, (name, _challenge(response))
        for one in says:
            assert one in _challenge(response), (name, _challenge(response))
    scoped = world.auth.resource(_API, proofs=strict, scopes=(ZitadelScope("x"),)).guard()
    response = wrap(scoped, _ok)(_proven(sender, "DPoP", bound, _URL))
    assert response.status == 403
    assert 'DPoP error="insufficient_scope", scope="x"' in _challenge(response)


def test_Answers429ToAUserWithTooManyUnexpiredProofs() -> None:
    world = _World()
    sender, bound = _bound(world)
    proofs = (world.checker(max_proofs_per_user=1),)
    guard = wrap(world.auth.resource(_API, proofs=proofs).guard(), _ok)
    guard(_proven(sender, "DPoP", bound, _URL))
    response = guard(_proven(sender, "DPoP", bound, _URL))
    assert response.status == 429
    assert response.headers.get("retry-after") == "5"
    assert response.headers.get("www-authenticate") is None


def test_AsksForANonceTakesItAndSendsTheNextOne() -> None:
    world = _World()
    sender, bound = _bound(world)
    sealer = ZitadelSealer([ZitadelSecret("0123456789abcdef0123456789abcdef")])
    guard = world.auth.resource(_API, proofs=(world.checker(nonce=sealer),)).guard()

    def send(nonce: str | None) -> Response:
        return wrap(guard, _ok)(_proven(sender, "DPoP", bound, _URL, nonce))

    first = send(None)
    nonce = first.headers.get("dpop-nonce")
    assert first.status == 401 and nonce and 'error="use_dpop_nonce"' in _challenge(first)
    assert send(nonce).status == 200
    # An old nonce passes, and the answer carries the next one.
    world.issuer.clock.advance(180)
    later = send(nonce)
    assert later.status == 200 and later.headers.get("dpop-nonce")


def test_DescribesADPoPAPI() -> None:
    world = _World()

    def document(*proofs: Any) -> str:
        return world.auth.resource(_API, proofs=proofs).document.to_response().body.decode()

    assert "dpop" not in document()
    dpop = document(world.checker())
    assert '"dpop_signing_alg_values_supported":["RS256",' in dpop
    assert '"dpop_bound_access_tokens_required":true' in dpop
    both = document(world.checker(allow_bearer=True))
    assert '"dpop_signing_alg_values_supported"' in both
    assert "dpop_bound_access_tokens_required" not in both


def test_LeavesTheSignedBodyToTheHandlerBehindAPublicAddress() -> None:
    world = _World()
    signer = ZitadelPemSigner(_pem(), algorithm="ES256", key_id="agent")
    sender = ZitadelHttpSignatureSender(signer, clock=world.issuer.clock)
    checker = ZitadelHttpSignatureChecker([signer.public_key()], clock=world.issuer.clock)
    guard = world.auth.resource(_API, proofs=(checker,)).guard()
    token = ZitadelAccessToken(world.token(ZitadelFakeUser("ada")))
    out = sender.prove(Request(_URL, "POST", Headers(), b"order"), token)
    response = wrap(guard, lambda request, context: Response(200, Headers(), request.body))(
        Request(_URL, "POST", out.headers, b"order")
    )
    assert (response.status, response.body) == (200, b"order")


@pytest.mark.parametrize(
    ("listed", "audience", "status"),
    [
        (("client",), _API, 401),
        (("client",), "client", 200),
        ((), _API, 200),
    ],
)
def test_AnswersACustomListOfAudiencesReplacesTheAddress(
    listed: tuple[str, ...], audience: str, status: int
) -> None:
    world = _World()
    token = world.token(ZitadelFakeUser("ada"), aud=[audience])
    assert world.call([f"Bearer {token}"], audiences=listed).status == status


def test_ReadsTheKeysOfThatIssuerAndAsksNoOther() -> None:
    named = ZitadelFakeIssuer()
    auth = ZitadelAuth(
        named.config(issuer="https://app.example.net"),
        ZitadelAuthOptions(transport=named, clock=named.clock),
    )
    resource = auth.resource(_API, issuer=named.issuer)

    principal = resource.verify(ZitadelAccessToken(named.token({"aud": [_API]})))

    assert principal.id == "user-1"
    with pytest.raises(ZitadelAuthError):
        resource.verify(ZitadelAccessToken("opaque-token"))
    assert all(one.url.startswith(f"{named.issuer}/") for one in named.requests)


def test_AnswersABoundTokenWithABindingCheckerAndItsProof() -> None:
    world = _World()
    sender, bound = _bound(world)
    guard = world.auth.resource(_API, proofs=(world.checker(),)).guard()
    assert wrap(guard, _ok)(_proven(sender, "DPoP", bound, _URL)).status == 200


def test_NeedsARoleInTheOwnTeamAndAUser() -> None:
    world = _World()
    member = ZitadelFakeUser("ada", team="acme")
    assert (
        world.call([f"Bearer {world.token(member)}"], roles=(ZitadelRole("admin"),)).status == 403
    )
    robot = ZitadelFakeUser("s").as_service()
    assert world.call([f"Bearer {world.token(robot)}"], roles=(ZitadelRole("admin"),)).status == 403


def test_AcceptsATokenWithoutAClientIdAndRefusesALogin() -> None:
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(
        ZitadelAuthConfig(issuer=issuer.issuer),
        ZitadelAuthOptions(transport=issuer, clock=issuer.clock),
    )
    guard = auth.resource(_API, audiences=(issuer.client_id,)).guard()
    header = f"Bearer {issuer.token()}"
    assert wrap(guard, _ok)(Request(_URL, "GET", Headers({"authorization": header}))).status == 200
    assert code_of(lambda: auth.logout) == "config_invalid"


def test_TakesATokenForThePortlessFormOfAnAddressWithTheDefaultPort() -> None:
    world = _World()
    guard = world.auth.resource("https://orders.example.com:443").guard()
    header = Headers({"authorization": f"Bearer {world.token()}"})
    assert wrap(guard, _ok)(Request(_URL, "GET", header)).status == 200


@pytest.mark.parametrize(
    ("claims", "status"),
    [
        ({"jti": "1", "sid": None, "auth_time": None}, 200),
        ({"jti": "1"}, 401),
        ({"sid": None}, 401),
    ],
)
def test_AcceptsTheJWTAccessTokenOfZITADELV4ByItsClaims(
    claims: dict[str, Any], status: int
) -> None:
    world = _World()
    token = world.issuer.token({"aud": [_API], **claims}, {"typ": "JWT"})
    assert world.call([f"Bearer {token}"], callers=("user", "service")).status == status


def test_DoesNotTakeAV4JWTWithoutALoginTraceForAUser() -> None:
    world = _World()
    token = world.issuer.token(
        {"aud": [_API], "jti": "1", "sid": None, "auth_time": None}, {"typ": "JWT"}
    )
    assert world.call([f"Bearer {token}"]).status == 403


@pytest.mark.parametrize("value", ["Bearer a, Bearer b", "Bearer a b", "DPoP"])
def test_AnswersAMalformedAuthorizationWith400(value: str) -> None:
    assert _World().call([value]).status == 400


def test_TakesAnotherSchemeForNoToken() -> None:
    response = _World().call(["Basic abc"])
    assert response.status == 401 and "error" not in _challenge(response)


def test_Answers503WhenTheCheckCannotBeDone() -> None:
    world = _World()
    sender, bound = _bound(world)
    cache = ZitadelMemoryCache(max_entries=1, clock=world.issuer.clock)
    checker = ZitadelDPoPChecker(ZitadelReplayGuard(cache), clock=world.issuer.clock)
    guard = wrap(world.auth.resource(_API, proofs=(checker,)).guard(), _ok)
    assert guard(_proven(sender, "DPoP", bound, _URL)).status == 200
    response = guard(_proven(sender, "DPoP", bound, _URL))
    assert response.status == 503
    assert response.headers.get("www-authenticate") is None


def test_PublishesItsMetadata() -> None:
    world = _World()
    protected = world.auth.resource(_API, scopes=(ZitadelScope("a"),))
    body = json.loads(protected.document.to_response().body)
    assert body["resource"] == _API and body["scopes_supported"] == ["a"]


def test_RefusesAnAddressThatIsNoResource() -> None:
    world = _World()
    for bad in ("http://orders.example.com", "nonsense", f"{_API}?a=1"):
        assert code_of(lambda: world.auth.resource(bad)) == "config_invalid"


@pytest.mark.parametrize(
    ("claims", "header"),
    [
        ({"aud": "x"}, None),
        ({"exp": 1}, None),
        ({}, {"typ": "JWT"}),
        ({"cnf": {"jkt": "x"}}, None),
    ],
    ids=["another audience", "an expired token", "an ID token", "a bound token without a checker"],
)
def test_RefusesAnInvalidTokenWithInvalidToken(claims: dict[str, Any], header: Any) -> None:
    world = _World()
    token = world.issuer.token({"aud": [_API], **claims}, header)
    response = world.call([f"Bearer {token}"])
    assert response.status == 401
    assert 'error="invalid_token"' in _challenge(response)


def test_DoesNotTakeAServiceTokenWithItsOwnUserIDForAUser() -> None:
    world = _World()
    token = world.issuer.token(
        {"aud": [_API], "sub": "123", "client_id": "robot", "sid": None, "auth_time": None}
    )
    assert world.call([f"Bearer {token}"]).status == 403


def test_RunsEveryProofChecker() -> None:
    world = _World()
    sender, _ = _bound(world)
    unbound = world.token()
    guard = world.auth.resource(_API, proofs=(world.checker(),)).guard()
    response = wrap(guard, _ok)(_proven(sender, "Bearer", unbound, ""))
    assert response.status == 401
    assert 'DPoP error="invalid_token"' in _challenge(response)


def test_AcceptsASignedToken() -> None:
    world = _World()
    response = world.call([f"Bearer {world.token()}"])
    assert response.status == 200 and response.body == b"user-1"


def test_ChallengesARequestWithoutAToken() -> None:
    response = _World().call()
    assert response.status == 401
    assert _challenge(response) == (
        'Bearer resource_metadata="https://orders.example.com/.well-known/oauth-protected-resource"'
    )


def test_RefusesATokenInTheQuery() -> None:
    world = _World()
    assert world.call([f"Bearer {world.token()}"], "/?access_token=x").status == 400


def test_AsksForAMissingScope() -> None:
    world = _World()
    scoped = {"scopes": (ZitadelScope("orders:read"),)}
    response = world.call([f"Bearer {world.token()}"], **scoped)
    assert response.status == 403
    assert 'error="insufficient_scope", scope="orders:read"' in _challenge(response)
    granted = world.token(scope="orders:read")
    assert world.call([f"Bearer {granted}"], **scoped).status == 200


def test_AsksTheServerAboutAnOpaqueToken() -> None:
    world = _World()
    active = {
        "active": True,
        "iss": world.issuer.issuer,
        "aud": [world.issuer.client_id],
        "sub": "u",
        "amr": ["pwd"],
        "exp": int(world.issuer.clock.now()) + 600,
    }
    world.issuer.answers["/introspect"] = lambda: Response(
        200, Headers(), json.dumps(active).encode()
    )
    response = world.call(["Bearer opaque"], audiences=(world.issuer.client_id,))
    assert response.status == 200
    assert world.issuer.requests[-1].url.endswith("/introspect")


def test_ChecksAProofOnceWhenAllUsesTheGuardTwice() -> None:
    world = _World()
    sender, bound = _bound(world)
    guard = world.auth.resource(_API, proofs=(world.checker(),)).guard()
    both = ZitadelAllGuards(guard, ZitadelActorGuard(guard))
    assert wrap(both, _ok)(_proven(sender, "DPoP", bound, _URL)).status == 200


def test_RefusesTheDPoPSchemeWithTheTokenOnAnAPIWithoutAChecker() -> None:
    world = _World()
    sender, bound = _bound(world)
    world.issuer.claims = ZitadelFakeUser("ada").claims()
    unbound = world.token()
    guard = wrap(world.auth.resource(_API).guard(), _ok)
    for token in (bound, unbound):
        response = guard(_proven(sender, "DPoP", token, _URL))
        assert response.status == 401
        assert 'Bearer error="invalid_token"' in _challenge(response)


def test_NamesAMissingScope() -> None:
    world = _World()
    sender, bound = _bound(world)
    scopes = (ZitadelScope("x"),)
    guard = world.auth.resource(_API, proofs=(world.checker(),), scopes=scopes).guard()
    response = wrap(guard, _ok)(_proven(sender, "DPoP", bound, _URL))
    assert response.status == 403
    assert 'DPoP error="insufficient_scope", scope="x"' in _challenge(response)


def test_NamesTheScopesInThe401OfAnotherAudience() -> None:
    world = _World()
    token = world.token(aud="x")
    response = world.call([f"Bearer {token}"], scopes=(ZitadelScope("orders:read"),))
    assert response.status == 401
    assert 'scope="orders:read"' in _challenge(response)


class _Decides:
    """A custom decider that answers the kinds it names with one outcome, or fails."""

    def __init__(self, answers: tuple[str, ...], outcome: bool | Exception) -> None:
        self.answers = answers
        self.outcome = outcome

    def decide(self, questions: list[Any]) -> list[ZitadelAnswer]:
        if isinstance(self.outcome, Exception):
            raise self.outcome
        return [ZitadelAnswer(allowed=self.outcome is True) for _ in questions]


_ADMIN = ZitadelRole("admin")


@pytest.mark.parametrize(("outcome", "status"), [(False, 403), (True, 200)])
def test_ACustomDeciderAnswersAnAPIRole(outcome: bool, status: int) -> None:
    world = _World(_Decides(("role",), outcome))
    user = ZitadelFakeUser("ada", team="acme", roles=(_ADMIN,))
    assert world.call([f"Bearer {world.token(user)}"], roles=(_ADMIN,)).status == status


@pytest.mark.parametrize(("outcome", "status"), [(False, 403), (True, 200)])
def test_ACustomDeciderAnswersAnAPIScope(outcome: bool, status: int) -> None:
    world = _World(_Decides(("scope",), outcome))
    header = [f"Bearer {world.token(scope='orders:read')}"]
    assert world.call(header, scopes=(ZitadelScope("orders:read"),)).status == status


def test_ACustomDeciderRefusesAnAPIScopeWithTheChallenge() -> None:
    world = _World(_Decides(("scope",), False))
    header = [f"Bearer {world.token(scope='orders:read')}"]
    response = world.call(header, scopes=(ZitadelScope("orders:read"),))
    assert response.status == 403
    assert 'error="insufficient_scope"' in _challenge(response)


def test_ACustomDeciderThatAnswersOnlyScopesKeepsTheBuiltInRoleCheck() -> None:
    world = _World(_Decides(("scope",), False))
    user = ZitadelFakeUser("ada", team="acme", roles=(_ADMIN,))
    assert world.call([f"Bearer {world.token(user)}"], roles=(_ADMIN,)).status == 200


def test_ACustomDeciderThatAnswersOnlyRolesKeepsTheBuiltInScopeCheck() -> None:
    world = _World(_Decides(("role",), False))
    header = [f"Bearer {world.token(scope='orders:read')}"]
    assert world.call(header, scopes=(ZitadelScope("orders:read"),)).status == 200


def test_ATemporaryFailureOfTheDecisionIsAnsweredAsAGuardAnswersIt() -> None:
    world = _World(_Decides(("role",), ZitadelAuthError("server_unavailable")))
    user = ZitadelFakeUser("ada", team="acme", roles=(_ADMIN,))
    response = world.call([f"Bearer {world.token(user)}"], roles=(_ADMIN,))
    assert response.status == 503
    assert response.headers.get("retry-after") == "5"


def test_ACustomDeciderThatFailsDeniesWhenTheFailureIsNotTemporary() -> None:
    world = _World(_Decides(("role",), RuntimeError("boom")))
    user = ZitadelFakeUser("ada", team="acme", roles=(_ADMIN,))
    assert world.call([f"Bearer {world.token(user)}"], roles=(_ADMIN,)).status == 403


def test_AResourceTakesNoPermissionsFromItsCaller() -> None:
    world = _World()
    with pytest.raises(TypeError):
        world.auth.resource(_API, permissions=ZitadelPermissions([]))


def test_ATokenWithoutATeamHoldsNoRoleEvenWhenTheDeciderAllows() -> None:
    world = _World(_Decides(("role",), True))
    claims = ZitadelFakeUser("ada", roles=(_ADMIN,)).claims()
    del claims["urn:zitadel:iam:user:resourceowner:id"]
    world.issuer.claims = claims
    header = [f"Bearer {world.token()}"]
    assert world.call(header, roles=(_ADMIN,)).status == 403
