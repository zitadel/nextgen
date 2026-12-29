from zitadel_auth.credential.token import ZitadelAccessToken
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


def test_ClientSendsTheTokenToOneOriginOnly() -> None:
    client, sent = _client(_Source())
    client.send(Request(_API))
    client.send(Request("https://other.example.com/x"))
    assert [r.headers.get("authorization") for r in sent] == ["Bearer tok", None]


def test_ClientSendsAProofAndTheNonce() -> None:
    def reply(count: int) -> Response:
        if count > 1:
            return Response(200)
        headers = {"www-authenticate": 'DPoP error="use_dpop_nonce"', "dpop-nonce": "n"}
        return Response(401, Headers(headers))

    client, sent = _client(_Source(ZitadelDPoPSender(fake_signer())), reply)
    assert client.send(Request(_API)).status == 200
    assert len(sent) == 2 and sent[1].headers.get("authorization") == "DPoP tok"


def test_AProofNeverGoesToAnotherOrigin() -> None:
    client, sent = _client(
        _Source(ZitadelDPoPSender(fake_signer())), origins=["https://api.example.com"]
    )
    client.send(Request("https://evil.example.com/x"))
    assert "dpop" not in sent[0].headers and "authorization" not in sent[0].headers
