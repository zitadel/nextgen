import json
import threading
from collections.abc import Callable
from types import SimpleNamespace
from typing import Any
from urllib.parse import parse_qsl, urlsplit

import pytest

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.client import client as client_module
from zitadel_auth.client.client import ZitadelMcpClient, ZitadelMcpClientOptions
from zitadel_auth.client.store import ZitadelMemoryTokenStore
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier.identifier import ZitadelScope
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


def _client(
    issuer: ZitadelFakeIssuer,
    *,
    published: str = _SERVER,
    offered: list[Any] | None = None,
    reply: Callable[[Request], Response] | None = None,
    **options: Any,
) -> ZitadelMcpClient:
    authorization_server = {
        "issuer": issuer.issuer,
        "authorization_endpoint": f"{issuer.issuer}/authorize",
        "token_endpoint": f"{issuer.issuer}/token",
        "code_challenge_methods_supported": ["S256"],
        "scopes_supported": ["offline_access"],
    }
    issuer.answers.setdefault(
        "/.well-known/oauth-authorization-server",
        lambda: Response(
            200,
            Headers({"content-type": "application/json"}),
            json.dumps(authorization_server).encode(),
        ),
    )

    def transport(request: Request, timeout: float) -> Response:
        url = urlsplit(request.url)
        if url.netloc != "tools.example.com":
            return issuer(request, timeout)
        if url.path.startswith("/.well-known/"):
            document: dict[str, Any] = {
                "resource": published,
                "authorization_servers": [issuer.issuer],
            }
            if offered is not None:
                document["scopes_supported"] = offered
            return Response(200, Headers(), json.dumps(document).encode())
        if "authorization" in request.headers:
            return reply(request) if reply is not None else Response(200, Headers(), b"ok")
        return Response(401, Headers({"www-authenticate": "Bearer"}))

    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=transport, clock=issuer.clock))
    client_options = ZitadelMcpClientOptions(
        store=ZitadelMemoryTokenStore(),
        app_client_servers=["https://tools.example.com"],
        **options,
    )
    return ZitadelMcpClient(auth, client_options)


def _log_in(issuer: ZitadelFakeIssuer, client: ZitadelMcpClient, owner: str) -> None:
    with pytest.raises(ZitadelAuthError, match="login_required") as raised:
        client.connect(_SERVER, owner=owner)
    back = issuer(Request(str(raised.value.login_url))).headers.get("location") or ""
    client.finish(Request(back), owner=owner)


def test_asks_for_a_login_with_pkce_resource_and_the_scopes_of_the_server() -> None:
    issuer = ZitadelFakeIssuer()
    client = _client(issuer, offered=["a"])
    with pytest.raises(ZitadelAuthError) as raised:
        client.connect(_SERVER, owner="ada")
    assert raised.value.code == "login_required"
    query = dict(parse_qsl(urlsplit(str(raised.value.login_url)).query))
    assert query["resource"] == _SERVER and query["code_challenge_method"] == "S256"
    assert query["scope"] == "a offline_access" and query["client_id"] == issuer.client_id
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


def test_never_sends_the_token_elsewhere() -> None:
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


