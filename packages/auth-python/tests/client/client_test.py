import json
from collections.abc import Callable
from typing import Any
from urllib.parse import parse_qsl, urlsplit

import pytest

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.client import client as client_module
from zitadel_auth.client.client import ZitadelMcpClient, ZitadelMcpClientOptions
from zitadel_auth.client.store import ZitadelMemoryTokenStore
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_APP_CLIENT_DATA = {
    "cases": [
        {
            "name": "the listed origin",
            "listed": ["https://mcp.example.com"],
            "server": "https://mcp.example.com/mcp",
            "used": True,
        },
        {
            "name": "a trailing slash",
            "listed": ["https://mcp.example.com/"],
            "server": "https://mcp.example.com/mcp",
            "used": True,
        },
        {
            "name": "the default port",
            "listed": ["https://mcp.example.com:443"],
            "server": "https://mcp.example.com/mcp",
            "used": True,
        },
        {
            "name": "another letter case",
            "listed": ["https://MCP.example.com"],
            "server": "https://mcp.example.com/mcp",
            "used": True,
        },
        {
            "name": "a local server",
            "listed": ["http://localhost:3000"],
            "server": "http://localhost:3000/mcp",
            "used": True,
        },
        {
            "name": "an empty list",
            "listed": [],
            "server": "https://mcp.example.com/mcp",
            "used": False,
        },
        {
            "name": "another host",
            "listed": ["https://mcp.example.com"],
            "server": "https://other.example.com/mcp",
            "used": False,
        },
        {
            "name": "a subdomain",
            "listed": ["https://example.com"],
            "server": "https://mcp.example.com/mcp",
            "used": False,
        },
        {
            "name": "a longer host",
            "listed": ["https://mcp.example.com"],
            "server": "https://mcp.example.com.other.test/mcp",
            "used": False,
        },
        {
            "name": "another port",
            "listed": ["https://mcp.example.com"],
            "server": "https://mcp.example.com:8443/mcp",
            "used": False,
        },
        {
            "name": "another scheme",
            "listed": ["https://localhost:3000"],
            "server": "http://localhost:3000/mcp",
            "used": False,
        },
    ],
    "refused": [
        "",
        "mcp.example.com",
        "http://mcp.example.com",
        "ftp://mcp.example.com",
        "https://mcp.example.com/mcp",
        "https://mcp.example.com?a=1",
        "https://mcp.example.com#a",
        "https://user@mcp.example.com",
        "https://*.example.com",
    ],
}

_SERVER = "https://tools.example.com/mcp"


@pytest.fixture(autouse=True)
def _names_resolve(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(client_module, "resolve_host", lambda host: ["93.184.216.34"])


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
    options = ZitadelMcpClientOptions(
        store=ZitadelMemoryTokenStore(), app_client_servers=["https://tools.example.com"]
    )
    return ZitadelMcpClient(auth, options)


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
    # The application's client is only for the servers it named.
    issuer = ZitadelFakeIssuer()
    config = issuer.config(client_secret=ZitadelSecret("0123456789abcdef0123456789abcdef"))
    auth = ZitadelAuth(config, ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    unnamed = ZitadelMcpClient(auth, ZitadelMcpClientOptions(store=ZitadelMemoryTokenStore()))
    with pytest.raises(ZitadelAuthError, match="server_refused"):
        unnamed.connect(_SERVER, owner="ada")


def test_TheTransportOfTheApplicationGetsTheCheckedAddress() -> None:
    issuer = ZitadelFakeIssuer()
    seen: list[str | None] = []

    def transport(request: Request, timeout: float) -> Response:
        seen.append(request.pinned_address)
        return Response(200, Headers(), b"ok")

    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=transport, clock=issuer.clock))
    client = ZitadelMcpClient(auth, ZitadelMcpClientOptions(store=ZitadelMemoryTokenStore()))
    client._guarded(Request("https://93.184.216.34/mcp"))
    assert seen == ["93.184.216.34"]


def test_TheTokenStaysBelowTheServerAddress() -> None:
    client = _client(ZitadelFakeIssuer())
    send = client.connect_service(_SERVER)
    for url in ("https://evil.example.com/mcp", "https://tools.example.com/other"):
        with pytest.raises(ZitadelAuthError):
            send(Request(url))


