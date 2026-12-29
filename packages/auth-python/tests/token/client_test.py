import json

import pytest
from helpers import code_of

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.internal.text import from_b64url
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.proof.dpop import ZitadelDPoPSender
from zitadel_auth.testkit.issuer import fake_signer
from zitadel_auth.token.client import ZitadelAuthorizedClient

_API = "https://api.example.com/x"


class _Source:
    def __init__(self, proof=None) -> None:  # type: ignore[no-untyped-def]
        self.proof = proof

    def token(self) -> ZitadelAccessToken:
        return ZitadelAccessToken("tok")


def _client(source, reply=None, **options):  # type: ignore[no-untyped-def]
    sent: list[Request] = []

    def transport(request: Request, timeout: float) -> Response:
        sent.append(request)
        return reply(len(sent)) if reply else Response(200)

    return ZitadelAuthorizedClient(source, transport=transport, **options), sent


def test_AddsTheTokenAndRefusesRedirects() -> None:
    client, sent = _client(_Source())
    client.send(Request(_API))
    assert sent[0].headers.get("authorization") == "Bearer tok"
    redirecting, _ = _client(
        _Source(), lambda count: Response(302, Headers({"location": "https://evil.example.com/"}))
    )
    with pytest.raises(OSError):
        redirecting.send(Request(_API))


def test_NeverSendsTheTokenToAnotherOrigin() -> None:
    client, sent = _client(_Source(), origins=["https://api.example.com"])
    client.send(Request("https://evil.example.com/"))
    assert sent[0].headers.get("authorization") is None


def test_AppliesAProof() -> None:
    client, sent = _client(_Source(ZitadelDPoPSender(fake_signer())))
    client.send(Request(_API))
    assert sent[0].headers.get("dpop")


def test_AddsTheProofOfTheApplicationToAnAuthorizedFetch() -> None:
    client, sent = _client(_Source(ZitadelDPoPSender(fake_signer())))
    client.send(Request(_API))
    assert sent[0].headers.get("authorization") == "DPoP tok" and sent[0].headers.get("dpop")


def test_RefusesPlainHttpAndKeepsOtherOriginsWithoutAToken() -> None:
    client, sent = _client(_Source())
    client.send(Request(_API))
    client.send(Request("https://other.example.com/x"))
    assert [r.headers.get("authorization") for r in sent] == ["Bearer tok", None]
    fresh, _ = _client(_Source())
    assert code_of(lambda: fresh.send(Request("http://api.example.com/x"))) == "config_invalid"
    assert len(sent) == 2


def test_LearnsTheNonceAndSendsAProof() -> None:
    def reply(count: int) -> Response:
        if count > 1:
            return Response(200)
        headers = {"www-authenticate": 'DPoP error="use_dpop_nonce"', "dpop-nonce": "n"}
        return Response(401, Headers(headers))

    client, sent = _client(_Source(ZitadelDPoPSender(fake_signer())), reply)
    assert client.send(Request(_API)).status == 200
    assert len(sent) == 2 and sent[1].headers.get("authorization") == "DPoP tok"


def test_SendsNeitherTheTokenNorAProofThere() -> None:
    client, sent = _client(
        _Source(ZitadelDPoPSender(fake_signer())), origins=["https://api.example.com"]
    )
    client.send(Request("https://evil.example.com/x"))
    assert "dpop" not in sent[0].headers and "authorization" not in sent[0].headers


def test_RefusesARedirectSoTheTokenDoesNotFollowIt() -> None:
    def reply(count: int) -> Response:
        return Response(302, Headers({"location": "https://evil.example.com/"}))

    client, sent = _client(_Source(), reply)
    with pytest.raises(OSError):
        client.send(Request(_API))
    assert len(sent) == 1 and sent[0].headers.get("authorization") == "Bearer tok"


def test_RefusesPlainHttp() -> None:
    client, sent = _client(_Source())
    assert code_of(lambda: client.send(Request("http://api.example.com/x"))) == "config_invalid"
    assert sent == []


def test_LearnsTheNonceSendsTheBodyAgainAndKeepsTheNonce() -> None:
    def reply(count: int) -> Response:
        if count > 1:
            return Response(200)
        headers = {"www-authenticate": 'DPoP error="use_dpop_nonce"', "dpop-nonce": "n"}
        return Response(401, Headers(headers))

    client, sent = _client(_Source(ZitadelDPoPSender(fake_signer())), reply)
    client.send(Request(_API, "POST", body=b"order"))
    assert [request.body for request in sent] == [b"order", b"order"]
    client.send(Request(_API))
    assert len(sent) == 3
    proof = sent[2].headers.get("dpop") or ""
    assert json.loads(from_b64url(proof.split(".")[1]))["nonce"] == "n"


def test_TriesOnlyOnceMore() -> None:
    def reply(count: int) -> Response:
        headers = {"www-authenticate": 'DPoP error="use_dpop_nonce"', "dpop-nonce": "n"}
        return Response(401, Headers(headers))

    client, sent = _client(_Source(ZitadelDPoPSender(fake_signer())), reply)
    assert client.send(Request(_API)).status == 401
    assert len(sent) == 2
