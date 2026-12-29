import contextlib
import hashlib
import json
import socket
import threading
import uuid
from concurrent.futures import ThreadPoolExecutor
from dataclasses import replace
from urllib.parse import parse_qs

from helpers import answer, code_of

from zitadel_auth.credential.credential import ZitadelPublicCredential, ZitadelSignedCredential
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import (
    ZitadelAccessToken,
    ZitadelIdToken,
    ZitadelRefreshToken,
    ZitadelSecret,
)
from zitadel_auth.grant.grant import (
    ZitadelAssertionGrant,
    ZitadelCodeGrant,
    ZitadelRefreshGrant,
    ZitadelRevocation,
    ZitadelServiceGrant,
    ZitadelTokenClient,
    ZitadelTokenRenewer,
    ZitadelTokenSet,
    format_time,
    from_wire_tokens,
    to_wire_tokens,
)
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.internal.text import b64url
from zitadel_auth.jose.jose import ZitadelJwt
from zitadel_auth.metadata.metadata import ZitadelServerMetadata
from zitadel_auth.port.port import create_services
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.proof.dpop import ZitadelDPoPSender
from zitadel_auth.testkit.fakes import ZitadelFixedClock
from zitadel_auth.testkit.issuer import fake_signer

_METADATA = ZitadelServerMetadata(
    issuer="https://i.example",
    token_endpoint="https://i.example/token",
    introspection_endpoint="https://i.example/introspect",
    revocation_endpoint="https://i.example/revoke",
    dpop_signing_alg_values_supported=("ES256",),
)
import pytest
from helpers import json_response

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.metadata.metadata import parse_server_metadata

_FILE = {
    "cases": [
        {
            "name": "renewed",
            "status": 200,
            "body": {
                "access_token": "new",
                "token_type": "Bearer",
                "expires_in": 3600,
                "refresh_token": "r2",
            },
            "error": None,
        },
        {
            "name": "invalid grant",
            "status": 400,
            "body": {"error": "invalid_grant"},
            "error": "renewal_refused",
        },
        {
            "name": "invalid request",
            "status": 400,
            "body": {"error": "invalid_request"},
            "error": "renewal_refused",
        },
        {
            "name": "invalid client",
            "status": 401,
            "body": {"error": "invalid_client"},
            "error": "server_refused",
        },
        {"name": "server error", "status": 500, "body": {}, "error": "server_unavailable"},
        {"name": "too many requests", "status": 429, "body": {}, "error": "server_unavailable"},
    ]
}

_ISSUER = "https://zitadel.example.com"


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_RefreshVectors(case: dict) -> None:
    def transport(request: Request, timeout: float) -> Response:
        body = case["body"]
        if isinstance(body, str):
            return Response(case["status"], body=body.encode())
        return json_response(body, case["status"])

    metadata = parse_server_metadata(
        {
            "issuer": _ISSUER,
            "authorization_endpoint": f"{_ISSUER}/authorize",
            "token_endpoint": f"{_ISSUER}/token",
            "jwks_uri": f"{_ISSUER}/keys",
        },
        _ISSUER,
    )
    services = create_services(transport=transport)
    client = ZitadelTokenClient(
        metadata=lambda: metadata,
        credential=ZitadelPublicCredential("app"),
        services=services,
        client_id="app",
    )
    try:
        ZitadelTokenRenewer(client, ZitadelSealer([ZitadelSecret("s" * 32)]), services).renew(
            ZitadelTokenSet(
                access_token=ZitadelAccessToken("access-1"),
                expires_at=None,
                refresh_token=ZitadelRefreshToken("refresh-1"),
            )
        )
        error = None
    except ZitadelAuthError as refused:
        error = str(refused.code)
    assert error == case["error"]


_TOKEN = {"access_token": "a", "token_type": "Bearer", "expires_in": 60}


def _client(reply, credential=None):  # type: ignore[no-untyped-def]
    sent: list[Request] = []

    def transport(request: Request, timeout: float) -> Response:
        sent.append(request)
        return reply(request)

    services = create_services(transport=transport, clock=ZitadelFixedClock())
    client = ZitadelTokenClient(
        metadata=lambda: _METADATA,
        credential=credential or ZitadelPublicCredential("app"),
        services=services,
    )
    return client, services, sent


