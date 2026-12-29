import threading
from typing import Any

import pytest
from helpers import answer, code_of

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.internal.text import is_secure_url
from zitadel_auth.metadata.metadata import ZitadelDiscovery, parse_server_metadata
from zitadel_auth.port.port import create_services
from zitadel_auth.port.transport import Request, Response
from zitadel_auth.testkit.fakes import ZitadelFixedClock

_FILE = {
    "cases": [
        {
            "name": "v4",
            "issuer": "https://zitadel.example.com",
            "document": {
                "issuer": "https://zitadel.example.com",
                "authorization_endpoint": "https://zitadel.example.com/oauth/v2/authorize",
                "token_endpoint": "https://zitadel.example.com/oauth/v2/token",
                "jwks_uri": "https://zitadel.example.com/oauth/v2/keys",
                "introspection_endpoint": "https://zitadel.example.com/oauth/v2/introspect",
                "end_session_endpoint": "https://zitadel.example.com/oidc/v1/end_session",
            },
            "error": None,
        },
        {
            "name": "v5",
            "issuer": "https://zitadel.example.com/project",
            "document": {
                "issuer": "https://zitadel.example.com/project",
                "authorization_endpoint": "https://zitadel.example.com/project/oauth/v2/authorize",
                "token_endpoint": "https://zitadel.example.com/project/oauth/v2/token",
                "jwks_uri": "https://zitadel.example.com/project/oauth/v2/keys",
                "authorization_response_iss_parameter_supported": True,
                "client_id_metadata_document_supported": True,
                "code_challenge_methods_supported": ["S256"],
            },
            "error": None,
        },
        {
            "name": "loopback",
            "issuer": "http://localhost:8080",
            "document": {
                "issuer": "http://localhost:8080",
                "authorization_endpoint": "http://localhost:8080/oauth/v2/authorize",
                "token_endpoint": "http://localhost:8080/oauth/v2/token",
                "jwks_uri": "http://localhost:8080/oauth/v2/keys",
            },
            "error": None,
        },
        {
            "name": "trailing slash",
            "issuer": "https://zitadel.example.com",
            "document": {
                "issuer": "https://zitadel.example.com/",
                "authorization_endpoint": "https://zitadel.example.com//oauth/v2/authorize",
                "token_endpoint": "https://zitadel.example.com//oauth/v2/token",
                "jwks_uri": "https://zitadel.example.com//oauth/v2/keys",
            },
            "error": "config_invalid",
        },
        {
            "name": "other issuer",
            "issuer": "https://zitadel.example.com",
            "document": {
                "issuer": "https://other.example.com",
                "authorization_endpoint": "https://other.example.com/oauth/v2/authorize",
                "token_endpoint": "https://other.example.com/oauth/v2/token",
                "jwks_uri": "https://other.example.com/oauth/v2/keys",
            },
            "error": "issuer_mismatch",
        },
        {
            "name": "plain endpoint",
            "issuer": "https://zitadel.example.com",
            "document": {
                "issuer": "https://zitadel.example.com",
                "authorization_endpoint": "https://zitadel.example.com/oauth/v2/authorize",
                "token_endpoint": "http://zitadel.example.com/token",
                "jwks_uri": "https://zitadel.example.com/oauth/v2/keys",
            },
            "error": "server_refused",
        },
        {
            "name": "not an object",
            "issuer": "https://zitadel.example.com",
            "document": [1],
            "error": "server_refused",
        },
    ]
}


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_name(case: dict) -> None:
    try:
        parse_server_metadata(case["document"], case["issuer"])
        error = None
    except ZitadelAuthError as refused:
        error = str(refused.code)
    assert error == case["error"]


_ISSUER = "https://id.example.com"
_DOCUMENT = {"issuer": _ISSUER, "token_endpoint": f"{_ISSUER}/token"}


def _discovery(reply):  # type: ignore[no-untyped-def]
    calls: list[str] = []

    def transport(request: Request, timeout: float) -> Response:
        calls.append(request.url)
        return reply(request)

    return ZitadelDiscovery(create_services(transport=transport)), calls


def test_falls_back_to_the_rfc_8414_address() -> None:
    discovery, calls = _discovery(
        lambda r: answer(_DOCUMENT) if "oauth-authorization" in r.url else Response(404)
    )
    assert discovery.discover(_ISSUER).token_endpoint == f"{_ISSUER}/token"
    discovery.discover(_ISSUER)
    assert len(calls) == 2