def test_RenewalAndStepUps() -> None:
    issuer = ZitadelFakeIssuer()
    state: dict[str, Any] = {"status": 200, "challenge": "", "reject": False, "seen": []}

    def transport(request: Request, timeout: float) -> Response:
        url = urlsplit(request.url)
        if url.netloc != "tools.example.com":
            return issuer(request, timeout)
        if url.path.startswith("/.well-known/"):
            document = {
                "resource": _SERVER,
                "authorization_servers": [issuer.issuer],
                "scopes_supported": [
                    "read",
                    "x urn:zitadel:iam:org:project:id:zitadel:aud",
                    "URN:Zitadel:iam:user",
                    "team:other",
                    "idp:evil",
                ],
            }
            return Response(200, Headers(), json.dumps(document).encode())
        token = request.headers.get("authorization")
        if token is None:
            return Response(401)
        state["seen"].append(token)
        if state["reject"]:
            state["reject"] = False
            return Response(401, Headers({"www-authenticate": 'Bearer error="invalid_token"'}))
        headers = {} if state["status"] == 200 else {"www-authenticate": state["challenge"]}
        return Response(state["status"], Headers(headers))

    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=transport, clock=issuer.clock))

    def build(**options: Any) -> ZitadelMcpClient:
        return ZitadelMcpClient(
            auth,
            ZitadelMcpClientOptions(
                store=ZitadelMemoryTokenStore(),
                app_client_servers=["https://tools.example.com"],
                **options,
            ),
        )

    def login(client: ZitadelMcpClient, work: Callable[[], Any]) -> str:
        with pytest.raises(ZitadelAuthError, match="login_required") as raised:
            work()
        address = str(raised.value.login_url)
        back = issuer(Request(address)).headers.get("location") or ""
        client.finish(Request(back), owner="u")
        return dict(parse_qsl(urlsplit(address).query)).get("scope", "")

    # A server picks the scopes that it asks for, so it must not pick those of ZITADEL.
    client = build()
    asked = login(client, lambda: client.connect(_SERVER, owner="u"))
    assert asked.startswith("read x") and "urn:" not in asked.lower() and "team:" not in asked

    def call() -> int:
        return client.connect(_SERVER, owner="u")(Request(_SERVER)).status

    for _ in range(3):
        state.update(status=403, challenge='Bearer error="insufficient_scope", scope="more"')
        asked = login(client, call)
        assert "more" in asked.split()
        state.update(status=200)
        assert call() == 200
    before = state["seen"][-1]
    state["reject"] = True
    assert call() == 200 and state["seen"][-1] != before
    # A refused renewal starts a new login.
    issuer.end_logins()
    state["reject"] = True
    with pytest.raises(ZitadelAuthError, match="login_required"):
        call()


def _listed(case: dict) -> None:
    issuer = ZitadelFakeIssuer()
    server = case["server"]

    def transport(request: Request, timeout: float) -> Response:
        url = urlsplit(request.url)
        if request.url.startswith(issuer.issuer):
            return issuer(request, timeout)
        if url.path.startswith("/.well-known/"):
            document = {"resource": server, "authorization_servers": [issuer.issuer]}
            return Response(200, Headers(), json.dumps(document).encode())
        return Response(401, Headers({"www-authenticate": "Bearer"}))

    local = ("localhost",) if server.startswith("http://") else ()
    wiring = ZitadelAuthOptions(
        transport=transport, clock=issuer.clock, allowed_private_hosts=local
    )
    auth = ZitadelAuth(issuer.config(), wiring)
    options = ZitadelMcpClientOptions(
        store=ZitadelMemoryTokenStore(), app_client_servers=case["listed"]
    )
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelMcpClient(auth, options).connect(server, owner="u")
    if case["used"]:
        query = dict(parse_qsl(urlsplit(str(raised.value.login_url)).query))
        assert query.get("client_id") == issuer.client_id, (case["name"], raised.value)
    else:
        assert raised.value.code == "server_refused" and raised.value.login_url is None


def _a_store_of_your_own_needs_secrets() -> None:
    class Shared:
        put = take = get = staticmethod(lambda *args: None)

    issuer = ZitadelFakeIssuer()
    config = issuer.config(redirect_url=None, secrets=None, lifetime=None)
    auth = ZitadelAuth(config, ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    redirect = "https://app.example.com/callback"
    options = ZitadelMcpClientOptions(store=Shared(), redirect_url=redirect)
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelMcpClient(auth, options)
    assert (raised.value.code, raised.value.setting) == ("config_invalid", "secrets")
    memory = ZitadelMemoryTokenStore()
    ZitadelMcpClient(auth, ZitadelMcpClientOptions(store=memory, redirect_url=redirect))


def test_AppClientServerVectors() -> None:
    _a_store_of_your_own_needs_secrets()
    for case in _APP_CLIENT_DATA["cases"]:
        _listed(case)
    for entry in _APP_CLIENT_DATA["refused"]:
        options = ZitadelMcpClientOptions(app_client_servers=[entry])
        with pytest.raises(ZitadelAuthError) as raised:
            ZitadelMcpClient(ZitadelAuth(ZitadelFakeIssuer().config()), options)
        assert (raised.value.code, raised.value.setting) == ("config_invalid", "appClientServers")
    issuer = ZitadelFakeIssuer()
    config = ZitadelAuthConfig(
        issuer=issuer.config().issuer,
        project_id="p",
        project_secret=ZitadelSecret("0123456789abcdef0123456789abcdef"),
        redirect_url="https://app.example.com/callback",
    )
    auth = ZitadelAuth(config, ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelMcpClient(auth, ZitadelMcpClientOptions(store=ZitadelMemoryTokenStore()))