def test_WriteTheirParameters() -> None:
    code = dict(ZitadelCodeGrant(code="c", verifier="v", redirect_url="r").parameters())
    assert code["grant_type"] == "authorization_code" and code["code_verifier"] == "v"
    refresh = ZitadelRefreshGrant(ZitadelRefreshToken("r"), resources=["https://a"])
    assert ("resource", "https://a") in list(refresh.parameters())
    scoped = ZitadelServiceGrant(scopes=[ZitadelScope("a"), ZitadelScope("b")])
    assert dict(scoped.parameters())["scope"] == "a b"
    signed = ZitadelAssertionGrant(signer=fake_signer(), subject="m", audience="https://i")
    assert "assertion" in dict(signed.parameters())


def test_SendsTheClientIDTheGrantAndTheScopes() -> None:
    client, _, sent = _client(lambda r: answer({**_TOKEN, "scope": "a b"}))
    tokens = client.request(ZitadelServiceGrant(scopes=[ZitadelScope("a"), ZitadelScope("b")]))
    form = parse_qs(sent[0].body.decode())
    assert sent[0].method == "POST"
    assert form["client_id"] == ["app"] and form["grant_type"] == ["client_credentials"]
    assert form["scope"] == ["a b"]
    assert tokens.access_token.reveal() == "a" and len(tokens.scopes) == 2


def test_IgnoresAnUnusableLifetime() -> None:
    for lifetime in [10**400, "inf", 1e300, "nan"]:
        client, _, _ = _client(
            lambda r, lifetime=lifetime: answer({**_TOKEN, "expires_in": lifetime})
        )
        assert client.request(ZitadelServiceGrant()).expires_at is None


@pytest.mark.parametrize(
    ("reply", "code"),
    [
        pytest.param(
            answer({"error": "invalid_client", "error_description": "secret"}, 400),
            "server_refused",
            id="400 invalid_client",
        ),
        pytest.param(answer({}, 500), "server_unavailable", id="500"),
        pytest.param(answer({}), "token_invalid", id="200 without a token"),
        pytest.param(
            answer({"error": "invalid_grant"}, 400),
            "server_refused",
            id="400 invalid_grant (python only)",
        ),
        pytest.param(answer({}, 429), "server_unavailable", id="429 (python only)"),
        pytest.param(
            Response(200, body=b"x"), "server_unavailable", id="200 not JSON (python only)"
        ),
        pytest.param(
            answer({"access_token": "a", "token_type": "mac"}),
            "token_invalid",
            id="mac token (python only)",
        ),
        pytest.param(
            Response(302, Headers({"location": "https://e"})),
            "server_unavailable",
            id="302 (python only)",
        ),
    ],
)
def test_MapsTheAnswer(reply: Response, code: str) -> None:
    client, _, sent = _client(lambda r: reply)
    assert code_of(lambda: client.request(ZitadelServiceGrant())) == code
    assert len(sent) == 1


def test_KeepsTheConsentLinkAndCauseOfAConsentRequiredAnswer() -> None:
    link = "https://id.example.com/ui/consent?id=1"
    reply = answer({"error": "consent_required", "consent_url": link, "cause": "orders"}, 403)
    client, _, _ = _client(lambda r: reply)
    with pytest.raises(ZitadelAuthError) as refused:
        client.request(ZitadelServiceGrant())
    assert refused.value.server_error == "consent_required"
    assert refused.value.consent_url == link and refused.value.consent_cause == "orders"
    assert link not in str(refused.value)


def test_Revoke() -> None:
    client, _, sent = _client(lambda r: Response(200))
    client.revoke(ZitadelRefreshToken("r"))
    assert b"token_type_hint=refresh_token" in sent[0].body
    client, _, _ = _client(lambda r: Response(500))
    assert code_of(lambda: client.revoke(ZitadelAccessToken("a"))) == "server_unavailable"


def _renewer(reply):  # type: ignore[no-untyped-def]
    client, services, sent = _client(reply)
    sealer = ZitadelSealer([ZitadelSecret("s" * 32)])
    held = ZitadelTokenSet(
        access_token=ZitadelAccessToken("old"), refresh_token=ZitadelRefreshToken("r0")
    )
    return ZitadelTokenRenewer(client, sealer, services), held, sent


@pytest.mark.parametrize("error", ["invalid_grant", "invalid_request"])
def test_TreatsTheErrorAsARefusedRenewal(error: str) -> None:
    renewer, held, _ = _renewer(lambda r: answer({"error": error}, 400))
    assert code_of(lambda: renewer.renew(held)) == "renewal_refused"


def test_RefusesASetWithoutARefreshToken() -> None:
    renewer, _, _ = _renewer(lambda r: answer({"error": "invalid_grant"}, 400))
    empty = ZitadelTokenSet(access_token=ZitadelAccessToken("a"))
    assert code_of(lambda: renewer.renew(empty)) == "renewal_refused"