def test_reports_an_outage_although_the_second_address_is_unknown() -> None:
    discovery, _ = _discovery(lambda r: Response(500 if "openid" in r.url else 404))
    assert code_of(lambda: discovery.discover(_ISSUER)) == "server_unavailable"
    discovery, _ = _discovery(lambda r: Response(404))
    assert code_of(lambda: discovery.discover(_ISSUER)) == "server_refused"


@pytest.mark.parametrize(
    ("host", "accepted"),
    [
        ("localhost", True),
        ("127.0.0.1", True),
        ("[::1]", True),
        ("127.0.0.2", False),
        ("app.localhost", False),
    ],
)
def test_takes_http_on(host: str, accepted: bool) -> None:
    assert is_secure_url(f"http://{host}/") is accepted


@pytest.mark.parametrize(
    ("document", "code"),
    [
        ({"issuer": f"{_ISSUER}/"}, "issuer_mismatch"),
        ({"issuer": _ISSUER, "token_endpoint": "http://evil.example"}, "server_refused"),
        ("nope", "server_refused"),
    ],
)
def test_refuses_the_document(document: Any, code: str) -> None:
    assert code_of(lambda: parse_server_metadata(document, _ISSUER)) == code


def test_ParseRefusals() -> None:
    for document in (None, [], {"issuer": "https://other"}, {"issuer": _ISSUER}):
        assert code_of(lambda d=document: parse_server_metadata(d, _ISSUER)) is not None


def test_DocumentRoundTrip() -> None:
    found = parse_server_metadata(
        {**_DOCUMENT, "jwks_uri": "http://plain.example/keys", "end_session_endpoint": _ISSUER},
        _ISSUER,
    )
    assert found.keys_url is None and found.end_session_endpoint == _ISSUER


_OLD = "https://a.example"


def test_reads_its_cached_document_as_the_one_of_the_server() -> None:
    services = create_services(transport=lambda request, timeout: answer(_DOCUMENT))
    first = ZitadelDiscovery(services).discover(_ISSUER)
    down = create_services(transport=lambda request, timeout: Response(500), cache=services.cache)
    assert ZitadelDiscovery(down).discover(_ISSUER) == first


def test_maps_a_network_failure() -> None:
    def transport(request: Request, timeout: float) -> Response:
        raise OSError("offline")

    discovery = ZitadelDiscovery(create_services(transport=transport))
    assert code_of(lambda: discovery.discover(_ISSUER)) == "server_unavailable"


class _Server:
    def __init__(self) -> None:
        self.clock = ZitadelFixedClock(1000)
        self.requests = 0
        self.failure: Response | Exception | None = None
        self.hold: threading.Event | None = None
        self.entered = threading.Event()
        services = create_services(transport=self._send, clock=self.clock)
        self.discovery = ZitadelDiscovery(services)

    def _send(self, request: Request, timeout: float) -> Response:
        self.requests += 1
        if self.hold is not None:
            self.entered.set()
            self.hold.wait(5)
        if isinstance(self.failure, Exception):
            raise self.failure
        if self.failure is not None:
            return self.failure
        return answer({"issuer": _OLD, "token_endpoint": f"{_OLD}/token"})


def _expired() -> _Server:
    server = _Server()
    server.discovery.discover(_OLD)
    server.clock.advance(3601)
    return server


@pytest.mark.parametrize(
    "failure", [Response(status=503), Response(status=429), OSError("offline")]
)
def test_is_used_on_and_the_server_is_asked_again_after_30_seconds(
    failure: Response | Exception,
) -> None:
    server = _expired()
    server.failure = failure
    assert server.discovery.discover(_OLD).issuer == _OLD
    asked = server.requests
    server.clock.advance(29)
    assert server.discovery.discover(_OLD).issuer == _OLD
    assert server.requests == asked
    server.clock.advance(1)
    server.failure = None
    server.discovery.discover(_OLD)
    assert server.requests == asked + 1


def test_is_not_waited_for_while_another_caller_refreshes() -> None:
    server = _expired()
    server.hold = threading.Event()
    first = threading.Thread(target=server.discovery.discover, args=(_OLD,))
    first.start()
    assert server.entered.wait(5)
    assert server.discovery.discover(_OLD).issuer == _OLD
    server.hold.set()
    first.join(5)
    assert server.requests == 2


