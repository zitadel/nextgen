import json
from urllib.parse import urlsplit

import fixture
import pytest
from mcp_server_test import call, serve

from zitadel_auth.client.client import ZitadelMcpClient, ZitadelMcpClientOptions
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.port import urllib_transport
from zitadel_auth.port.transport import Headers, Request, Response


def _client(app: fixture.App, address: str) -> ZitadelMcpClient:
    origin = address.removesuffix("/mcp")
    return ZitadelMcpClient(app.auth, ZitadelMcpClientOptions(app_client_servers=[origin]))


def test_LogsInAndReachesAProtectedServer() -> None:
    app = fixture.App(allowed_private_hosts=("127.0.0.1",))
    address = serve(app)
    client = _client(app, address)
    with pytest.raises(ZitadelAuthError) as raised:
        client.connect(address, owner="ada")
    location = app.send(str(raised.value.login_url))[1]["location"]
    assert urlsplit(location).path == "/auth/callback"
    assert client.finish(Request(location), owner="ada") == address
    assert call(client.connect(address, owner="ada"), address) == "none"


def test_RefusesAServerWithAPrivateAddress() -> None:
    app = fixture.App()
    address = serve(app)
    with pytest.raises(ZitadelAuthError) as raised:
        _client(app, address).connect(address, owner="ada")
    assert raised.value.login_url is None


def test_RefusesOneThatIsNotAllowed() -> None:
    def transport(request: Request, timeout: float) -> Response:
        if urlsplit(request.url).hostname != "orders.example.com":
            return urllib_transport(request, timeout)
        if "oauth-protected-resource" in request.url:
            body = {"resource": fixture.API, "authorization_servers": ["https://other.example.com"]}
            return Response(
                200, Headers({"content-type": "application/json"}), json.dumps(body).encode()
            )
        return Response(401)

    app = fixture.App(
        transport=transport,
        allowed_private_hosts=("orders.example.com", "localhost", "127.0.0.1"),
    )
    client = ZitadelMcpClient(
        app.auth, ZitadelMcpClientOptions(allowed_issuers=[app.auth.config.issuer])
    )
    with pytest.raises(ZitadelAuthError) as raised:
        client.connect(fixture.API, owner="ada")
    assert raised.value.code == "issuer_not_allowed"