def test_IsUnavailableNotRefusedWhenTheServerIsDown() -> None:
    renewer, held, _ = _renewer(lambda r: Response(503))
    assert code_of(lambda: renewer.renew(held)) == "server_unavailable"


def test_RenewsOnceForParallelCallsAndKeepsTheResultForLateOnes() -> None:
    renewer, held, sent = _renewer(lambda r: answer({**_TOKEN, "refresh_token": "r1"}))
    with ThreadPoolExecutor(8) as pool:
        found = list(pool.map(lambda _: renewer.renew(held), range(8)))
    assert len(sent) == 1 and {t.access_token.reveal() for t in found} == {"a"}
    late = renewer.renew(held)
    assert late.access_token.reveal() == "a" and len(sent) == 1


def test_UsesTheSuccessorOfASpentTokenForAnotherResource() -> None:
    count = [0]

    def reply(request: Request) -> Response:
        count[0] += 1
        return answer({**_TOKEN, "refresh_token": f"r{count[0]}"})

    renewer, held, sent = _renewer(reply)
    renewer.renew(held, resource="https://a")
    renewer.renew(held, resource="https://b")
    assert b"refresh_token=r1" in sent[1].body
    successor = ZitadelTokenSet(
        access_token=ZitadelAccessToken("old"), refresh_token=ZitadelRefreshToken("r1")
    )
    renewer.renew(successor, resource="https://a")
    assert len(sent) == 2


def test_RefusesABearerAnswer() -> None:
    client, _, _ = _client(lambda r: answer(_TOKEN))
    bound = client.with_dpop(ZitadelDPoPSender(fake_signer()))
    assert code_of(lambda: bound.request(ZitadelServiceGrant())) == "proof_invalid"


def _proof(request: Request) -> dict:
    return dict(ZitadelJwt.peek(request.headers.get("dpop") or ""))


def _assertion(request: Request) -> str:
    return parse_qs(request.body.decode())["client_assertion"][0]


def _dpop_client(reply):  # type: ignore[no-untyped-def]
    credential = ZitadelSignedCredential(fake_signer(), client_id="app")
    client, _, sent = _client(reply, credential)
    return client.with_dpop(ZitadelDPoPSender(fake_signer())), sent


def _ask_for_nonce(request: Request) -> Response:
    if _proof(request).get("nonce") != "n-1":
        return answer({"error": "use_dpop_nonce"}, 400, {"dpop-nonce": "n-1"})
    return Response(200) if request.url.endswith("/revoke") else answer({"active": True})


_TOKEN_CALLS = [
    pytest.param("introspect", lambda c: c.introspect(ZitadelAccessToken("at")), id="introspect"),
    pytest.param("revoke", lambda c: c.revoke(ZitadelAccessToken("at")), id="revoke"),
]


@pytest.mark.parametrize(("path", "call"), _TOKEN_CALLS)
class TestADPoPIntrospectionAndRevocation:
    def test_sends_a_proof_on_path(self, path, call) -> None:  # type: ignore[no-untyped-def]
        client, sent = _dpop_client(lambda r: answer({"active": True}))
        call(client)
        assert len(sent) == 1
        claims = _proof(sent[0])
        assert claims["htm"] == "POST" and claims["htu"] == f"https://i.example/{path}"
        assert "ath" not in claims and "nonce" not in claims
        assert sent[0].headers.get("authorization") is None

    def test_tries_path_once_more_with_the_nonce_and_a_fresh_client_assertion(  # type: ignore[no-untyped-def]
        self, path, call
    ) -> None:
        client, sent = _dpop_client(_ask_for_nonce)
        call(client)
        assert len(sent) == 2
        assert _proof(sent[1])["nonce"] == "n-1"
        assert _assertion(sent[1]) != _assertion(sent[0])
        call(client)
        assert len(sent) == 3

    def test_tries_path_only_once_more(self, path, call) -> None:  # type: ignore[no-untyped-def]
        client, sent = _dpop_client(
            lambda r: answer({"error": "use_dpop_nonce"}, 400, {"dpop-nonce": str(uuid.uuid4())})
        )
        with pytest.raises(ZitadelAuthError) as refused:
            call(client)
        assert refused.value.server_error == "use_dpop_nonce"
        assert len(sent) == 2

    def test_asks_on_path_a_server_that_lists_no_algorithm(self, path, call) -> None:  # type: ignore[no-untyped-def]
        metadata = replace(_METADATA, dpop_signing_alg_values_supported=())
        sent: list[Request] = []

        def transport(request: Request, timeout: float) -> Response:
            sent.append(request)
            return answer({"active": True})

        client = ZitadelTokenClient(
            metadata=lambda: metadata,
            credential=ZitadelPublicCredential("app"),
            services=create_services(transport=transport, clock=ZitadelFixedClock()),
        )
        call(client.with_dpop(ZitadelDPoPSender(fake_signer())))
        assert len(sent) == 1
        assert sent[0].headers.get("dpop")

    def test_sends_no_proof_on_path_without_dpop(self, path, call) -> None:  # type: ignore[no-untyped-def]
        client, _, sent = _client(lambda r: answer({"active": True}))
        call(client)
        assert len(sent) == 1
        assert sent[0].headers.get("dpop") is None