@pytest.mark.parametrize(
    ("invalid", "code"),
    [
        (Response(body=b'{"issuer":"x"}'), "issuer_mismatch"),
        (Response(body=b'{"issuer":"https://a.example"}'), "server_refused"),
        (Response(body=b"<html>"), "server_unavailable"),
        (Response(status=404), "server_refused"),
    ],
)
def test_is_dropped_on(invalid: Response, code: str) -> None:
    server = _expired()
    server.failure = invalid
    assert code_of(lambda: server.discovery.discover(_OLD)) == code
    server.failure = Response(status=503)
    assert code_of(lambda: server.discovery.discover(_OLD)) == "server_unavailable"


def test_is_not_used_after_24_hours() -> None:
    late = _expired()
    late.clock.advance(86400 - 3601)
    for server in (late, _Server()):
        server.failure = Response(status=503)
        assert code_of(lambda: server.discovery.discover(_OLD)) == "server_unavailable"


class _FailingCache:
    def get(self, key: str) -> str | None:
        raise OSError("down")

    def put(self, key: str, value: str, life_seconds: float) -> None:
        raise OSError("down")

    def add_if_absent(self, key: str, life_seconds: float) -> bool:
        raise OSError("down")


def test_counts_as_empty_and_takes_nothing() -> None:
    requests: list[Request] = []

    def send(request: Request, timeout: float) -> Response:
        requests.append(request)
        return answer({"issuer": _OLD, "token_endpoint": f"{_OLD}/token"})

    services = create_services(transport=send, cache=_FailingCache())  # type: ignore[arg-type]
    discovery = ZitadelDiscovery(services)
    discovery.discover(_OLD)
    assert discovery.discover(_OLD).issuer == _OLD
    assert len(requests) == 2


@pytest.mark.parametrize(
    "entry",
    ["not JSON", '{"until": 9999999999, "document": {"issuer": "x"}}'],
)
def test_is_read_again_from_the_server(entry: str) -> None:
    requests: list[Request] = []

    def send(request: Request, timeout: float) -> Response:
        requests.append(request)
        return answer({"issuer": _OLD, "token_endpoint": f"{_OLD}/token"})

    services = create_services(transport=send)
    services.cache.put(f"zitadel:metadata:{_OLD}", entry, 60)
    assert ZitadelDiscovery(services).discover(_OLD).issuer == _OLD
    assert len(requests) == 1


def test_reads_the_document_once() -> None:
    discovery, calls = _discovery(lambda r: answer(_DOCUMENT))
    discovery.discover(_ISSUER)
    assert discovery.discover(_ISSUER).issuer == _ISSUER
    assert len(calls) == 1


def test_drops_addresses_that_are_not_secure() -> None:
    found = parse_server_metadata(
        {"issuer": "i", "token_endpoint": "https://a/t", "jwks_uri": "http://evil.example/k"}, "i"
    )
    assert found.token_endpoint == "https://a/t"
    assert found.keys_url is None


def test_refuses_another_issuer_and_a_missing_token_address() -> None:
    assert code_of(lambda: parse_server_metadata({"issuer": "x"}, "i")) == "issuer_mismatch"
    assert code_of(lambda: parse_server_metadata({"issuer": "i"}, "i")) == "server_refused"


def test_allows_http_only_on_loopback() -> None:
    assert is_secure_url("http://localhost:1") is True
    assert is_secure_url("http://a.example") is False


def test_reports_a_trailing_slash_in_the_configured_issuer_as_a_configuration_error() -> None:
    with pytest.raises(ZitadelAuthError) as refused:
        parse_server_metadata({"issuer": "https://id.example.com"}, "https://id.example.com/")
    assert refused.value.setting == "issuer"


@pytest.mark.parametrize(("status", "code"), [(500, "server_unavailable"), (404, "server_refused")])
def test_maps_the_status(status: int, code: str) -> None:
    discovery, _ = _discovery(lambda r: Response(status))
    assert code_of(lambda: discovery.discover(_ISSUER)) == code


def test_is_absent_at_the_first_load_so_the_failure_is_an_error() -> None:
    discovery, _ = _discovery(lambda r: Response(503))
    assert code_of(lambda: discovery.discover(_ISSUER)) == "server_unavailable"
