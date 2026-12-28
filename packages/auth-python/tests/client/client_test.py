import datetime
import gc
import http.server
import json
import ssl
import threading
from collections.abc import Callable
from pathlib import Path
from typing import Any
from urllib.parse import parse_qsl, urlsplit

import pytest
from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.x509.oid import NameOID

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.client import address as address_module
from zitadel_auth.client import client as client_module
from zitadel_auth.client.address import is_private_address
from zitadel_auth.client.client import ZitadelMcpClient, ZitadelMcpClientOptions
from zitadel_auth.client.store import ZitadelMemoryTokenStore
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_ADDRESSES = {
    "private": [
        "0.0.0.0",
        "0.1.2.3",
        "10.0.0.1",
        "100.64.0.1",
        "100.100.100.200",
        "127.0.0.1",
        "169.254.169.254",
        "172.16.0.1",
        "192.0.0.192",
        "192.0.2.1",
        "192.88.99.1",
        "192.168.1.1",
        "198.18.0.1",
        "198.19.255.1",
        "198.51.100.1",
        "203.0.113.1",
        "224.0.0.1",
        "240.0.0.1",
        "255.255.255.255",
        "::",
        "::1",
        "::127.0.0.1",
        "::ffff:127.0.0.1",
        "64:ff9b::a9fe:a9fe",
        "64:ff9b:1::a00:1",
        "100::1",
        "2001::1",
        "2001:db8::1",
        "2002:7f00:1::",
        "3fff::1",
        "fc00::1",
        "fd00::1",
        "fe80::1",
        "fec0::1",
        "ff02::1",
    ],
    "public": [
        "1.1.1.1",
        "8.8.8.8",
        "100.128.0.1",
        "193.0.0.1",
        "2001:4860:4860::8888",
        "2606:4700:4700::1111",
    ],
}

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


def _certificate(tmp_path: Path) -> tuple[str, str]:
    key = ec.generate_private_key(ec.SECP256R1())
    name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "pinned.test")])
    now = datetime.datetime.now(datetime.UTC)
    certificate = (
        x509.CertificateBuilder()
        .subject_name(name)
        .issuer_name(name)
        .public_key(key.public_key())
        .serial_number(1)
        .not_valid_before(now - datetime.timedelta(days=1))
        .not_valid_after(now + datetime.timedelta(days=1))
        .add_extension(x509.SubjectAlternativeName([x509.DNSName("pinned.test")]), False)
        .add_extension(x509.BasicConstraints(ca=True, path_length=None), True)
        .sign(key, hashes.SHA256())
    )
    cert, secret = tmp_path / "cert.pem", tmp_path / "key.pem"
    cert.write_bytes(certificate.public_bytes(serialization.Encoding.PEM))
    secret.write_bytes(
        key.private_bytes(
            serialization.Encoding.PEM,
            serialization.PrivateFormat.PKCS8,
            serialization.NoEncryption(),
        )
    )
    return str(cert), str(secret)


def _an_event_stream_releases_its_socket(port: int, monkeypatch: pytest.MonkeyPatch) -> None:
    with monkeypatch.context() as patch:
        patch.setattr(address_module, "resolve_host", lambda host: ["127.0.0.1"])
        patch.setattr(address_module, "is_private_address", lambda address: False)
        request = Request(f"https://pinned.test:{port}/events", live=True)
        answer = address_module.checked_transport(request, 5)
    assert answer.stream is not None
    sock = answer.stream._answer.reader._sock  # type: ignore[attr-defined]
    gc.disable()
    try:
        assert b"".join(answer.stream) == b"data: 1\n\n"
        assert sock.fileno() == -1
    finally:
        gc.enable()


def test_OnlyPublicAddressesAreDialed(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    for address in _ADDRESSES["private"]:
        assert is_private_address(address), address
    for address in _ADDRESSES["public"]:
        assert not is_private_address(address), address
    # The connection goes to the checked address, with the TLS name and Host of the server.
    cert, key = _certificate(tmp_path)
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(cert, key)
    names: list[str | None] = []
    context.sni_callback = lambda sock, name, ctx: names.append(name)
    hosts: list[str | None] = []

    class Handler(http.server.BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            if self.path == "/events":
                # Kept alive, so that nothing but the client closes the socket.
                self.protocol_version = "HTTP/1.1"
                self.send_response(200)
                self.send_header("content-type", "text/event-stream")
                self.send_header("content-length", "9")
                self.end_headers()
                self.wfile.write(b"data: 1\n\n")
                return
            hosts.append(self.headers["host"])
            self.send_response(302)
            self.send_header("location", "https://elsewhere.test/")
            self.end_headers()

        def log_message(self, *args: object) -> None:
            pass

    server = http.server.HTTPServer(("127.0.0.1", 0), Handler)
    server.socket = context.wrap_socket(server.socket, server_side=True)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    port = server.server_port
    trusted = ssl.create_default_context(cafile=cert)
    monkeypatch.setattr(address_module.ssl, "create_default_context", lambda: trusted)
    try:
        connection = address_module._Pinned("pinned.test", port, "127.0.0.1", 5)
        connection.request("GET", "/")
        assert connection.getresponse().status == 302
        connection.close()
        assert names == ["pinned.test"] and hosts == [f"pinned.test:{port}"]
        _an_event_stream_releases_its_socket(port, monkeypatch)
    finally:
        server.shutdown()
        server.server_close()
    # A name that leads to a private address is never dialed.
    monkeypatch.setattr(address_module, "resolve_host", lambda host: ["93.184.216.34", "10.0.0.1"])
    with pytest.raises(ZitadelAuthError, match="server_refused"):
        address_module.checked_transport(Request("https://mixed.example.com/"), 1)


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
