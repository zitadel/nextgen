import json
from urllib.parse import parse_qsl, urlsplit

import pytest
import vectors

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.client.address import is_private_address
from zitadel_auth.client.client import ZitadelMcpClient, ZitadelMcpClientOptions
from zitadel_auth.client.store import ZitadelMemoryTokenStore
from zitadel_auth.client.testkit import token_store_contract
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_ADDRESSES = vectors.load("addresses")
_SERVER = "https://tools.example.com/mcp"


@pytest.mark.parametrize("address", _ADDRESSES["private"])
def test_OnlyPublicAddressesAreDialed(address: str) -> None:
    assert is_private_address(address)


@pytest.mark.parametrize("address", _ADDRESSES["public"])
def test_PublicAddressesAreDialed(address: str) -> None:
    assert not is_private_address(address)


def _client(issuer: ZitadelFakeIssuer) -> ZitadelMcpClient:
    def transport(request: Request, timeout: float) -> Response:
        url = urlsplit(request.url)
        if url.netloc != "tools.example.com":
            return issuer(request, timeout)
        if url.path.startswith("/.well-known/"):
            document = {"resource": _SERVER, "authorization_servers": [issuer.issuer]}
            return Response(200, Headers(), json.dumps(document).encode())
        if "authorization" in request.headers:
            return Response(200, Headers(), b"ok")
        return Response(401, Headers({"www-authenticate": "Bearer"}))

    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=transport, clock=issuer.clock))
    return ZitadelMcpClient(auth, ZitadelMcpClientOptions(store=ZitadelMemoryTokenStore()))


def test_ConnectLogsInAndCallsTheServer() -> None:
    issuer = ZitadelFakeIssuer()
    client = _client(issuer)
    with pytest.raises(ZitadelAuthError) as raised:
        client.connect(_SERVER, owner="ada")
    assert raised.value.code == "login_required"
    query = dict(parse_qsl(urlsplit(str(raised.value.login_url)).query))
    assert query["resource"] == _SERVER and query["code_challenge_method"] == "S256"
    back = issuer(Request(str(raised.value.login_url)))
    callback = Request(back.headers.get("location") or "")
    assert client.finish(callback, owner="ada") == _SERVER
    send = client.connect(_SERVER, owner="ada")
    assert send(Request(_SERVER, "POST", Headers(), b"{}")).body == b"ok"
    with pytest.raises(ZitadelAuthError):
        client.finish(callback, owner="ada")


@pytest.mark.parametrize(
    "server", ["http://tools.example.com/mcp", "https://127.0.0.1/mcp", "https://[::1]/mcp"]
)
def test_ConnectRefusesPrivateAndPlainAddresses(server: str) -> None:
    with pytest.raises(ZitadelAuthError):
        _client(ZitadelFakeIssuer()).connect(server, owner="ada")


def test_TheTokenStaysBelowTheServerAddress() -> None:
    client = _client(ZitadelFakeIssuer())
    send = client.connect_service(_SERVER)
    for url in ("https://evil.example.com/mcp", "https://tools.example.com/other"):
        with pytest.raises(ZitadelAuthError):
            send(Request(url))


@pytest.mark.parametrize(
    "case", token_store_contract(ZitadelMemoryTokenStore), ids=lambda c: c.name
)
def test_MemoryTokenStore(case) -> None:
    case.run()