def test_ReturnsATokenSetWithItsExpiry() -> None:
    client, services, _ = _client(lambda r: answer(_TOKEN))
    tokens = client.request(ZitadelServiceGrant())
    assert tokens.expires_at == services.clock.now() + 60


def test_RoundTripTheSealedForm() -> None:
    tokens = ZitadelTokenSet(
        access_token=ZitadelAccessToken("access"),
        expires_at=1_900_000_000.0,
        refresh_token=ZitadelRefreshToken("refresh"),
        id_token=ZitadelIdToken("identity"),
        scopes=(ZitadelScope("a"), ZitadelScope("b")),
    )
    wire = to_wire_tokens(tokens)
    assert to_wire_tokens(from_wire_tokens(wire)) == wire


@pytest.mark.parametrize(
    "body",
    [{"access_token": "a", "token_type": "DPoP"}, {"token_type": "Bearer"}],
)
def test_RefusesTheTokens(body: dict) -> None:
    client, _, _ = _client(lambda r: answer(body))
    assert code_of(lambda: client.request(ZitadelServiceGrant())) == "token_invalid"


def _serve_once(listener: socket.socket, body: bytes) -> None:
    connection, _ = listener.accept()
    with connection, contextlib.suppress(OSError):
        connection.recv(65536)
        head = (
            "HTTP/1.1 200 OK\r\ncontent-type: application/json\r\n"
            f"content-length: {len(body)}\r\nconnection: close\r\n\r\n"
        )
        connection.sendall(head.encode() + body)


def test_RefusesAnAnswerOfMoreThan1MiB() -> None:
    body = json.dumps({"access_token": "a" * (1024 * 1024), "token_type": "Bearer"}).encode()
    with socket.create_server(("127.0.0.1", 0)) as listener:
        server = threading.Thread(target=_serve_once, args=(listener, body))
        server.start()
        url = f"http://127.0.0.1:{listener.getsockname()[1]}/token"
        metadata = replace(_METADATA, token_endpoint=url)
        client = ZitadelTokenClient(
            metadata=lambda: metadata,
            credential=ZitadelPublicCredential("app"),
            services=create_services(),
        )
        assert code_of(lambda: client.request(ZitadelServiceGrant())) == "server_unavailable"
        server.join(10)


def test_IntrospectsAndRevokesWithTheRightHint() -> None:
    client, _, sent = _client(lambda r: answer({"active": True}))
    assert client.introspect(ZitadelAccessToken("at")) == {"active": True}
    client.revoke(ZitadelAccessToken("at"))
    assert b"token_type_hint=access_token" in sent[-1].body


def test_RevokesThroughTheClient() -> None:
    client, _, sent = _client(lambda r: Response(200))
    ZitadelRevocation(client).revoke(ZitadelAccessToken("at"))
    assert len(sent) == 1 and b"token_type_hint=access_token" in sent[0].body


def test_KeepsTheScopesWhenTheAnswerNamesNone() -> None:
    renewer, held, _ = _renewer(lambda r: answer(_TOKEN))
    held = replace(held, scopes=(ZitadelScope("openid"), ZitadelScope("orders")))
    assert renewer.renew(held).scopes == held.scopes


def test_HasTheFormAndTheKeyThatAllLibrariesShare() -> None:
    client, services, _ = _client(lambda r: answer({**_TOKEN, "refresh_token": "r1"}))
    sealer = ZitadelSealer([ZitadelSecret("s" * 32)])
    renewer = ZitadelTokenRenewer(client, sealer, services)
    held = ZitadelTokenSet(
        access_token=ZitadelAccessToken("old"), refresh_token=ZitadelRefreshToken("r0")
    )
    renewed = renewer.renew(held)
    assert renewed.expires_at is not None
    key = "zitadel:renewal:" + b64url(hashlib.sha256(b"r0").digest())
    sealed = services.cache.get(key)
    assert sealed is not None
    plain = sealer.open("renewal", sealed)
    assert plain is not None
    assert json.loads(plain) == {
        "RefreshToken": "r1",
        "Sets": {
            "": {
                "AccessToken": "a",
                "ExpiresAt": format_time(renewed.expires_at),
                "IDToken": "",
                "Scopes": None,
            }
        },
    }


