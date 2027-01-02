"""The hosted mode proxy: the application's own address for the ZITADEL API."""

from __future__ import annotations

import re
from collections.abc import Callable
from dataclasses import dataclass
from urllib.parse import quote, unquote, urljoin, urlsplit

from zitadel_auth.config.config import DEFAULT_LOGIN_PATH
from zitadel_auth.failure.failure import config_invalid
from zitadel_auth.internal.text import host_of, normal_path, to_json
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.session.sources import ZitadelHostedSession, read_cookies

HOSTED_PROXY_PATH = "/__nextgen"
WELL_KNOWN_PATH = f"/.well-known/oauth-authorization-server{HOSTED_PROXY_PATH}/oauth/"
_MAX_BODY = 1 << 20
_SERVER_COOKIE = "zitadel_session"
_DROPPED = (
    "proxy-authorization",
    "accept-encoding",
    "cookie",
    "forwarded",
    "host",
    "connection",
    "content-length",
    "keep-alive",
    "transfer-encoding",
    "te",
    "upgrade",
)


def _bare(name: str) -> str:
    return name.removeprefix("__Host-")


def _is_session_cookie(name: str) -> bool:
    return _bare(name) == _SERVER_COOKIE or _bare(name).startswith(f"{_SERVER_COOKIE}_")


def _location(value: str, request_url: str) -> str | None:
    """A redirect of the server, kept on the application."""
    if (
        value == ""
        or re.search(r"[\\\r\n]", value)
        or re.match(r"(?!https?:)[a-z][a-z0-9+.-]*:", value, re.I)
    ):
        return None
    try:
        target = urlsplit(urljoin(request_url, value))
    except ValueError:
        return None
    query = f"?{target.query}" if target.query else ""
    fragment = f"#{target.fragment}" if target.fragment else ""
    return f"/{normal_path(target.path).lstrip('/')}{query}{fragment}"


@dataclass(frozen=True, kw_only=True)
class ZitadelProxyHeaders:
    """``app_cookie`` is the own cookie name, ``app`` the address of the application."""

    app_cookie: str
    app: str
    login_path: str | None = None
    peer: str | None = None
    trusted: bool = False
    shared_cookie: str | None = None

    def request(self, incoming: Headers) -> Headers:
        out = incoming.copy()
        hops = [one.strip() for one in (incoming.get("connection") or "").split(",")]
        for name in (*_DROPPED, *(h for h in hops if re.fullmatch(r"[\w-]+", h))):
            out.delete(name)
        for name in {name.lower() for name, _ in out}:
            if (name.startswith("x-zitadel-") and name != "x-zitadel-csrf") or name.startswith(
                "x-forwarded-"
            ):
                out.delete(name)
        cookies: list[str] = []
        own = self.shared_cookie
        for part in (incoming.get("cookie") or "").split(";"):
            name, equals, value = part.partition("=")
            name, value = name.strip(), value.strip()
            if not equals or not name:
                continue
            if name == self.app_cookie:
                own = value
            elif _bare(name).startswith("_z"):
                cookies.append(f"{name}={value}")
        if own:
            cookies.append(f"__Host-{_SERVER_COOKIE}={own}")
        if cookies:
            out.set("cookie", "; ".join(cookies))
        out.set("x-forwarded-prefix", HOSTED_PROXY_PATH)
        out.set("x-forwarded-host", host_of(self.app))
        out.set("x-forwarded-proto", urlsplit(self.app).scheme)
        if self.login_path:
            out.set("x-zitadel-login-path", re.split(r"[?#]", self.login_path, maxsplit=1)[0])
        sent = incoming.get("x-forwarded-for") if self.trusted else None
        chain = ", ".join(one for one in (sent, self.peer) if one)
        if chain:
            out.set("x-forwarded-for", chain)
        return out

    def response(self, incoming: Headers, request_url: str) -> Headers:
        out = incoming.copy()
        for name in ("set-cookie", "content-encoding", "content-length", "location"):
            out.delete(name)
        for cookie in incoming.get_all("set-cookie"):
            pair, *attributes = [part.strip() for part in cookie.split(";")]
            name, _, value = pair.partition("=")
            if _bare(name) == _SERVER_COOKIE:
                kept = [
                    one
                    for one in attributes
                    if not re.match(r"(path|domain|httponly|samesite|secure)(=|$)", one, re.I)
                ]
                secure = ["Secure"] if self.app_cookie.startswith("__Host-") else []
                parts = [f"{self.app_cookie}={value}", "Path=/", *kept]
                out.add("set-cookie", "; ".join([*parts, "HttpOnly", "SameSite=Lax", *secure]))
                out.set("cache-control", "private, no-store")
            elif not _is_session_cookie(name):
                out.add("set-cookie", cookie)
        moved = incoming.get("location")
        target = None if moved is None else _location(moved, request_url)
        if target is not None:
            out.set("location", target)
        return out


def _decoded(path: str) -> str | None:
    if re.search(r"%(?![0-9A-Fa-f]{2})", path):
        return None
    try:
        return unquote(path, errors="strict")
    except UnicodeDecodeError:
        return None


def _foreign_issuer() -> Response:
    body = {
        "error": "invalid_request",
        "error_description": "no authorization server at this issuer",
    }
    headers = Headers({"content-type": "application/json", "cache-control": "no-store"})
    return Response(404, headers, to_json(body).encode())


