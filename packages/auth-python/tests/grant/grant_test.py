from concurrent.futures import ThreadPoolExecutor

from helpers import answer, code_of

from zitadel_auth.credential.credential import ZitadelPublicCredential
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import (
    ZitadelAccessToken,
    ZitadelRefreshToken,
    ZitadelSecret,
)
from zitadel_auth.grant.grant import (
    ZitadelAssertionGrant,
    ZitadelCodeGrant,
    ZitadelRefreshGrant,
    ZitadelServiceGrant,
    ZitadelTokenClient,
    ZitadelTokenRenewer,
    ZitadelTokenSet,
)
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.metadata.metadata import ZitadelServerMetadata
from zitadel_auth.port.port import create_services
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.proof.dpop import ZitadelDPoPSender
from zitadel_auth.testkit.fakes import ZitadelFixedClock
from zitadel_auth.testkit.issuer import fake_signer

_METADATA = ZitadelServerMetadata(
    issuer="https://i.example",
    token_endpoint="https://i.example/token",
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


def test_Parameters() -> None:
    code = dict(ZitadelCodeGrant(code="c", verifier="v", redirect_url="r").parameters())
    assert code["grant_type"] == "authorization_code" and code["code_verifier"] == "v"
    refresh = ZitadelRefreshGrant(ZitadelRefreshToken("r"), resources=["https://a"])
    assert ("resource", "https://a") in list(refresh.parameters())
    assert code_of(ZitadelRefreshGrant(None).parameters) == "login_required"
    scoped = ZitadelServiceGrant(scopes=[ZitadelScope("a"), ZitadelScope("b")])
    assert dict(scoped.parameters())["scope"] == "a b"
    signed = ZitadelAssertionGrant(signer=fake_signer(), subject="m", audience="https://i")
    assert "assertion" in dict(signed.parameters())


def test_Send() -> None:
    client, _, sent = _client(lambda r: answer({**_TOKEN, "scope": "a b"}))
    tokens = client.request(ZitadelServiceGrant())
    assert tokens.access_token.reveal() == "a" and len(tokens.scopes) == 2
    assert sent[0].method == "POST" and b"client_id=app" in sent[0].body
    for lifetime in [10**400, "inf", 1e300, "nan"]:
        client, _, _ = _client(lambda r: answer({**_TOKEN, "expires_in": lifetime}))
        assert client.request(ZitadelServiceGrant()).expires_at is None


def test_SendRefusals() -> None:
    for reply, code in (
        (answer({"error": "invalid_grant"}, 400), "server_refused"),
        (answer({}, 500), "server_unavailable"),
        (answer({}, 429), "server_unavailable"),
        (Response(200, body=b"x"), "server_unavailable"),
        (answer({"access_token": "a", "token_type": "mac"}), "token_invalid"),
        (Response(302, Headers({"location": "https://e"})), "server_unavailable"),
    ):
        client, _, sent = _client(lambda r, reply=reply: reply)
        assert code_of(lambda: client.request(ZitadelServiceGrant())) == code
        assert len(sent) == 1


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


def test_RenewRefused() -> None:
    renewer, held, _ = _renewer(lambda r: answer({"error": "invalid_grant"}, 400))
    assert code_of(lambda: renewer.renew(held)) == "renewal_refused"
    renewer, held, _ = _renewer(lambda r: Response(503))
    assert code_of(lambda: renewer.renew(held)) == "server_unavailable"
    empty = ZitadelTokenSet(access_token=ZitadelAccessToken("a"))
    assert code_of(lambda: renewer.renew(empty)) == "renewal_refused"


def test_RenewOnceForParallelCallers() -> None:
    renewer, held, sent = _renewer(lambda r: answer({**_TOKEN, "refresh_token": "r1"}))
    with ThreadPoolExecutor(8) as pool:
        found = list(pool.map(lambda _: renewer.renew(held), range(8)))
    assert len(sent) == 1 and {t.access_token.reveal() for t in found} == {"a"}


def test_RenewTwoAPIsWithOneUseRefreshTokens() -> None:
    count = [0]

    def reply(request: Request) -> Response:
        count[0] += 1
        return answer({**_TOKEN, "refresh_token": f"r{count[0]}"})

    renewer, held, sent = _renewer(reply)
    renewer.renew(held, resource="https://a")
    renewer.renew(held, resource="https://b")
    assert b"refresh_token=r1" in sent[1].body


def test_ADPoPTokenRequest() -> None:
    def reply(request: Request) -> Response:
        if len(sent) == 1:
            return answer({"error": "use_dpop_nonce"}, 400, {"dpop-nonce": "n1"})
        return answer({**_TOKEN, "token_type": "DPoP"})

    client, _, sent = _client(reply)
    bound = client.with_dpop(ZitadelDPoPSender(fake_signer()))
    assert bound.request(ZitadelServiceGrant()).access_token.reveal() == "a"
    assert len(sent) == 2 and sent[1].headers.get("dpop")


def test_ADPoPClientNeverTakesABearerToken() -> None:
    client, _, _ = _client(lambda r: answer(_TOKEN))
    bound = client.with_dpop(ZitadelDPoPSender(fake_signer()))
    assert code_of(lambda: bound.request(ZitadelServiceGrant())) == "proof_invalid"
