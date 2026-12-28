"""An application on a local port that logs in at one issuer of the mock server."""

from __future__ import annotations

import threading
import urllib.error
import urllib.request
from collections.abc import Callable
from http.cookiejar import CookieJar
from socketserver import ThreadingMixIn
from typing import Any
from urllib.parse import parse_qsl
from wsgiref.simple_server import WSGIRequestHandler, WSGIServer, make_server

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.guard.guard import ZitadelGuard, wrap
from zitadel_auth.integrations.wsgi import request_from_environ, respond
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.port import urllib_transport
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

SERVER = ""
API = "https://orders.example.com"
SEAL = "0123456789abcdef0123456789abcdef"

Handler = Callable[[Request], Response]


class Faults:
    """Stands between the application and the server."""

    def __init__(self, code: str = "invalid_grant") -> None:
        self.renewals = 0
        self.refuse = False
        self.down = False
        self.code = code

    def __call__(self, request: Request, timeout: float) -> Response:
        if self.down:
            raise OSError("the server is down")
        if request.method == "POST" and request.url.split("?")[0].endswith("/token"):
            if b"grant_type=refresh_token" in request.body:
                self.renewals += 1
            if self.refuse:
                body = f'{{"error":"{self.code}"}}'.encode()
                return Response(400, Headers({"content-type": "application/json"}), body)
        return urllib_transport(request, timeout)


class _Threaded(ThreadingMixIn, WSGIServer):
    daemon_threads = True


class _Quiet(WSGIRequestHandler):
    def log_message(self, format: str, *args: Any) -> None:
        pass


class _Stay(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args: Any, **kwargs: Any) -> None:
        return None


class App:
    def __init__(self, issuer: str = "zitadel", **options: Any) -> None:
        self.pages: dict[str, Handler] = {}
        self._web = make_server("127.0.0.1", 0, self._serve, _Threaded, _Quiet)
        self.url = f"http://127.0.0.1:{self._web.server_port}"
        threading.Thread(target=self._web.serve_forever, daemon=True).start()
        config = ZitadelAuthConfig(
            issuer=f"{SERVER}/{issuer}",
            client_id="test-client",
            client_secret=ZitadelSecret("test-client-secret"),
            redirect_url=f"{self.url}/auth/callback",
            secrets=[ZitadelSecret(SEAL)],
            lifetime=ZitadelFakeIssuer().config().lifetime,
        )
        self.auth = ZitadelAuth(config, ZitadelAuthOptions(**options))
        self.routes = self.auth.routes()
        self.jar = CookieJar()

    def _serve(self, environ: Any, start_response: Any) -> Any:
        request = request_from_environ(environ)
        if request.path.startswith("/auth/"):
            return respond(self.routes(request), start_response)
        page = self.pages.get(request.path)
        return respond(page(request) if page else Response(404), start_response)

    def protect(self, path: str = "/orders", guard: ZitadelGuard | None = None) -> None:
        """Answers with the user of the session and their access token."""

        def whoami(request: Request, context: Any) -> Response:
            token = context.session.tokens.access_token.reveal()
            return Response(200, Headers({"x-token": token}), context.session.user_id.encode())

        self.pages[path] = wrap(guard or self.auth.guards.login(), whoami)

    def send(
        self,
        path: str,
        method: str = "GET",
        headers: dict[str, str] | None = None,
        *,
        follow: bool = False,
        jar: CookieJar | None = None,
    ) -> tuple[int, Any, str, str]:
        """Status, headers, body and the last address."""
        handlers: list[Any] = [] if follow else [_Stay()]
        if jar is not None:
            handlers.append(urllib.request.HTTPCookieProcessor(jar))
        opener = urllib.request.build_opener(*handlers)
        url = path if path.startswith("http") else self.url + path
        data = b"" if method == "POST" else None
        sent = urllib.request.Request(url, data, headers or {}, method=method)
        try:
            with opener.open(sent, timeout=20) as answer:
                return answer.status, answer.headers, answer.read().decode(), answer.url
        except urllib.error.HTTPError as error:
            return error.code, error.headers, error.read().decode(), error.url

    def get(self, path: str) -> tuple[int, Any, str, str]:
        """As a browser: with its cookies, following redirects."""
        return self.send(path, follow=True, jar=self.jar)

    def cookies(self) -> str:
        return "; ".join(f"{c.name}={c.value}" for c in self.jar)


def form(query: str) -> dict[str, str]:
    return dict(parse_qsl(query))