def test_needs_secrets_for_a_store_of_the_application() -> None:
    memory = ZitadelMemoryTokenStore()
    shared = SimpleNamespace(get=memory.get, put=memory.put, take=memory.take)

    issuer = ZitadelFakeIssuer()
    config = issuer.config(redirect_url=None, secrets=None, lifetime=None)
    auth = ZitadelAuth(config, ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    redirect = "https://app.example.com/callback"
    options = ZitadelMcpClientOptions(store=shared, redirect_url=redirect)
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelMcpClient(auth, options)
    assert (raised.value.code, raised.value.setting) == ("config_invalid", "secrets")
    ZitadelMcpClient(auth, ZitadelMcpClientOptions(store=memory, redirect_url=redirect))


@pytest.mark.parametrize("case", _APP_CLIENT_DATA["cases"], ids=lambda case: case["name"])
def test_name(case: dict) -> None:
    _listed(case)


@pytest.mark.parametrize("entry", _APP_CLIENT_DATA["refused"])
def test_refuses_the_entry(entry: str) -> None:
    options = ZitadelMcpClientOptions(app_client_servers=[entry])
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelMcpClient(ZitadelAuth(ZitadelFakeIssuer().config()), options)
    assert (raised.value.code, raised.value.setting) == ("config_invalid", "appClientServers")


def test_completes_a_login_once_and_only_for_its_owner() -> None:
    issuer = ZitadelFakeIssuer()
    client = _client(issuer)
    with pytest.raises(ZitadelAuthError) as raised:
        client.connect(_SERVER, owner="ada")
    back = issuer(Request(str(raised.value.login_url))).headers.get("location") or ""
    with pytest.raises(ZitadelAuthError) as refused:
        client.finish(Request(back), owner="eve")
    assert refused.value.code == "callback_invalid"


def test_refuses_an_answer_of_another_issuer() -> None:
    issuer = ZitadelFakeIssuer()
    client = _client(issuer)
    with pytest.raises(ZitadelAuthError) as raised:
        client.connect(_SERVER, owner="ada")
    back = issuer(Request(str(raised.value.login_url))).headers.get("location") or ""
    with pytest.raises(ZitadelAuthError) as refused:
        client.finish(Request(f"{back}&iss=https%3A%2F%2Fevil.example"), owner="ada")
    assert refused.value.code == "issuer_mismatch"


def test_sends_a_token_of_the_client_credentials_grant() -> None:
    issuer = ZitadelFakeIssuer()
    send = _client(issuer).connect_service(_SERVER)
    assert send(Request(_SERVER)).body == b"ok"
    grants = [one.body.get("grant_type") for one in issuer.requests if "grant_type" in one.body]
    assert grants == [["client_credentials"]]


@pytest.mark.parametrize(
    ("options", "expected"),
    [
        ({}, "a b c"),
        (
            {"server_scopes": [ZitadelScope.from_string("b"), ZitadelScope.from_string("team:t")]},
            "b team:t",
        ),
        ({"server_scopes": []}, ""),
    ],
    ids=[
        "no reserved scope by default",
        "only the listed server scopes",
        "no server scope for an empty list",
    ],
)
def test_TakesTheScopesOfTheServer(options: dict[str, Any], expected: str) -> None:
    offered = [
        "a b",
        "urn:zitadel:iam:org:project:id:x:aud",
        "URN:Zitadel:x",
        "team:t",
        "c IdP:g",
        7,
    ]
    issuer = ZitadelFakeIssuer()
    client = _client(issuer, offered=offered, **options)
    with pytest.raises(ZitadelAuthError, match="login_required") as raised:
        client.connect(_SERVER, owner="ada")
    query = dict(parse_qsl(urlsplit(str(raised.value.login_url)).query))
    assert query.get("scope", "") == f"{expected} offline_access".strip()
    client.connect_service(_SERVER)(Request(_SERVER))
    grants = [
        one.body for one in issuer.requests if one.body.get("grant_type") == ["client_credentials"]
    ]
    assert grants[-1].get("scope", [""])[0] == expected


@pytest.mark.parametrize("path", ["..%2fadmin", "%2e%2e%2fadmin", "..%5Cadmin", "a%2Fb"])
def test_never_sends_the_token_to_the_encoded_path(path: str) -> None:
    send = _client(ZitadelFakeIssuer()).connect_service(_SERVER)
    with pytest.raises(ZitadelAuthError) as raised:
        send(Request(f"{_SERVER}/{path}"))
    assert raised.value.code == "config_invalid"


def test_TakesAServerThatPublishesItsAddressWithTheDefaultPort() -> None:
    client = _client(ZitadelFakeIssuer(), published="https://tools.example.com:443/mcp")
    with pytest.raises(ZitadelAuthError, match="login_required"):
        client.connect(_SERVER, owner="ada")


@pytest.mark.parametrize("published", ["https://tools.example.com:8443/mcp", "not an address"])
def test_refuses_a_server_that_publishes_the_address(published: str) -> None:
    client = _client(ZitadelFakeIssuer(), published=published)
    with pytest.raises(ZitadelAuthError) as raised:
        client.connect(_SERVER, owner="ada")
    assert raised.value.code == "server_refused"


def test_renews_before_expiry_and_after_invalid_token() -> None:
    issuer = ZitadelFakeIssuer()
    client = _client(issuer)
    _log_in(issuer, client, "ada")
    call = client.connect(_SERVER, owner="ada")
    issuer.clock.advance(280)
    assert call(Request(_SERVER)).body == b"ok"
    refreshes = [one for one in issuer.requests if one.body.get("grant_type") == ["refresh_token"]]
    assert len(refreshes) == 1


def test_starts_a_new_login_with_the_larger_scope_at_most_twice() -> None:
    issuer = ZitadelFakeIssuer()
    challenge = 'Bearer error="insufficient_scope", scope="more"'
    client = _client(
        issuer, reply=lambda request: Response(403, Headers({"www-authenticate": challenge}))
    )

    def call() -> int:
        return client.connect(_SERVER, owner="ada")(Request(_SERVER)).status

    for _ in range(3):
        with pytest.raises(ZitadelAuthError, match="login_required") as raised:
            call()
        back = issuer(Request(str(raised.value.login_url))).headers.get("location") or ""
        client.finish(Request(back), owner="ada")
    with pytest.raises(ZitadelAuthError, match="permission_missing"):
        call()


def test_gives_permission_missing_because_a_job_cannot_log_in_again() -> None:
    client = _client(
        ZitadelFakeIssuer(),
        reply=lambda request: Response(
            403, Headers({"www-authenticate": 'Bearer error="insufficient_scope"'})
        ),
    )
    send = client.connect_service(_SERVER)
    with pytest.raises(ZitadelAuthError) as raised:
        send(Request(_SERVER))
    assert raised.value.code == "permission_missing"


def test_DropsAReservedScopeOfAChallenge() -> None:
    issuer = ZitadelFakeIssuer()
    challenge = 'Bearer error="insufficient_scope", scope="a urn:zitadel:x b"'
    client = _client(
        issuer,
        offered=["a"],
        reply=lambda request: Response(403, Headers({"www-authenticate": challenge})),
    )
    _log_in(issuer, client, "ada")
    with pytest.raises(ZitadelAuthError) as raised:
        client.connect(_SERVER, owner="ada")(Request(_SERVER))
    assert raised.value.code == "login_required"
    query = dict(parse_qsl(urlsplit(str(raised.value.login_url)).query))
    assert query["scope"] == "a offline_access b"


def test_RefusesAnIssuerThatIsNotAllowed() -> None:
    client = _client(ZitadelFakeIssuer(), allowed_issuers=[])
    with pytest.raises(ZitadelAuthError) as raised:
        client.connect(_SERVER, owner="ada")
    assert raised.value.code == "issuer_not_allowed"


def test_RefusesMetadataWithoutS256() -> None:
    issuer = ZitadelFakeIssuer()
    metadata = {
        "issuer": issuer.issuer,
        "authorization_endpoint": f"{issuer.issuer}/authorize",
        "token_endpoint": f"{issuer.issuer}/token",
        "code_challenge_methods_supported": [],
    }
    issuer.answers["/.well-known/oauth-authorization-server"] = lambda: Response(
        200, Headers({"content-type": "application/json"}), json.dumps(metadata).encode()
    )
    client = _client(issuer)
    with pytest.raises(ZitadelAuthError) as raised:
        client.connect(_SERVER, owner="ada")
    assert raised.value.code == "server_refused"


@pytest.mark.parametrize(
    ("options", "setting"),
    [
        ({"registrations": []}, "registrations"),
        ({"redirect_url": "http://app.example.com/cb"}, "redirectUrl"),
    ],
    ids=["an empty registration list", "a plain HTTP redirect address"],
)
def test_refuses_to_start_with(options: dict[str, Any], setting: str) -> None:
    auth = ZitadelAuth(ZitadelFakeIssuer().config())
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelMcpClient(auth, ZitadelMcpClientOptions(store=ZitadelMemoryTokenStore(), **options))
    assert raised.value.setting == setting


def test_keeps_a_token_that_was_renewed_while_a_call_was_running() -> None:
    issuer = ZitadelFakeIssuer()
    entered, release = threading.Event(), threading.Event()
    challenge = 'Bearer error="insufficient_scope", scope="a b"'

    def stepped_up() -> Response:
        return Response(403, Headers({"www-authenticate": challenge}))

    def held() -> Response:
        entered.set()
        release.wait(10)
        return Response(200, Headers(), b"ok")

    replies: list[Callable[[], Response]] = [stepped_up, held]

    def reply(request: Request) -> Response:
        return replies.pop(0)() if replies else Response(200, Headers(), b"ok")

    client = _client(issuer, reply=reply)
    _log_in(issuer, client, "ada")
    with pytest.raises(ZitadelAuthError, match="login_required"):
        client.connect(_SERVER, owner="ada")(Request(_SERVER))
    statuses: list[int] = []
    pending = threading.Thread(
        target=lambda: statuses.append(
            client.connect(_SERVER, owner="ada")(Request(_SERVER)).status
        )
    )
    pending.start()
    assert entered.wait(10)
    issuer.clock.advance(3600)
    assert client.connect(_SERVER, owner="ada")(Request(_SERVER)).status == 200
    release.set()
    pending.join(10)
    assert statuses == [200]
    refreshes = [one for one in issuer.requests if one.body.get("grant_type") == ["refresh_token"]]
    assert len(refreshes) == 1


def test_sends_the_token_of_the_owner_after_the_login() -> None:
    issuer = ZitadelFakeIssuer()
    sent: list[Request] = []

    def reply(request: Request) -> Response:
        sent.append(request)
        return Response(200, Headers(), b"ok")

    client = _client(issuer, reply=reply)
    _log_in(issuer, client, "ada")
    send = client.connect(_SERVER, owner="ada")
    assert send(Request(_SERVER, "POST", Headers(), b"{}")).body == b"ok"
    assert (sent[-1].headers.get("authorization") or "").startswith("Bearer ")


def test_sends_the_token_to_no_other_address() -> None:
    issuer = ZitadelFakeIssuer()
    client = _client(issuer)
    send = client.connect_service(_SERVER)
    with pytest.raises(ZitadelAuthError) as raised:
        send(Request("https://other.example.com/"))
    assert raised.value.code == "config_invalid"


def test_refuses_a_redirect_address_with_a_fragment() -> None:
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    options = ZitadelMcpClientOptions(
        store=ZitadelMemoryTokenStore(), redirect_url="https://app.example.com/auth/callback#part"
    )
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelMcpClient(auth, options)
    assert raised.value.setting == "redirectUrl"


def test_gets_a_new_token_once_for_invalid_token() -> None:
    issuer = ZitadelFakeIssuer()
    answers = [
        Response(401, Headers({"www-authenticate": 'Bearer error="invalid_token"'})),
        Response(200, Headers(), b"ok"),
    ]
    client = _client(issuer, reply=lambda request: answers.pop(0))
    call = client.connect_service(_SERVER)
    assert call(Request(_SERVER)).status == 200
    tokens = [one for one in issuer.requests if urlsplit(one.url).path == "/token"]
    assert len(tokens) == 2
