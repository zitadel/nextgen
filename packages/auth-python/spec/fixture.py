"""An application on a local port that logs in at one issuer of the mock server."""

from __future__ import annotations

import threading
import urllib.error
import urllib.request
from collections.abc import Callable
from dataclasses import replace
from http.cookiejar import CookieJar
from socketserver import ThreadingMixIn
from typing import Any
from wsgiref.simple_server import WSGIRequestHandler, WSGIServer, make_server

from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import ec

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig, ZitadelLifetime
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.guard.guard import ZitadelGuard, wrap
from zitadel_auth.integrations.wsgi import request_from_environ, respond
from zitadel_auth.jose.jose import ZitadelPemSigner
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.port import urllib_transport
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.session.sources import ZitadelMemoryStore, ZitadelStoredSession
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

SERVER = ""
API = "https://orders.example.com"
SEAL = "0123456789abcdef0123456789abcdef"
LIFETIME = ZitadelLifetime(idle_seconds=3600, max_seconds=7200)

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
    def __init__(
        self,
        issuer: str = "zitadel",
        *,
        fake: ZitadelFakeIssuer | None = None,
        config_changes: dict[str, Any] | None = None,
        **options: Any,
    ) -> None:
        self.pages: dict[str, Handler] = {}
        self._web = make_server("127.0.0.1", 0, self._serve, _Threaded, _Quiet)
        self.url = f"http://127.0.0.1:{self._web.server_port}"
        threading.Thread(target=self._web.serve_forever, daemon=True).start()
        if fake is None:
            config = ZitadelAuthConfig(
                issuer=issuer if "://" in issuer else f"{SERVER}/{issuer}",
                client_id="test-client",
                client_secret=ZitadelSecret("test-client-secret"),
                redirect_url=f"{self.url}/auth/callback",
                secrets=[ZitadelSecret(SEAL)],
                lifetime=LIFETIME,
            )
        else:
            config = fake.config(redirect_url=f"{self.url}/auth/callback", lifetime=LIFETIME)
        config = replace(config, **(config_changes or {}))
        self.fake = fake
        self.auth = ZitadelAuth(config, ZitadelAuthOptions(**options))
        self.routes = self.auth.routes()
        self.jar = CookieJar()

    def _serve(self, environ: Any, start_response: Any) -> Any:
        request = request_from_environ(environ)
        if request.path.startswith("/auth/"):
            return respond(self.routes(request), start_response)
        page = self.pages.get(request.path)
        if page is None and request.path.startswith("/.well-known/"):
            page = self.pages.get("/.well-known/")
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
        body: bytes = b"",
    ) -> tuple[int, Any, str, str]:
        """Status, headers, body and the last address."""
        handlers: list[Any] = [] if follow else [_Stay()]
        if jar is not None:
            handlers.append(urllib.request.HTTPCookieProcessor(jar))
        opener = urllib.request.build_opener(*handlers)
        url = path if path.startswith("http") else self.url + path
        data = body if method == "POST" else None
        sent = urllib.request.Request(
            url, data, {"accept": "text/html", **(headers or {})}, method=method
        )
        try:
            with opener.open(sent, timeout=20) as answer:
                return answer.status, answer.headers, answer.read().decode(), answer.url
        except urllib.error.HTTPError as error:
            return error.code, error.headers, error.read().decode(), error.url

    def get(self, path: str) -> tuple[int, Any, str, str]:
        """As a browser: with its cookies, following redirects."""
        return self.send(path, follow=True, jar=self.jar)

    def callback(self, path: str = "/orders") -> str:
        """Follows a login up to the address that leads back to the application."""
        location = path
        while "/auth/callback" not in location:
            location = self.send(location, jar=self.jar)[1]["location"]
        return location

    def cookies(self) -> str:
        return "; ".join(f"{c.name}={c.value}" for c in self.jar)


def pem() -> str:
    return (
        ec.generate_private_key(ec.SECP256R1())
        .private_bytes(
            serialization.Encoding.PEM,
            serialization.PrivateFormat.PKCS8,
            serialization.NoEncryption(),
        )
        .decode()
    )


def signer() -> ZitadelPemSigner:
    """A new key of the application."""
    return ZitadelPemSigner(pem(), algorithm="ES256", key_id="key-1")


def _listen(fake: ZitadelFakeIssuer) -> str:
    """Serves the fake login server on loopback, so that a browser can reach it."""

    def serve(environ: Any, start_response: Any) -> Any:
        return respond(fake(request_from_environ(environ)), start_response)

    server = make_server("127.0.0.1", 0, serve, _Threaded, _Quiet)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return f"http://127.0.0.1:{server.server_port}"


def faked(**options: Any) -> App:
    """An application at a fake login server, whose answers a test can replace."""
    fake = ZitadelFakeIssuer()
    fake.issuer = _listen(fake)
    return App(fake=fake, clock=fake.clock, **options)


def stored(**options: Any) -> App:
    """An application with stored sessions."""
    sealer = ZitadelSealer([ZitadelSecret(SEAL)])
    source = ZitadelStoredSession(
        sealer=sealer,
        lifetime=LIFETIME,
        store=ZitadelMemoryStore(),
        secure=False,
    )
    return App(session_source=source, **options)