class ZitadelHostedProxy:
    def __init__(
        self,
        *,
        hosted: ZitadelHostedSession,
        server: str,
        app: str | None = None,
        login_path: str | None = None,
        client_address: Callable[[Request], str | None] | None = None,
    ) -> None:
        parts = urlsplit(server)
        if parts.scheme not in ("https", "http") or not parts.hostname:
            raise config_invalid("issuer")
        if app is not None and (not urlsplit(app).scheme or not urlsplit(app).hostname):
            raise config_invalid("redirectUrl")
        self._hosted = hosted
        self._server = server
        self._app = app
        self._login_path = DEFAULT_LOGIN_PATH if login_path is None else login_path
        self._client_address = client_address

    def fetch(self, request: Request) -> Response:
        found = self._allowed(request.path)
        if found == "foreign":
            return _foreign_issuer()
        if found is None:
            return Response(404)
        hosted = self._hosted
        jar = read_cookies(request)
        own, shared = hosted.cookies(request)
        theirs = jar.get(shared)
        probes = (
            request.method == "GET" and own not in jar and self._is_session(found, "/sessions/me")
        )
        app = self._app or hosted.origin(request)
        peer = self._client_address(request) if self._client_address else None
        headers = ZitadelProxyHeaders(
            app_cookie=own,
            app=app,
            login_path=self._login_path,
            peer=peer or request.__dict__.get("_zitadel_peer"),
            trusted=hosted.trusts_forwarded_headers,
            shared_cookie=theirs if probes else None,
        )
        sent = headers.request(request.headers)
        if "authorization" not in sent and self._needs_secret(request, found, app):
            sent.set("authorization", f"Bearer {hosted.project_secret.reveal()}")
        if len(request.body) > _MAX_BODY:
            return Response(413)
        base = self._server.removesuffix("/")
        # encodeURI, with ? and # encoded too.
        path = quote(found, safe="-_.!~*'();/:@&=+$,")
        query = urlsplit(request.url).query
        url = f"{base}{path}" + (f"?{query}" if query else "")
        try:
            answer = hosted.transport(
                Request(url, request.method, sent, request.body), hosted.timeout
            )
            if probes and len(answer.body) > _MAX_BODY:
                raise ValueError("the answer of the session probe is too large")
            return self._answer(request, found, answer, headers, probes and bool(theirs))
        except Exception:
            problem = to_json({"title": "ZITADEL is not reachable", "status": 502})
            return Response(
                502, Headers({"content-type": "application/problem+json"}), problem.encode()
            )

    def _answer(
        self,
        request: Request,
        path: str,
        answer: Response,
        headers: ZitadelProxyHeaders,
        probed: bool,
    ) -> Response:
        signed_in = any(
            _bare(one.split("=", 1)[0].strip()) == _SERVER_COOKIE
            for one in answer.headers.get_all("set-cookie")
        )
        out = headers.response(answer.headers, request.url)
        hosted = self._hosted
        _, shared = hosted.cookies(request)
        token = read_cookies(request).get(shared)

        def add(cookie: str) -> None:
            out.add("set-cookie", cookie)
            out.set("cache-control", "private, no-store")

        if token:
            signs_out = request.method == "DELETE" and self._is_session(path, "/sessions/me")
            signs_in = (
                request.method == "POST"
                and self._is_session(path, "/sessions/exchange")
                and answer.status < 300
                and signed_in
            )
            if signs_out or signs_in:
                if hosted.retire(token, signs_out):
                    add(hosted.cookie(request, shared, "", 0))
            elif probed and answer.status == 200 and not signed_in:
                copied = hosted.copy(request, token, answer.status, answer.body)
                if copied is not None:
                    add(copied)
        return Response(answer.status, out, answer.body)

    def _is_session(self, path: str, operation: str) -> bool:
        stripped = re.sub(r"^/api/v1", "", path)
        return stripped == f"/projects/{self._hosted.project_id}{operation}"

    def _needs_secret(self, request: Request, path: str, app: str) -> bool:
        if request.method != "POST" or not self._is_session(path, "/sessions/exchange"):
            return False
        site = request.headers.get("sec-fetch-site")
        if site is not None:
            return site == "same-origin"
        sent = request.headers.get("origin")
        if sent is None:
            return True
        try:
            return "://" in sent and host_of(sent).lower() == host_of(app)
        except ValueError:
            return False

    def _allowed(self, raw: str) -> str | None:
        """The path at the server, "foreign" for another issuer, or None."""
        raw = normal_path(raw)
        path = _decoded(raw)
        if path is None:
            return None
        clean = not re.search(r"%2f", raw, re.I) and not re.search(r"(^|/)\.{1,2}(/|$)|//|\\", path)
        own = f"/oauth/{self._hosted.project_id}"
        if path.startswith(WELL_KNOWN_PATH):
            if clean and path[len(WELL_KNOWN_PATH) :] == self._hosted.project_id:
                return f"/.well-known/oauth-authorization-server{own}"
            return "foreign"
        if not path.startswith(f"{HOSTED_PROXY_PATH}/"):
            return None
        rest = path[len(HOSTED_PROXY_PATH) :]
        head = raw[len(HOSTED_PROXY_PATH) + 1 :].split("/", 1)[0]
        read = _decoded(head)
        if read != head and (read or "").lower() in ("oauth", ".well-known"):
            return "foreign"
        issuer = re.sub(
            r"^/\.well-known/(oauth-authorization-server|openid-configuration)", "", rest
        )
        if issuer == "/oauth" or issuer.startswith("/oauth/"):
            ours = issuer == own or issuer.startswith(f"{own}/")
            return rest if clean and ours else "foreign"
        if clean and (rest.startswith("/api/v1/") or rest.startswith("/idp/")):
            return rest
        return None
