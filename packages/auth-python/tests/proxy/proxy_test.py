import pytest
import vectors

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.proxy.proxy import ZitadelHostedProxy
from zitadel_auth.session.sources import ZitadelHostedSession

_VECTORS = vectors.load("hosted")
_SERVER = "https://zitadel.example.com"


def _world(trust: bool = False, peer: str | None = None) -> tuple:
    got: list[Request] = []

    def transport(request: Request, timeout: float) -> Response:
        got.append(request)
        return Response(200, Headers(), b"ok")

    hosted = ZitadelHostedSession(
        project_id="abc",
        project_secret=ZitadelSecret("project-secret"),
        transport=transport,
    ).for_server(_SERVER, False, trust_forwarded_headers=trust)
    proxy = ZitadelHostedProxy(
        hosted=hosted,
        server=_SERVER,
        app="https://app.example.com/auth/callback",
        client_address=lambda request: peer,
    )

    def call(method: str, path: str, headers: dict[str, str] | None = None) -> Response:
        got.clear()
        body = b"" if method == "GET" else b"{}"
        url = f"http://app.internal{path}"
        return proxy.fetch(Request(url, method, Headers(headers or {}), body))

    return call, got


@pytest.mark.parametrize("path", _VECTORS["proxyPaths"]["forwarded"])
def test_ProxyPathVectors(path: str) -> None:
    call, got = _world()
    assert call("GET", path).status == 200
    assert len(got) == 1


@pytest.mark.parametrize("path", _VECTORS["proxyPaths"]["refused"])
def test_RefusedProxyPathsCallNothing(path: str) -> None:
    call, got = _world()
    assert call("GET", path).status == 404
    assert not got


@pytest.mark.parametrize("case", _VECTORS["forwardedFor"], ids=lambda c: c["name"])
def test_ForwardedForVectors(case: dict) -> None:
    call, got = _world(case["trust"], case["peer"])
    sent = {"x-forwarded-for": case["sent"]} if case["sent"] else {}
    call("GET", "/__nextgen/api/v1/projects/abc/sessions/me", sent)
    assert got[0].headers.get("x-forwarded-for") == case["forwarded"]
