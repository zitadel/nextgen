from urllib.parse import urlsplit

import fixture
import pytest
from mcp_server_test import call, serve

from zitadel_auth.client.client import ZitadelMcpClient, ZitadelMcpClientOptions
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.transport import Request


def _client(app: fixture.App, address: str) -> ZitadelMcpClient:
    origin = address.removesuffix("/mcp")
    return ZitadelMcpClient(app.auth, ZitadelMcpClientOptions(app_client_servers=[origin]))


def test_AnAgentLogsInBeforeItCallsAnMCPServer() -> None:
    app = fixture.App(allowed_private_hosts=("127.0.0.1",))
    address = serve(app)
    client = _client(app, address)
    with pytest.raises(ZitadelAuthError) as raised:
        client.connect(address, owner="ada")
    location = app.send(str(raised.value.login_url))[1]["location"]
    assert urlsplit(location).path == "/auth/callback"
    assert client.finish(Request(location), owner="ada") == address
    assert call(client.connect(address, owner="ada"), address) == "none"


def test_AnAgentDoesNotCallALoginServerOnAPrivateAddress() -> None:
    app = fixture.App()
    address = serve(app)
    with pytest.raises(ZitadelAuthError) as raised:
        _client(app, address).connect(address, owner="ada")
    assert raised.value.login_url is None