def test_NeedsALoginWithoutARefreshToken() -> None:
    assert code_of(ZitadelRefreshGrant(None).parameters) == "login_required"


def test_AsksForTheGivenScopes() -> None:
    grant = ZitadelRefreshGrant(ZitadelRefreshToken("refresh-1"), scopes=[ZitadelScope("a")])
    assert ("refresh_token", "refresh-1") in list(grant.parameters())
    assert ("scope", "a") in list(grant.parameters())


def test_NeedsASignerAndASubjectForAnAssertion() -> None:
    audience = "https://i"
    empty_subject = ZitadelAssertionGrant(signer=fake_signer(), subject="", audience=audience)
    assert code_of(empty_subject.parameters) == "config_invalid"
    no_signer = ZitadelAssertionGrant(signer=None, subject="m", audience=audience)  # type: ignore[arg-type]
    assert code_of(no_signer.parameters) == "config_invalid"


def test_SignsTheSubjectAndTheAudienceIntoTheAssertion() -> None:
    grant = ZitadelAssertionGrant(signer=fake_signer(), subject="u", audience="https://id")
    claims = dict(ZitadelJwt.peek(dict(grant.parameters())["assertion"]))
    assert (claims["sub"], claims["aud"]) == ("u", "https://id")


def test_RenewsOnceForTwentyParallelCallers() -> None:
    renewer, held, sent = _renewer(lambda r: answer({**_TOKEN, "refresh_token": "r1"}))
    with ThreadPoolExecutor(20) as pool:
        found = list(pool.map(lambda _: renewer.renew(held), range(20)))
    assert len(sent) == 1 and {t.access_token.reveal() for t in found} == {"a"}


def test_RenewsEachOfTwoAPIsOnceForTwentyCallers() -> None:
    count = [0]

    def reply(request: Request) -> Response:
        count[0] += 1
        return answer({**_TOKEN, "refresh_token": f"r{count[0]}"})

    renewer, held, sent = _renewer(reply)
    resources = ["https://a", "https://b"] * 10
    with ThreadPoolExecutor(20) as pool:
        found = list(pool.map(lambda resource: renewer.renew(held, resource=resource), resources))
    assert len(found) == 20 and len(sent) == 2


def test_SendsAProofTakesTheNonceAndKeepsItAlsoWithAnotherCredential() -> None:
    def reply(request: Request) -> Response:
        if _proof(request).get("nonce") != "n-1":
            return answer({"error": "use_dpop_nonce"}, 400, {"dpop-nonce": "n-1"})
        return answer({**_TOKEN, "token_type": "DPoP"})

    client, sent = _dpop_client(reply)
    assert client.request(ZitadelServiceGrant()).access_token.reveal() == "a"
    assert len(sent) == 2
    claims = _proof(sent[1])
    assert (claims["htm"], claims["htu"]) == ("POST", _METADATA.token_endpoint)
    assert "ath" not in claims
    client.request(ZitadelServiceGrant())
    assert len(sent) == 3
    client.with_credential(ZitadelPublicCredential("app")).request(ZitadelServiceGrant())
    assert len(sent) == 4


@pytest.mark.parametrize("algorithms", [(), ("EdDSA",)], ids=["none", "other"])
def test_AsksNoServerThatListsNoAlgorithm(algorithms: tuple[str, ...]) -> None:
    metadata = replace(_METADATA, dpop_signing_alg_values_supported=algorithms)
    sent: list[Request] = []

    def transport(request: Request, timeout: float) -> Response:
        sent.append(request)
        return answer(_TOKEN)

    client = ZitadelTokenClient(
        metadata=lambda: metadata,
        credential=ZitadelPublicCredential("app"),
        services=create_services(transport=transport, clock=ZitadelFixedClock()),
    )
    bound = client.with_dpop(ZitadelDPoPSender(fake_signer()))
    assert code_of(lambda: bound.request(ZitadelServiceGrant())) == "server_refused"
    assert sent == []


def test_TriesAServerThatKeepsAskingForANonceOnlyOnceMore() -> None:
    client, sent = _dpop_client(
        lambda r: answer({"error": "use_dpop_nonce"}, 400, {"dpop-nonce": str(uuid.uuid4())})
    )
    with pytest.raises(ZitadelAuthError) as refused:
        client.request(ZitadelServiceGrant())
    assert refused.value.server_error == "use_dpop_nonce"
    assert len(sent) == 2
